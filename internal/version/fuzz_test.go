package version

import (
	"math/big"
	"strconv"
	"strings"
	"testing"
)

// FuzzParseAndCompare fuzzes Parse/Compare/CompareTags, the shared
// release-tag parser behind cli's self-update ordering and github's
// cache pruning. Tags arrive from the GitHub API document and from
// on-disk cache directory names, so acceptance must be exact: an
// optional leading v, dot-separated ASCII-digit components only, each
// fitting int64. Anything accepted must re-encode canonically and
// re-parse identically, and ordering must match big-integer comparison
// (no overflow wrap), be antisymmetric and reflexive. CompareTags
// must agree: 2 iff either side is unparseable, else Compare's result.
// The exported API is also exercised from other packages' fuzz tests,
// but this package had no harness of its own: a regression in Parse's
// digit/overflow gate was only reachable via those wider surfaces.
func FuzzParseAndCompare(f *testing.F) {
	for _, s := range []string{
		"v1.2.3",
		"1.2.3",
		"v0.10.0",
		"1",
		"v1.2.3.4.5",
		"v01.02.003",
		"v9223372036854775807.0.0",
		"v9223372036854775808.0.0",
		"v99999999999999999999999999.0.0",
		"v18446744073709551615.0.0",
		"",
		"v",
		"vv1.2.3",
		"V1.2.3",
		"1..2",
		".1",
		"1.",
		"1.2.x",
		"+1.2",
		"-1.2",
		"1.2.3-rc1",
		"1.2.3+build",
		" 1.2",
		"1.2 ",
		"1.2.3\n4",
		"\ufeff1.2.3",
		"١.2.3", // Arabic-Indic digit: ParseInt would reject, digit scan must too
		"１.２.３", // fullwidth digits
		"v1_000.0.0",
		"0x10.0.0",
	} {
		f.Add(s, "v1.2.3")
		f.Add("v1.2.3", s)
	}
	f.Fuzz(func(t *testing.T, tag, other string) {
		if len(tag) > 512 || len(other) > 512 {
			return
		}
		// Independent oracle: shape + big.Int range, not Parse itself.
		oracle := func(s string) ([]*big.Int, bool) {
			rest := strings.TrimPrefix(s, "v")
			if rest == "" {
				return nil, false
			}
			parts := strings.Split(rest, ".")
			out := make([]*big.Int, len(parts))
			for i, p := range parts {
				if p == "" {
					return nil, false
				}
				for _, r := range p {
					if r < '0' || r > '9' {
						return nil, false
					}
				}
				n, ok := new(big.Int).SetString(p, 10)
				if !ok || !n.IsInt64() || n.Sign() < 0 {
					return nil, false
				}
				out[i] = n
			}
			return out, true
		}
		wantParts, wantOK := oracle(tag)
		parts, ok := Parse(tag)
		if ok != wantOK {
			t.Fatalf("Parse(%q) ok = %v, want %v (parts %v)", tag, ok, wantOK, parts)
		}
		if !ok {
			if parts != nil {
				t.Fatalf("Parse(%q) = %v,false; want nil on reject", tag, parts)
			}
		} else {
			if len(parts) != len(wantParts) {
				t.Fatalf("Parse(%q) = %v, want %d components", tag, parts, len(wantParts))
			}
			var sb strings.Builder
			for i, n := range parts {
				if n < 0 {
					t.Fatalf("Parse(%q) component %d = %d, want >= 0", tag, i, n)
				}
				if !wantParts[i].IsInt64() || wantParts[i].Int64() != n {
					t.Fatalf("Parse(%q) component %d = %d, want %s", tag, i, n, wantParts[i].String())
				}
				if i > 0 {
					sb.WriteByte('.')
				}
				sb.WriteString(strconv.FormatInt(n, 10))
			}
			// Canonical form (no v, no leading zeros) re-parses identically,
			// and carries the v-prefix form to the same components.
			for _, canon := range []string{sb.String(), "v" + sb.String()} {
				again, ok2 := Parse(canon)
				if !ok2 || len(again) != len(parts) {
					t.Fatalf("Parse(%q) = %v,%v, but canonical %q does not re-parse: %v,%v", tag, parts, ok, canon, again, ok2)
				}
				for i := range parts {
					if again[i] != parts[i] {
						t.Fatalf("Parse(%q) canonical %q component %d drift: %d != %d", tag, canon, i, again[i], parts[i])
					}
				}
			}
		}
		// Ordering: oracle via big.Int (missing component = 0);
		// Compare must match it, be antisymmetric and reflexive.
		pa, oka := Parse(tag)
		pb, okb := Parse(other)
		_, okaW := oracle(tag)
		pbW, okbW := oracle(other)
		ab := Compare(pa, oka, pb, okb)
		ba := Compare(pb, okb, pa, oka)
		if ab < -1 || ab > 1 {
			t.Fatalf("Compare(%q,%q) = %d, want -1/0/1", tag, other, ab)
		}
		if ab != -ba {
			t.Fatalf("Compare(%q,%q) = %d not antisymmetric (%d)", tag, other, ab, ba)
		}
		if c := Compare(pa, oka, pa, oka); c != 0 {
			t.Fatalf("Compare(%q,%q) = %d, want 0 (reflexive)", tag, tag, c)
		}
		if okaW && okbW {
			want := 0
			for i := range max(len(wantParts), len(pbW)) {
				var x, y *big.Int
				if i < len(wantParts) {
					x = wantParts[i]
				} else {
					x = big.NewInt(0)
				}
				if i < len(pbW) {
					y = pbW[i]
				} else {
					y = big.NewInt(0)
				}
				if c := x.Cmp(y); c != 0 {
					want = c
					break
				}
			}
			if ab != want {
				t.Fatalf("Compare(%q,%q) = %d, want %d (big.Int oracle)", tag, other, ab, want)
			}
		} else if okaW != okbW {
			want := -1
			if okaW {
				want = 1
			}
			if ab != want {
				t.Fatalf("Compare(%q,%q) = %d, want %d (parseable first)", tag, other, ab, want)
			}
		}
		// CompareTags agreement: 2 iff either side unparseable.
		ct := CompareTags(tag, other)
		if !okaW || !okbW {
			if ct != 2 {
				t.Fatalf("CompareTags(%q,%q) = %d, want 2 for unparseable input", tag, other, ct)
			}
		} else if ct != ab {
			t.Fatalf("CompareTags(%q,%q) = %d, want %d (Compare agreement)", tag, other, ct, ab)
		}
		if cr := CompareTags(other, tag); cr != -ct && !(ct == 2 && cr == 2) {
			t.Fatalf("CompareTags(%q,%q) = %d, reverse = %d not antisymmetric", tag, other, ct, cr)
		}
	})
}
