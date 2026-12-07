package session

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestSaveNewConcurrentNoClobber(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Now()
	// One winner; every other racer gets ErrExists and the file it reads back is the winner's.
	var wg sync.WaitGroup
	results := make(chan error, 32)
	for range 32 {
		wg.Go(func() {
			s := &Session{ID: NewID(t0), Backend: "ssh", Repo: "o/a", Created: t0}
			results <- st.SaveNew(s)
		})
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrExists):
		default:
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("SaveNew wins = %d, want 1", wins)
	}
	if _, err := st.Load(NewID(t0)); err != nil {
		t.Fatalf("winner file unreadable: %v", err)
	}
}
