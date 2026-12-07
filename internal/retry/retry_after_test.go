package retry

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		h    http.Header
		want time.Duration
	}{
		{"absent", http.Header{}, 0},
		{"seconds", http.Header{"Retry-After": {"7"}}, 7 * time.Second},
		{"padded", http.Header{"Retry-After": {" 3 "}}, 3 * time.Second},
		{"zero", http.Header{"Retry-After": {"0"}}, 0},
		{"negative", http.Header{"Retry-After": {"-5"}}, 0},
		{"garbage", http.Header{"Retry-After": {"soon"}}, 0},
		{"http-date future", http.Header{"Retry-After": {now.Add(9 * time.Second).Format(http.TimeFormat)}}, 9 * time.Second},
		{"http-date past", http.Header{"Retry-After": {now.Add(-time.Minute).Format(http.TimeFormat)}}, 0},
	}
	for _, tc := range cases {
		if got := ParseRetryAfter(tc.h, now); got != tc.want {
			t.Errorf("%s: ParseRetryAfter = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A server Retry-After longer than the backoff wins; shorter loses; and
// Policy.Max still caps a long server hint so a hostile header cannot park
// the caller forever. errors.Is still reaches the wrapped failure.
func TestDoHonorsRetryAfter(t *testing.T) {
	old := sleep
	defer func() { sleep = old }()
	var waits []time.Duration
	sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	boom := errors.New("boom")

	waits = nil
	err := Do(context.Background(), Policy{Attempts: 3, Base: time.Second, Max: 30 * time.Second}, func() error {
		return After(boom, 7*time.Second)
	})
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom reachable through After", err)
	}
	if want := []time.Duration{7 * time.Second, 7 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Errorf("Retry-After waits = %v, want %v", waits, want)
	}

	waits = nil
	_ = Do(context.Background(), Policy{Attempts: 2, Base: 5 * time.Second, Max: 30 * time.Second}, func() error {
		return After(boom, time.Second)
	})
	if want := []time.Duration{5 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Errorf("short Retry-After waits = %v, want backoff %v", waits, want)
	}

	waits = nil
	_ = Do(context.Background(), Policy{Attempts: 2, Base: time.Second, Max: 4 * time.Second}, func() error {
		return After(boom, time.Hour)
	})
	if want := []time.Duration{4 * time.Second}; !reflect.DeepEqual(waits, want) {
		t.Errorf("capped waits = %v, want Max %v", waits, want)
	}

	if err := After(nil, time.Hour); err != nil {
		t.Errorf("After(nil, _) = %v, want nil", err)
	}
	if err := After(boom, 0); !errors.Is(err, boom) {
		t.Errorf("After(boom, 0) = %v, want boom unwrapped", err)
	}
}
