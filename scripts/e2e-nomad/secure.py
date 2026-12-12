"""Exercise the managed TLS and ACL path with a worker launched over SSH."""

import base64
from functools import partial
import json
import os
from pathlib import Path
import shutil
import signal
import socket
import ssl
import subprocess
import sys
from uuid import uuid4

from run import IP, JOB, allocations, api, check_ports, install, stop_server, submit, until


def certificates(directory: Path) -> None:
    directory.mkdir(mode=0o700)
    subprocess.run(
        ["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256",
         "-noenc", "-days", "1", "-subj", "/CN=Sortie Nomad E2E CA",
         "-addext", "basicConstraints=critical,CA:TRUE",
         "-addext", "keyUsage=critical,keyCertSign,cRLSign",
         "-keyout", "ca-key.pem", "-out", "ca.pem"],
        cwd=directory, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    for role in ("server", "cli", "client"):
        name = f"{role}.global.nomad"
        subprocess.run(
            ["openssl", "req", "-new", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256",
             "-noenc", "-subj", f"/CN={name}", "-keyout", f"{role}-key.pem", "-out", f"{role}.csr"],
            cwd=directory, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        extensions = directory / "extensions"
        extensions.write_text(
            f"subjectAltName=DNS:{name},IP:{IP}\nextendedKeyUsage=serverAuth,clientAuth\n"
            "authorityKeyIdentifier=keyid\n"
        )
        subprocess.run(
            ["openssl", "x509", "-req", "-days", "1", "-in", f"{role}.csr", "-CA", "ca.pem",
             "-CAkey", "ca-key.pem", "-extfile", str(extensions), "-out", f"{role}.pem"],
            cwd=directory, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )


def verify(root: Path, sortie: Path, archive: Path, host: str) -> None:
    check_ports()
    directory = root / "state/sortie/nomad"
    directory.mkdir(parents=True)
    guest = root / "guest"
    worker = guest / ".sortie/nomad/2.1.1/nomad"
    worker.parent.mkdir(parents=True)
    worker.hardlink_to(install(directory, archive))
    shutil.copyfile(Path(__file__).with_name("sudo"), root / "bin/sudo")
    (root / "bin/sudo").chmod(0o700)
    with socket.socket() as sock:
        sock.bind((IP, 0))
        port = sock.getsockname()[1]
    (guest / "unprivileged.hcl").write_text(f'''
bind_addr = "{IP}"
advertise {{
  rpc = "{IP}"
  serf = "{IP}"
}}
ports {{
  http = {port}
}}
client {{
  options = {{
    "driver.allowlist" = "raw_exec"
    "fingerprint.allowlist" = "arch,cgroup,cpu,host,memory,network,nomad,signal,storage"
  }}
}}
plugin "raw_exec" {{
  config {{
    enabled = true
  }}
}}
''')
    tls = root / "tls"
    certificates(tls)
    token_file = root / "management-token"
    token = str(uuid4())
    token_file.touch(mode=0o600)
    token_file.write_text(token)
    env = {
        "PATH": f"{root / 'bin'}:/usr/bin:/bin", "HOME": str(root / "client"), "TMPDIR": str(root),
        "XDG_STATE_HOME": str(root / "state"), "XDG_CONFIG_HOME": str(root / "config"),
        "XDG_CACHE_HOME": str(root / "cache"), "SORTIE_NOMAD_IP": IP,
        "SORTIE_NOMAD_TLS_DIR": str(tls), "SORTIE_NOMAD_TOKEN_FILE": str(token_file),
    }

    def cli(*args: str) -> str:
        return subprocess.check_output([sortie, *args], env=env, cwd=root, text=True, timeout=60)

    context = ssl.create_default_context(cafile=str(tls / "ca.pem"))
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    authenticated = ssl.create_default_context(cafile=str(tls / "ca.pem"))
    authenticated.load_cert_chain(tls / "cli.pem", tls / "cli-key.pem")
    request = partial(api, tls=authenticated, token=token)
    def worker_pid() -> int | None:
        try:
            pid = int((guest / "nomad.pid").read_text())
            if Path(f"/proc/{pid}/exe").readlink() == worker:
                return pid
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            pass
        return None

    markers = root / "markers"
    markers.mkdir()
    try:
        cli("nomad", "start")
        try:
            api("nodes", tls=context, token=token)
        except ssl.SSLError as err:
            assert err.reason == "TLSV13_ALERT_CERTIFICATE_REQUIRED", err
        else:
            raise AssertionError("Nomad accepted a request without a client certificate")
        api("nodes", tls=authenticated, status=403)
        assert request("nodes") == []
        request("acl/policy/e2e-worker", "PUT",
                {"Name": "e2e-worker", "Rules": 'node { policy = "read" }'})
        worker_token = request("acl/token", "PUT", {
            "Name": "e2e-worker", "Type": "client", "Policies": ["e2e-worker"],
        })["SecretID"]
        api("nodes", tls=authenticated, token=worker_token)
        api("jobs", tls=authenticated, token=worker_token, status=403)

        env_file = root / "worker.env"
        env_file.touch(mode=0o600)
        values = {"NOMAD_ACL": "1", "NOMAD_WORKER_TOKEN": worker_token,
                  "NOMAD_NETWORK_INTERFACE": "lo", "NODE_NAME": "ssh-worker"}
        for setting, filename in (("CA", "ca.pem"), ("CERT", "client.pem"), ("KEY", "client-key.pem")):
            values[f"NOMAD_{setting}_B64"] = base64.b64encode((tls / filename).read_bytes()).decode()
        env_file.write_text("".join(f"{key}={value}\n" for key, value in values.items()))
        result = json.loads(cli("-o", "json", "run", "-d", "--backend=ssh", f"--host={host}",
                                f"--env-file={env_file}", "nomad"))
        session_id = result["id"]
        nodes = request("nodes")
        assert len(nodes) == 1 and nodes[0]["Status"] == "ready"
        node_id = nodes[0]["ID"]
        assert request(f"node/{node_id}")["Meta"]["sortie_session_id"] == session_id
        worker_tls = guest / ".sortie" / session_id / "nomad-tls"
        assert worker_tls.stat().st_mode & 0o777 == 0o700
        for filename in ("ca.pem", "cert.pem", "key.pem", "token"):
            assert (worker_tls / filename).stat().st_mode & 0o777 == 0o600
        assert (worker_tls / "token").read_text() == worker_token

        submit(JOB, 1, markers, request)
        running = until("allocation on SSH worker", lambda: allocations(JOB, 1, "running", request))
        assert running[0]["NodeID"] == node_id
        until("SSH worker task marker", (markers / running[0]["ID"]).is_file)
        (markers / "finish").touch()
        until("SSH worker allocation completion", lambda: allocations(JOB, 1, "complete", request))
        request(f"job/{JOB}?purge=true", "DELETE")
        cli("rm", session_id)
        until("SSH worker exit", lambda: worker_pid() is None, 15)
        assert not (guest / ".sortie" / session_id).exists()
        until("SSH worker departure", lambda: request(f"node/{node_id}")["Status"] == "down", 90)
        cli("nomad", "stop")
        print("SSH worker registration, mTLS and ACL enforcement, batch execution and removal passed.")
    finally:
        (markers / "finish").touch()
        try:
            pid = worker_pid()
            if pid is not None:
                try:
                    os.kill(pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
                until("SSH worker cleanup", lambda: worker_pid() is None, 15)
        finally:
            stop_server(directory)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    root_arg, sortie_arg, archive_arg, host_arg = sys.argv[1:]
    root_path = Path(root_arg)
    try:
        verify(root_path, Path(sortie_arg), Path(archive_arg), host_arg)
    except Exception:
        for log in sorted(root_path.rglob("*.log")):
            print(f"--- {log.relative_to(root_path)} ---", file=sys.stderr)
            print(log.read_text(errors="replace")[-12000:], file=sys.stderr)
        raise
