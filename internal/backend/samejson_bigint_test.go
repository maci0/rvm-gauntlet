package backend

import "testing"

// sameJSON compares decoded values: float64 decoding equates distinct
// integers past 2^53 (9007199254740993 and ...92 both become
// 9007199254740992), so a grok-env write differing only in such a number
// read back as unchanged and deployGrokEnv skipped the write. Numbers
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
}
