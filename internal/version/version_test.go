package version

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		tag  string
		want []int64
		ok   bool
	}{
		{"1.2.3", []int64{1, 2, 3}, true},
		{"v1.2.3", []int64{1, 2, 3}, true},
		{"v0.10.0", []int64{0, 10, 0}, true},
		{"1", []int64{1}, true},
		{"1.2.3.4", []int64{1, 2, 3, 4}, true},
		{"", nil, false},
		{"v", nil, false},
		{"1..2", nil, false},
		{".1", nil, false},
		{"1.", nil, false},
		{"1.2.x", nil, false},
		{"+1.2", nil, false},
		{"1.2.3-rc1", nil, false},
		{" 1.2", nil, false},
		{"9223372036854775807", []int64{9223372036854775807}, true},
		{"9223372036854775808", nil, false},
	}
	for _, c := range cases {
		got, ok := Parse(c.tag)
		if ok != c.ok {
			t.Errorf("Parse(%q) ok = %v, want %v (parts %v)", c.tag, ok, c.ok, got)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Parse(%q) = %v, want %v", c.tag, got, c.want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		name string
		pa   []int64
		oka  bool
		pb   []int64
		okb  bool
		want int
	}{
		{"equal", []int64{1, 2, 3}, true, []int64{1, 2, 3}, true, 0},
		{"newer patch", []int64{1, 2, 4}, true, []int64{1, 2, 3}, true, 1},
		{"older patch", []int64{1, 2, 3}, true, []int64{1, 2, 4}, true, -1},
		{"numeric not lexical", []int64{0, 10, 0}, true, []int64{0, 9, 9}, true, 1},
		{"missing component zero", []int64{1, 2}, true, []int64{1, 2, 0}, true, 0},
		{"longer gains component", []int64{1, 2, 1}, true, []int64{1, 2}, true, 1},
		{"parseable first", []int64{1}, true, nil, false, 1},
		{"unparseable second", nil, false, []int64{1}, true, -1},
		{"both unparseable", nil, false, nil, false, 0},
	}
	for _, c := range cases {
		if got := Compare(c.pa, c.oka, c.pb, c.okb); got != c.want {
			t.Errorf("%s: Compare(%v,%v,%v,%v) = %d, want %d", c.name, c.pa, c.oka, c.pb, c.okb, got, c.want)
		}
	}
}

func TestCompareTags(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "1.2.3", 0},
		{"v0.10.0", "0.9.9", 1},
		{"0.9.9", "v0.10.0", -1},
		{"v1.0.0", "0.1.1", 1},
		{"dev", "0.1.1", 2},
		{"0.1.1", "nightly", 2},
		{"", "", 2},
	}
	for _, c := range cases {
		if got := CompareTags(c.a, c.b); got != c.want {
			t.Errorf("CompareTags(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
