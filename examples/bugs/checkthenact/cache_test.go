//go:build bugs

package checkthenact

import (
	"sync"
	"testing"
)

func TestLoadsOncePerKey(t *testing.T) {
	c := New(func(k string) int { return len(k) })
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); c.Get("costoso") }()
	}
	wg.Wait()
	if n := c.Loads(); n != 1 {
		t.Errorf("load se llamó %d veces para la misma clave", n)
	}
}
