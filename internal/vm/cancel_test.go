package vm

import (
	"context"
	"testing"
	"time"
)

// Caller timeout closes the SSH session; OutputCtx must return instead of waiting out the remote sleep.
func TestOutputCtxCancelUnblocks(t *testing.T) {
	_, s := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	v, err := Dial(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	done := make(chan error, 1)
	go func() { _, err := v.OutputCtx(ctx, "sleep 4"); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("cancelled sleep returned nil error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OutputCtx waited out the remote sleep after ctx cancellation")
	}
}
