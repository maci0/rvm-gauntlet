package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/session"
)

func TestSessionExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	const id = "20261212-090000"
	src := session.Store{Dir: t.TempDir()}
	dst := session.Store{Dir: t.TempDir()}
	original := &session.Session{
		ID: id, Name: "worker", Backend: "ssh", Transport: session.TransportSSH, Addr: "worker.example:22", User: "runner",
		Profile: "shell", Args: []string{"unique-secret-argv"}, Dir: filepath.Join(t.TempDir(), "private-source-dir"),
	}
	if err := src.SaveNew(original); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	app := &App{Out: &out, Store: src}
	if err := app.dispatch(ctx, []string{"session", "export", original.Name}); err != nil {
		t.Fatal(err)
	}
	for _, sensitive := range []string{"unique-secret-argv", "private-source-dir", "deploy_key", "topic", "\"args\""} {
		if strings.Contains(out.String(), sensitive) {
			t.Fatalf("session export includes %q", sensitive)
		}
	}
	export := filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(export, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	app.Store = dst
	app.json = true
	args := []string{"session", "import", export}
	if err := app.dispatch(ctx, args); err != nil {
		t.Fatal(err)
	}
	var result sessionTransferResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Action != "import" || result.ID != id || result.Record != nil {
		t.Fatalf("import response = %s, %v", &out, err)
	}
	imported, err := dst.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Addr != original.Addr || imported.User != original.User || imported.Name != original.Name || imported.Dir != "" || len(imported.Args) != 0 {
		t.Fatalf("imported record = %+v", imported)
	}
	if err := app.dispatch(ctx, args); !errors.Is(err, session.ErrExists) {
		t.Fatalf("duplicate import returned %v", err)
	}
}

func TestSessionExportAndRecoverPrivateCloudRecord(t *testing.T) {
	ctx := context.Background()
	const id = "20261212-100000"
	const address = "tcabcdefghijklmnopqrstuvwxyz0123"
	src := session.Store{Dir: t.TempDir()}
	dst := session.Store{Dir: t.TempDir()}
	if err := src.SaveNew(&session.Session{ID: id, Backend: "grok", Transport: session.TransportTailcat, Addr: address, Agent: "bc-private-handle", Args: []string{"private-argument"}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	app := &App{Out: &out, Store: src}
	if err := app.dispatch(ctx, []string{"session", "export", id}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), address) || strings.Contains(out.String(), "bc-private-handle") || strings.Contains(out.String(), "private-argument") {
		t.Fatal("cloud export exposed private fields")
	}
	var export sessionTransferResult
	if err := json.Unmarshal(out.Bytes(), &export); err != nil || export.Record == nil || export.Record.Importable {
		t.Fatalf("cloud export = %s, %v", &out, err)
	}
	portable := filepath.Join(t.TempDir(), "portable.json")
	if err := os.WriteFile(portable, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	app.Store = dst
	if err := app.dispatch(ctx, []string{"session", "import", portable}); err == nil {
		t.Fatal("accepted a portable cloud record without a usable connection")
	}
	out.Reset()
	if err := app.dispatch(ctx, []string{"session", "recover", filepath.Join(src.Dir, id+".json")}); err != nil {
		t.Fatal(err)
	}
	if out.String() != id+"\n" {
		t.Fatalf("recovery output: %q", &out)
	}
	recovered, err := dst.Load(id)
	if err != nil || recovered.Addr != address {
		t.Fatalf("recovery did not preserve the private connection: %v", err)
	}
}

func TestSessionImportRejectsInvalidDataBeforeWriting(t *testing.T) {
	const id = "20261212-110000"
	base := `{"action":"export","id":"` + id + `","record":{"version":1,"id":"` + id + `","backend":"ssh","importable":true,"ssh_host":"user@worker.example:22"`
	dir := t.TempDir()
	app := &App{Out: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(dir, "store")}}
	file := filepath.Join(dir, "input.json")
	for name, content := range map[string]string{
		"unknown secret field": base + `,"topic":"private"}}`,
		"duplicate key":        base + `,"VERSION":1}}`,
		"unsafe workdir":       base + `,"workdir":"/"}}`,
		"trailing object":      base + `}}{}`,
		"oversize":             base + `}}` + strings.Repeat(" ", maxSessionExportBytes),
		"mismatched ID":        strings.Replace(base+`}}`, id, "20261212-120000", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(file, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			if err := app.dispatch(context.Background(), []string{"session", "import", file}); err == nil {
				t.Fatal("unsafe import succeeded")
			}
			if _, err := os.Stat(app.Store.Dir); !os.IsNotExist(err) {
				t.Fatalf("unsafe import touched the destination store: %v", err)
			}
		})
	}
}

func TestSessionRecoverDoesNotEchoPrivateMalformedRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "20261212-130000.json")
	if err := os.WriteFile(path, []byte(`{"created":"private-input-marker"}`), 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{Out: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"session", "recover", path})
	if err == nil || strings.Contains(err.Error(), "private-input-marker") {
		t.Fatal("recovery must reject the malformed backup without echoing its contents")
	}
}
