package backend

import (
	"strconv"
	"strings"
)

// normalizeJSONNumber renders a JSON number (already validated by
// encoding/json) in canonical decimal form — sign, digit string with
// leading/trailing zeros stripped, decimal exponent adjusted — so equal
// values compare byte-equal ("1e2" == "100" == "100.0", "-0" == "0") at
// cost linear in the spelling, never in the exponent. Any zero collapses
// to "0". Digits are never converted to a value, so overflow is
// impossible; the exponent saturates at 1<<62, which keeps equality
// exact for every spelling except two distinct values whose exponents
// both exceed the clamp and differ only past it — documents here are
// capped at 4 MiB, and grok env values never approach that; see the
// fuzz oracle ceiling note.
func normalizeJSONNumber(s string) (string, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else if strings.HasPrefix(s, "+") {
		return "", false
	}
	exp := int64(0)
	mant := s
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		mant = s[:i]
		e := s[i+1:]
		esign := int64(1)
		if strings.HasPrefix(e, "-") {
			esign, e = -1, e[1:]
		} else if strings.HasPrefix(e, "+") {
			e = e[1:]
		}
		var ev int64
		for _, c := range e {
			if c < '0' || c > '9' {
				return "", false
			}
			ev = ev*10 + int64(c-'0')
			if ev > 1<<62 {
				ev = 1 << 62
				break
			}
		}
		exp = esign * ev
	}
	intPart, fracPart, _ := strings.Cut(mant, ".")
	digits := intPart + fracPart
	pointPos := int64(len(intPart)) + exp
	lead := 0
	for lead < len(digits) && digits[lead] == '0' {
		lead++
	}
	if lead == len(digits) {
		return "0", true
	}
	pointPos -= int64(lead)
	digits = strings.TrimRight(digits[lead:], "0")
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(digits)
	b.WriteByte('e')
	b.WriteString(strconv.FormatInt(pointPos, 10))
	return b.String(), true
}
