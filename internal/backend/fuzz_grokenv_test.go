package backend

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzWithBootTerminal fuzzes withBootTerminal, which splices a boot
// terminal into the repo's personal Grok environment.json (untrusted peer
// JSON from the Grok RPC; every key besides "terminals"/"start" is user
// config). The splice must preserve every other key's JSON value, drop each
// existing boot terminal (any shape), keep non-boot terminals in order, add
// exactly the requested boot terminal (or none, for removal), and refuse,
// not discard, a non-object document or non-list-of-objects terminals. A
// panic wedges every grok launch; a dropped user key/terminal destroys
// config the launch does not own.
func FuzzWithBootTerminal(f *testing.F) {
	for _, s := range []string{
		``,
		`{}`,
		`null`,
		`{"install":"make deps"}`,
		`{"start":"make up","terminals":[{"name":"db","command":"pg_ctl start"}]}`,
		`{"start":"` + bootStart + `","terminals":[{"name":"` + bootTerminal + `","command":"old"}]}`,
		`{"terminals":[{"name":"` + bootTerminal + `","command":"old"},{"name":"db","command":"x"},{"name":"` + bootTerminal + `","command":"older"}]}`,
		`{"terminals":[{"name":1},{"command":"noname"},null,{},[]]}`,
		`{"terminals":"x"}`,
		`{"terminals":[1,"x"]}`,
		`[1]`,
		`"text"`,
		`42`,
		`{bad`,
		`{"terminals":[]}`,
		`{"big":9007199254740993,"nested":{"a":[1,2.5,null,true]},"start":42}`,
		`{"start":"` + bootStart + `","terminals":[{"name":"db"}]}`,
		"{\"install\":\"caf\\u00e9\",\"terminals\":[{\"name\":\"caf\\u00e9\"}]}",
	} {
		f.Add([]byte(s), "run-me")
		f.Add([]byte(s), "")
	}
	f.Add([]byte(`{"terminals":[{"name":""]}`), "x")
	f.Add([]byte("\xff"), "x")
	f.Add([]byte(`{}`), "\xff")
	f.Fuzz(func(t *testing.T, envJSON []byte, command string) {
		if len(envJSON) > 4096 || len(command) > 512 {
			return
		}
		// Invalid UTF-8 in envJSON (untrusted) must refuse, never succeed
		// with values encoding/json replaced by U+FFFD. command is sortie's
		// base64 block in production (always valid UTF-8); with an invalid
		// one, only no-panic is demanded (json.Marshal replaces bad bytes).
		if !utf8.Valid(envJSON) || !utf8.ValidString(command) {
			_, _ = withBootTerminal(string(envJSON), command)
			return
		}
		// Malformed envJSON must refuse with an empty result, never panic
		// or emit a half-write.
		out, err := withBootTerminal(string(envJSON), command)
		// Independent classification: blank or a JSON object; terminals,
		// when present and not null, a list of objects.
		var obj map[string]json.RawMessage
		bad := false
		if strings.TrimSpace(string(envJSON)) != "" {
			if uerr := json.Unmarshal(envJSON, &obj); uerr != nil || obj == nil && !bytes.Equal(bytes.TrimSpace(envJSON), []byte("null")) {
				// `null` unmarshals to a nil map without error (the splice
				// treats it as empty); any other non-object (array, string,
				// number) errors into a map target and must refuse.
				if uerr != nil {
					bad = true
				} else if !bytes.Equal(bytes.TrimSpace(envJSON), []byte("null")) {
					bad = true
				}
			}
		}
		var terms []map[string]json.RawMessage
		if !bad && obj != nil {
			if raw, ok := obj["terminals"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				if uerr := json.Unmarshal(raw, &terms); uerr != nil {
					bad = true
				}
			}
		}
		if bad {
			if err == nil {
				t.Fatalf("withBootTerminal(%q, %q) = %q, want error for malformed environment", envJSON, command, out)
			}
			if out != "" {
				t.Fatalf("withBootTerminal(%q, %q) returned %q with error %v, want empty", envJSON, command, out, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("withBootTerminal(%q, %q): %v", envJSON, command, err)
		}
		// Output must be valid JSON with the splice applied.
		var got map[string]json.RawMessage
		if uerr := json.Unmarshal([]byte(out), &got); uerr != nil {
			t.Fatalf("withBootTerminal(%q, %q) produced undecodable output (%v):\n%s", envJSON, command, uerr, out)
		}
		// Every other key keeps its exact JSON value.
		for k, v := range obj {
			if k == "terminals" || k == "start" {
				continue
			}
			nv, ok := got[k]
			if !ok {
				t.Fatalf("withBootTerminal(%q, %q) dropped key %q:\n%s", envJSON, command, k, out)
			}
			var want, have any
			if uerr := json.Unmarshal(v, &want); uerr != nil {
				t.Fatalf("oracle: input key %q does not decode: %v", k, uerr)
			}
			if uerr := json.Unmarshal(nv, &have); uerr != nil || !reflect.DeepEqual(want, have) {
				t.Fatalf("withBootTerminal(%q, %q) changed key %q: want %s got %s (%v)", envJSON, command, k, v, nv, uerr)
			}
		}
		// start: a user's start survives; the added boot terminal gains
		// one only when the input had none; removal drops only the boot
		// marker's start.
		rawStart, hadStart := obj["start"]
		gotStart, hasStart := got["start"]
		switch {
		case command != "" && !hadStart:
			var s string
			if !hasStart || json.Unmarshal(gotStart, &s) != nil || s != bootStart {
				t.Fatalf("withBootTerminal(%q, %q): want added start %q, got %s", envJSON, command, bootStart, gotStart)
			}
		case command == "" && hadStart && bytes.Equal(bytes.TrimSpace(rawStart), []byte(strconvQuote(bootStart))):
			if hasStart {
				t.Fatalf("withBootTerminal(%q, %q): boot start not removed: %s", envJSON, command, gotStart)
			}
		default:
			if hadStart != hasStart || (hadStart && !bytes.Equal(compactBytes(rawStart), compactBytes(gotStart))) {
				t.Fatalf("withBootTerminal(%q, %q): start changed: had %s present=%v, got %s present=%v", envJSON, command, rawStart, hadStart, gotStart, hasStart)
			}
		}
		// terminals: non-boot inputs survive in order (same JSON values);
		// all boot inputs are gone; command != "" appends exactly one
		// {name,command} boot terminal last.
		var kept []map[string]json.RawMessage
		for _, term := range terms {
			var name string
			if json.Unmarshal(term["name"], &name) == nil && name == bootTerminal {
				continue
			}
			kept = append(kept, term)
		}
		var gotTerms []map[string]json.RawMessage
		if raw, ok := got["terminals"]; !ok {
			t.Fatalf("withBootTerminal(%q, %q) dropped terminals:\n%s", envJSON, command, out)
		} else if uerr := json.Unmarshal(raw, &gotTerms); uerr != nil {
			t.Fatalf("withBootTerminal(%q, %q) produced non-list terminals (%v):\n%s", envJSON, command, uerr, out)
		}
		want := len(kept)
		if command != "" {
			want++
		}
		if len(gotTerms) != want {
			t.Fatalf("withBootTerminal(%q, %q): terminals = %d, want %d (kept %d + boot %v):\n%s", envJSON, command, len(gotTerms), want, len(kept), command != "", out)
		}
		for i, term := range kept {
			if !reflect.DeepEqual(term, gotTerms[i]) {
				t.Fatalf("withBootTerminal(%q, %q): terminal %d changed: want %v got %v", envJSON, command, i, term, gotTerms[i])
			}
		}
		if command != "" {
			last := gotTerms[len(gotTerms)-1]
			var name, cmd string
			if json.Unmarshal(last["name"], &name) != nil || json.Unmarshal(last["command"], &cmd) != nil || name != bootTerminal || cmd != command {
				t.Fatalf("withBootTerminal(%q, %q): appended terminal = %v, want {%q %q}", envJSON, command, last, bootTerminal, command)
			}
			if len(last) != 2 {
				t.Fatalf("withBootTerminal(%q, %q): appended terminal has extra keys %v", envJSON, command, last)
			}
		}
		// Re-splicing converges across the persistence boundary: the same
		// command is a fixed point (no duplicate boot terminal), removal
		// is idempotent.
		again, aerr := withBootTerminal(out, command)
		if aerr != nil {
			t.Fatalf("withBootTerminal rerun on own output (%q, %q): %v", out, command, aerr)
		}
		var a, b any
		if json.Unmarshal([]byte(out), &a) != nil || json.Unmarshal([]byte(again), &b) != nil || !reflect.DeepEqual(a, b) {
			t.Fatalf("withBootTerminal(%q, %q) not a fixed point:\nfirst  %s\nsecond %s", out, command, out, again)
		}
		// Removal after an add restores the kept terminals and other
		// keys: the boot round-trip is lossless.
		if command != "" {
			reset, rerr := withBootTerminal(out, "")
			if rerr != nil {
				t.Fatalf("withBootTerminal removal on own output: %v", rerr)
			}
			var robj map[string]json.RawMessage
			if uerr := json.Unmarshal([]byte(reset), &robj); uerr != nil {
				t.Fatalf("removal output undecodable: %v\n%s", uerr, reset)
			}
			for k, v := range obj {
				if k == "terminals" || k == "start" {
					continue
				}
				nv, ok := robj[k]
				if !ok {
					t.Fatalf("add+remove dropped key %q", k)
				}
				var wantV, haveV any
				_ = json.Unmarshal(v, &wantV)
				_ = json.Unmarshal(nv, &haveV)
				if !reflect.DeepEqual(wantV, haveV) {
					t.Fatalf("add+remove changed key %q: want %s got %s", k, v, nv)
				}
			}
			var rterms []map[string]json.RawMessage
			if uerr := json.Unmarshal(robj["terminals"], &rterms); uerr != nil || len(rterms) != len(kept) {
				t.Fatalf("add+remove terminals = %v (%v), want %d kept", rterms, uerr, len(kept))
			}
			for i, term := range kept {
				if !reflect.DeepEqual(term, rterms[i]) {
					t.Fatalf("add+remove terminal %d changed: want %v got %v", i, term, rterms[i])
				}
			}
		}
	})
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func compactBytes(b []byte) []byte {
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		return b
	}
	return buf.Bytes()
}
