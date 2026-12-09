package backend

import "testing"

// sameJSON compares decoded values: float64 decoding equates distinct
// integers past 2^53 (9007199254740993 and ...92 both become
// 9007199254740992), so a grok-env write differing only in such a number
// read back as unchanged and deployGrokEnvFrom skipped the write. Numbers
// must compare exactly (UseNumber), while reformatting (1e2 vs 100,
// key order, escapes) still matches.
func TestSameJSONBigIntExact(t *testing.T) {
	if sameJSON(`{"n":9007199254740993}`, `{"n":9007199254740992}`) {
		t.Error("sameJSON equated distinct big integers via float64")
	}
	if !sameJSON(`{"n":9007199254740993}`, `{"n":9007199254740993}`) {
		t.Error("sameJSON rejected identical big integers")
	}
	if !sameJSON(`{"n":1e2}`, `{"n":100}`) {
		t.Error("sameJSON rejected reformatted equal numbers")
	}
	if !sameJSON("{\"a\":\"caf\\u00e9\"}", "{\"a\":\"café\"}") {
		t.Error("sameJSON rejected escape-reformatted strings")
	}
	// Exactly one document per side: trailing garbage or a second
	// document is not the same value (the decode used to stop at the
	// first value and ignore the tail).
	if sameJSON(`{} garbage`, `{}`) {
		t.Error("sameJSON equated a document with trailing garbage")
	}
	if sameJSON(`{} {}`, `{}`) {
		t.Error("sameJSON equated a document with a trailing second document")
	}
	// Absurd exponents compare in normalized form without materializing
	// 10^exp: identical spellings are equal, a changed mantissa is not.
	if !sameJSON(`{"n":1e100000000}`, `{"n":1e100000000}`) {
		t.Error("sameJSON rejected identical huge-exponent numbers")
	}
	if sameJSON(`{"n":1e100000000}`, `{"n":2e100000000}`) {
		t.Error("sameJSON equated distinct huge-exponent numbers")
	}
	if !sameJSON(`{"n":100.0}`, `{"n":100}`) || !sameJSON(`-0`, `0`) || !sameJSON(`0.001`, `1e-3`) {
		t.Error("sameJSON rejected reformatted equal numbers")
	}
}
