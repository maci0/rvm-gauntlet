package backend

import (
	"encoding/json"
	"io"
	"math/big"
	"strings"
	"testing"
)

// FuzzSameJSON fuzzes sameJSON, the equality gate deployGrokEnv uses to
// skip a redundant environment write: a false equal skips a needed write,
// a false unequal rewrites every launch, and a hang on a crafted exponent
// wedges the launch. Inputs are arbitrary text from the on-disk/remote
// grok env document, so trailing garbage, duplicate keys, huge exponents
// and deep nesting are all in scope. Oracle: an independent decoder
// (exactly one document per side, big.Rat numbers) — except that big.Rat
// refuses exponents past its limits, where the only honest oracle is
// reflexivity plus "identical spelling ⇒ equal" (normalizeJSONNumber is
// linear in the spelling, so absurd exponents must neither hang nor
// self-unequal).
func FuzzSameJSON(f *testing.F) {
	for _, s := range [][2]string{
		{`{}`, `{}`},
		{"{}\n", `{}`},
		{`{} garbage`, `{}`},
		{`{} {}`, `{}`},
		{`{"a":1,"a":2}`, `{"a":2}`},
		{`{"n":9007199254740993}`, `{"n":9007199254740992}`},
		{`{"n":1e2}`, `{"n":100}`},
		{`-0`, `0`},
		{`null`, `null`},
		{``, ``},
		{`{"n":1e100000000}`, `{"n":1e100000000}`},
		{`{"n":1e100000000}`, `{"n":2e100000000}`},
		{`[1,[2,{"x":"y"}]]`, `[1,[2,{"x":"y"}]]`},
		{`{"a":"café"}`, `{"a":"caf\u00e9"}`},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a) > 1<<20 || len(b) > 1<<20 {
			return
		}
		got := sameJSON(a, b)
		// Reflexivity on every input that is one strict document:
		// identical bytes must compare equal, however absurd the
		// exponents (the big.Rat ceiling: past ~1e7 the old code
		// returned false for a document compared with itself).
		if _, ok := oracleValue(a); ok && !sameJSON(a, a) {
			t.Fatalf("sameJSON(%q, %q): identical strict documents unequal", a, a)
		}
		va, oka := oracleValue(a)
		vb, okb := oracleValue(b)
		if got && (!oka || !okb) {
			t.Fatalf("sameJSON(%q, %q) = true but a side is not exactly one JSON document", a, b)
		}
		if !oka || !okb {
			return
		}
		if want, decided := oracleEqual(va, vb); decided && got != want {
			t.Fatalf("sameJSON(%q, %q) = %v, oracle %v", a, b, got, want)
		}
	})
}

// oracleValue decodes exactly one JSON document (second decode must be
// EOF) with UseNumber; ok is false for empty, trailing-data, or invalid.
func oracleValue(s string) (any, bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, false
	}
	return v, true
}

// oracleEqual compares with big.Rat numbers. decided is false when a
// number's exponent exceeds what big.Rat will materialize (|exp| > 1e6):
// such pairs are covered only by reflexivity/disequality of a changed
// mantissa, which normalizeJSONNumber decides exactly.
func oracleEqual(a, b any) (eq, decided bool) {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false, true
		}
		for k, x := range av {
			y, ok := bv[k]
			if !ok {
				return false, true
			}
			e, d := oracleEqual(x, y)
			if !d {
				return false, false
			}
			if !e {
				return false, true
			}
		}
		return true, true
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false, true
		}
		for i := range av {
			e, d := oracleEqual(av[i], bv[i])
			if !d {
				return false, false
			}
			if !e {
				return false, true
			}
		}
		return true, true
	case json.Number:
		bv, ok := b.(json.Number)
		if !ok {
			return false, true
		}
		if !oracleExpOK(string(av)) || !oracleExpOK(string(bv)) {
			return false, false
		}
		ar, aok := new(big.Rat).SetString(string(av))
		br, bok := new(big.Rat).SetString(string(bv))
		if !aok || !bok {
			return false, false
		}
		return ar.Cmp(br) == 0, true
	default:
		return a == b, true
	}
}

func oracleExpOK(s string) bool {
	i := strings.IndexAny(s, "eE")
	if i < 0 {
		return true
	}
	e := s[i+1:]
	neg := strings.HasPrefix(e, "-")
	e = strings.TrimPrefix(e, "+")
	e = strings.TrimPrefix(e, "-")
	if len(e) > 7 {
		return false
	}
	var v int64
	for _, c := range e {
		v = v*10 + int64(c-'0')
	}
	_ = neg
	return v <= 1000000
}
