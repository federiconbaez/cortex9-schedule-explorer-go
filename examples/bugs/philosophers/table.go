//go:build bugs

// Package philosophers: la cena de los filósofos con todos tomando primero el tenedor izquierdo.
package philosophers

import "sync"

// Dine hace comer una vez a n filósofos. Bug: si todos toman el izquierdo a la vez, nadie consigue el derecho.
func Dine(n int) int {
	forks := make([]sync.Mutex, n)
	var mu sync.Mutex
	meals := 0
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			left, right := &forks[i], &forks[(i+1)%n]
			left.Lock()
			right.Lock()
			mu.Lock()
			meals++
			mu.Unlock()
			right.Unlock()
			left.Unlock()
		}()
	}
	wg.Wait()
	return meals
}
