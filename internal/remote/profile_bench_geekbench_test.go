package remote

import (
	"runtime"
	"testing"
)

// TestBenchGeekbenchFailureKeepsTheReport: a Geekbench step that fails with an error other than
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
