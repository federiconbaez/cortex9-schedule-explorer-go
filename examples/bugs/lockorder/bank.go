//go:build bugs

// Package lockorder: transferencias que toman los locks de las cuentas en el orden de los argumentos.
package lockorder

import "sync"

// Account es una cuenta con su propio lock.
type Account struct {
	mu      sync.Mutex
	balance int
}

// Transfer mueve amount de from a to. Bug: dos transferencias opuestas toman los locks en orden inverso.
func Transfer(from, to *Account, amount int) {
	from.mu.Lock()
	defer from.mu.Unlock()
	to.mu.Lock()
	defer to.mu.Unlock()
	from.balance -= amount
	to.balance += amount
}
