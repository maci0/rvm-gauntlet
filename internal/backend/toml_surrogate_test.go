package backend

import "testing"

// TOML \u/\U escapes naming surrogate halves or out-of-range values are
// not scalar values: tomlUnquote must fail, not emit U+FFFD (which would
// dedup a corrupt entry onto a real replacement-char path, or turn a
// would-be astral pair into two replacement chars).
func TestTomlUnquoteRejectsSurrogatesAndOverflow(t *testing.T) {
	t.Parallel()
	for _, q := range []string{`"\ud800"`, `"\udc00"`, `"\ud83d\ude00"`, `"\U0000D800"`, `"\U00110000"`, `"\UFFFFFFFF"`} {
		if v, err := tomlUnquote(q); err == nil {
			t.Errorf("tomlUnquote(%q) = %q, want error", q, v)
		}
	}
	// Valid escapes still decode: BMP, astral via \U, and an escaped
	// backslash followed by literal u0041.
	for _, tc := range []struct{ q, want string }{
		{`"\u00e9"`, "\u00e9"},
		{`"\U0001F600"`, "\U0001F600"},
		{`"\\u0041"`, `\u0041`},
	} {
		if v, err := tomlUnquote(tc.q); err != nil || v != tc.want {
			t.Errorf("tomlUnquote(%q) = %q, %v; want %q", tc.q, v, err, tc.want)
		}
	}
}
