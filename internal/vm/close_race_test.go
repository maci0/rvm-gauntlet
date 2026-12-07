package vm

import (
	"context"
	"sync"
	"testing"
)

func TestCloseConcurrent(t *testing.T) {
	for range 50 {
		_, s := setup(t)
		v, err := Dial(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 32 {
			wg.Go(func() {
				<-start
				v.Close()
			})
		}
		close(start)
		wg.Wait()
	}
}
