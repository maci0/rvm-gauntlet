package remote

import (
	"runtime"
	"testing"
)

// A Geekbench step that fails with an error other than
// the ones it raises itself is named in errors like any other step, so the workload metrics
// measured before it still print instead of ending the run with a traceback and no report line.
func TestBenchGeekbenchFailureKeepsTheReport(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("bench profile runs only on Linux x86_64")
	}
	const probe = `import contextlib, io, json, os, sys
sys.path.insert(0, sys.argv[1])
import profile_bench

def boom(email, key):
    raise RuntimeError("geekbench install failed")

profile_bench.run_geekbench = boom
os.environ["BENCH_SCALE"] = "small"
os.environ["BENCH_SKIP_NET"] = "1"
os.environ["GEEKBENCH"] = "6"
buf = io.StringIO()
with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
    code = profile_bench.main()
report = json.loads(buf.getvalue().strip().splitlines()[-1])
if code != 1:
    print("exit", code)
    sys.exit(1)
if report["errors"].get("geekbench") != "geekbench install failed":
    print("errors", report["errors"])
    sys.exit(1)
if "cpu_sha256_1_thread" not in {m["name"] for m in report["metrics"]}:
    print("a measured step's metric was lost with the report", report["metrics"])
    sys.exit(1)
`
	probePython(t, "geekbench failure", []string{"HOME=" + t.TempDir()}, probe)
}

// A nonzero exit names the step in errors and drops partial scores like other
// failed metrics. Busy and stolen CPU-seconds remain to show tenant contention.
func TestBenchGeekbenchFailedRunKeepsNoScore(t *testing.T) {
	const probe = `import os, sys
sys.path.insert(0, sys.argv[1])
import profile_bench

d = os.path.join(os.path.expanduser("~"), ".sortie", "geekbench", profile_bench.GEEKBENCH_VERSION)
os.makedirs(d, exist_ok=True)
p = os.path.join(d, "geekbench6")
with open(p, "w") as f:
    f.write("#!/bin/sh\necho 'Single-Core Score 1234'\necho 'Multi-Core Score 5678'\nexit 1\n")
os.chmod(p, 0o755)
got = profile_bench.run_geekbench("", "")
if got.get("exit_code") != 1:
    print("exit_code", got)
    sys.exit(1)
if [k for k in got if k.endswith("_score")]:
    print("a failed run kept its scores", got)
    sys.exit(1)
if sys.platform.startswith("linux"):
    w = got.get("cpu_window_s")
    if not w or w["wall"] <= 0 or w["busy"] < 0:
        print("cpu window", got)
        sys.exit(1)
`
	probePython(t, "geekbench failed run", []string{"HOME=" + t.TempDir()}, probe)
}

func TestGeekbenchDownloadRedirectPolicy(t *testing.T) {
	const probe = `import sys, urllib.request
sys.path.insert(0, sys.argv[1])
import profile_bench
handler = profile_bench.GeekbenchRedirectHandler()
req = urllib.request.Request(profile_bench.GEEKBENCH_URL)
for url in ("https://example.com/file", "http://cdn.geekbench.com/file"):
    try:
        handler.redirect_request(req, None, 302, "Found", {}, url)
    except OSError:
        pass
    else:
        raise AssertionError(url)
url = "https://cdn.geekbench.com/file"
assert handler.redirect_request(req, None, 302, "Found", {}, url).full_url == url
`
	probePython(t, "Geekbench redirect", nil, probe)
}
