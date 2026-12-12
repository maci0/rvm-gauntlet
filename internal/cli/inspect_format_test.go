package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestInspectFormat(t *testing.T) {
	a, s, out := streamCmdFixture(t)
	s.Profile = "shell"
	s.Name = "worker"
	s.Labels = []string{"role=demo"}
	if err := a.Store.SaveNew(s); err != nil {
		t.Fatal(err)
	}
	if err := a.dispatch(t.Context(), []string{"inspect", "--format", "{{.ID}} {{.Name}} {{.Run}} {{index .Labels 0}} {{.Inventory.OS}}", s.Name}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.HasPrefix(got, s.ID+" worker disabled role=demo ") || strings.Count(got, "\n") != 1 || strings.Contains(got, "<nil>") {
		t.Fatalf("inspect format = %q", got)
	}
	out.Reset()
	var usage usageError
	if err := a.dispatch(t.Context(), []string{"inspect", "--format=prefix {{.Nonexistent}}", s.ID}); !errors.As(err, &usage) || out.Len() != 0 {
		t.Fatalf("failed template wrote %q, returned %v", out, err)
	}
}

func TestInspectFormatUsage(t *testing.T) {
	a, _, out := streamCmdFixture(t)
	for _, args := range [][]string{
		{"inspect", "--format={{", "0101-000000"},
		{"-o", "json", "inspect", "--format={{.ID}}", "0101-000000"},
	} {
		var usage usageError
		if err := a.dispatch(t.Context(), args); !errors.As(err, &usage) || out.Len() != 0 {
			t.Fatalf("%v wrote %q, returned %v", args, out, err)
		}
	}
	out.Reset()
	if err := a.dispatch(t.Context(), []string{"help", "inspect"}); err != nil || !strings.Contains(out.String(), "--format") {
		t.Fatalf("help inspect = %q, %v", out, err)
	}
	sc := schemaFor(t, "inspect")
	if len(sc.Args) != 2 || sc.Args[1].Name != "--format" {
		t.Fatalf("inspect schema args = %+v", sc.Args)
	}
}
