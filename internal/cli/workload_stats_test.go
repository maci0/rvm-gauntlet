package cli

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStatsAllSnapshot(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux /proc telemetry")
	}
	a, s, out := streamCmdFixture(t)
	other := *s
	other.ID = "1207-150001"
	for _, target := range []string{s.ID, other.ID} {
		other.ID = target
		if err := a.Store.SaveNew(&other); err != nil {
			t.Fatal(err)
		}
	}
	a.json = true
	if err := a.dispatch(t.Context(), []string{"stats", "--all", "--no-stream"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two samples: %s", out)
	}
	seen := make(map[string]bool)
	for _, line := range lines {
		var sample struct {
			ID        string `json:"id"`
			CPUBusy   *uint  `json:"cpu_percent"`
			MemoryKiB uint   `json:"memory_total_kib"`
		}
		if err := json.Unmarshal([]byte(line), &sample); err != nil || sample.CPUBusy == nil || *sample.CPUBusy > 100 || sample.MemoryKiB == 0 {
			t.Fatalf("invalid sample: %s, %v", line, err)
		}
		seen[sample.ID] = true
	}
	if !seen[s.ID] || !seen[other.ID] {
		t.Fatalf("missing session samples: %s", out)
	}
}

func TestStatsAllStream(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux /proc telemetry")
	}
	a, s, out := streamCmdFixture(t)
	if err := a.Store.SaveNew(s); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rounds := 0
	a.Sleep = func(ctx context.Context, _ time.Duration) error {
		rounds++
		if rounds == 2 {
			cancel()
		}
		return ctx.Err()
	}
	err := a.stats(ctx, []string{"--all"})
	if !errors.Is(err, context.Canceled) || strings.Count(out.String(), "CPU ") != 2 {
		t.Fatalf("stats stream: %q, %v", out, err)
	}
}
