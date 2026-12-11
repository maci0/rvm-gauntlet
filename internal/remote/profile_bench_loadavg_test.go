package remote

import "testing"

// TestBenchLoadAverageFinite: a load average spelling "nan" or "inf" parses through float()
// and would reach the saved report as a bare NaN/Infinity, which is not JSON; the reading is
// named on stderr and left out instead.
func TestBenchLoadAverageFinite(t *testing.T) {
	const probe = `import contextlib, io, os, sys, tempfile
sys.path.insert(0, sys.argv[1])
import profile_bench
with tempfile.TemporaryDirectory() as d:
    good, bad = os.path.join(d, "good"), os.path.join(d, "bad")
    for path, body in ((good, "0.52 0.58 0.59 1/123 4567\n"), (bad, "nan 0.58 inf\n")):
        with open(path, "w", encoding="utf-8") as f:
            f.write(body)
    want = [0.52, 0.58, 0.59]
    got = profile_bench.load_average(good)
    if got != want:
        print("good", got, "want", want)
        sys.exit(1)
    buf = io.StringIO()
    with contextlib.redirect_stderr(buf):
        got = profile_bench.load_average(bad)
    if got != [] or "LOADAVG not a finite number" not in buf.getvalue():
        print("bad", got, repr(buf.getvalue()))
        sys.exit(1)
`
	probePython(t, "load_average", nil, probe)
}
