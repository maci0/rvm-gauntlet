package remote

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

// TestBenchProfileSmallJSON runs the bench profile at BENCH_SCALE=small with the HTTPS step
// skipped (curl is guarded) and checks the final stdout line is the JSON report. The disk
// step writes and removes a 4 MiB file under /var/tmp, as the real profile does.
func TestBenchProfileSmallJSON(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("bench profile runs only on Linux x86_64")
	}
	r := runProfile(t, "profile_bench.py", "", t.TempDir(),
		[]string{"BENCH_SCALE=small", "BENCH_SKIP_NET=1"}, []string{"--extra"})
	if r.code != 0 {
		t.Fatalf("exit %d stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "bench profile: ignoring arguments: --extra\n") {
		t.Errorf("stderr lacks the ignored-arguments warning: %q", r.stderr)
	}
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout has %d lines, want only the JSON report: %q", len(lines), r.stdout)
	}
	var report struct {
		Profile string `json:"profile"`
		Scale   string `json:"scale"`
		System  struct {
			VCPUs       int    `json:"vcpus"`
			MemTotalKiB int    `json:"mem_total_kib"`
			Uname       string `json:"uname"`
			DF          []struct {
				Path       string `json:"path"`
				Type       string `json:"type"`
				TotalBytes int64  `json:"total_bytes"`
			} `json:"df"`
		} `json:"system"`
		Metrics []struct {
			Name  string   `json:"name"`
			Unit  string   `json:"unit"`
			Value *float64 `json:"value"`
		} `json:"metrics"`
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &report); err != nil {
		t.Fatalf("last stdout line is not JSON: %v: %q", err, lines[0])
	}
	if report.Profile != "bench" || report.Scale != "small" {
		t.Errorf("profile %q scale %q", report.Profile, report.Scale)
	}
	s := report.System
	if s.VCPUs < 1 || s.MemTotalKiB < 1 || s.Uname != "Linux x86_64" {
		t.Errorf("system facts %+v", s)
	}
	if len(s.DF) != 3 || s.DF[0].Path != "/" || s.DF[2].Path != "/var/tmp" {
		t.Errorf("df %+v, want /, the session dir, /var/tmp", s.DF)
	}
	for _, d := range s.DF {
		if d.Type == "" || d.TotalBytes <= 0 {
			t.Errorf("df entry %+v", d)
		}
	}
	got := map[string]string{}
	for _, m := range report.Metrics {
		if m.Value == nil || *m.Value <= 0 {
			t.Errorf("metric %s has no positive value", m.Name)
		}
		got[m.Name] = m.Unit
	}
	want := map[string]string{
		"cpu_sha256_1_thread":  "MiB/s",
		"cpu_sha256_all_vcpus": "MiB/s",
		"memory_copy":          "MiB/s",
	}
	// O_DIRECT is unsupported on some filesystems (tmpfs); the report then names the error.
	if report.Errors["disk"] == "" {
		want["disk_seq_write_direct_sync"] = "MiB/s"
		want["disk_seq_read_direct"] = "MiB/s"
		want["disk_4k_random_read_qd1"] = "IOPS"
		want["disk_4k_random_read_qd1_latency"] = "us/op"
	}
	for name, unit := range want {
		if got[name] != unit {
			t.Errorf("metric %s unit %q, want %q", name, got[name], unit)
		}
	}
	if len(got) != len(want) {
		t.Errorf("metrics %v, want exactly %v", got, want)
	}
}

func TestBenchProfileRejectsEnv(t *testing.T) {
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{"BENCH_SCALE=huge"}, "bench profile: BENCH_SCALE must be one of full, small, not 'huge'\n"},
		{[]string{"GEEKBENCH=5"}, "bench profile: GEEKBENCH must be 6 or unset, not '5'\n"},
		{[]string{"GEEKBENCH=6", "GEEKBENCH_LICENSE_EMAIL=a@example.com"},
			"bench profile: set both GEEKBENCH_LICENSE_EMAIL and GEEKBENCH_KEY in the env file, or neither\n"},
	} {
		t.Run(c.env[len(c.env)-1], func(t *testing.T) {
			r := runProfile(t, "profile_bench.py", "", t.TempDir(), c.env, nil)
			if r.code != 2 || r.stderr != c.want || r.stdout != "" {
				t.Fatalf("exit %d stdout %q stderr %q, want 2 and %q", r.code, r.stdout, r.stderr, c.want)
			}
			assertOnlySessionDir(t, r)
		})
	}
}
