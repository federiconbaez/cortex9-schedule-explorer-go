// Package bank es la versión corregida de examples/bugs/lockorder: los locks se toman en orden de id.
package bank

import "sync"

// Account es una cuenta con id único y su propio lock.
type Account struct {
	ID      int
	mu      sync.Mutex
	balance int
}

// Transfer mueve amount de from a to tomando siempre primero el lock de menor id.
func Transfer(from, to *Account, amount int) {
	first, second := from, to
	if second.ID < first.ID {
		first, second = second, first
	}
	first.mu.Lock()
	defer first.mu.Unlock()
	second.mu.Lock()
	defer second.mu.Unlock()
	from.balance -= amount
	to.balance += amount
}
