//go:build bugs

package doubleclose

import (
	"sync"
	"testing"
)

func TestConcurrentStop(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); s.Stop() }()
	}
	wg.Wait()
	<-s.done
}
