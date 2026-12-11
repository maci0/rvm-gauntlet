package remote

import (
	"os"
	"os/exec"
	"testing"
)

// directIOCapable reports whether /var/tmp accepts O_DIRECT, the mode the bench disk step opens
// with. The probe runs in python3, which the profile needs anyway; a filesystem without it
// (tmpfs) fails the disk step, which the report names.
func directIOCapable(t *testing.T) bool {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not on PATH")
	}
	const probe = `import os, tempfile
with tempfile.TemporaryDirectory(dir="/var/tmp") as d:
    fd = os.open(os.path.join(d, "probe"), os.O_CREAT | os.O_RDWR | os.O_DIRECT, 0o600)
    os.close(fd)
`
	cmd := exec.Command(py, "-c", probe)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "PYTHONDONTWRITEBYTECODE=1"}
	return cmd.Run() == nil
}
