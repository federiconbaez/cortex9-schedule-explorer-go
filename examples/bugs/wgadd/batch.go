//go:build bugs

// Package wgadd: WaitGroup.Add dentro de la goroutine en lugar de antes del go.
package wgadd

import (
	"sort"
	"sync"
)

// Process procesa los ítems en paralelo mientras prepara el índice y devuelve cuántos procesó.
// Bug: Add corre adentro de cada goroutine, así que Wait puede volver antes de que se sumen.
func Process(items []int) (int, []int) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range items {
		go func() {
			wg.Add(1)
			defer wg.Done()
			mu.Lock()
			done++
			mu.Unlock()
		}()
	}
	index := make([]int, 20000)
	for i := range index {
		index[i] = (i * 7919) % len(index)
	}
	sort.Ints(index)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return done, index
}
