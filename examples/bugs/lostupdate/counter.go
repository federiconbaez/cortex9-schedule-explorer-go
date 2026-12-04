//go:build bugs

// Package lostupdate: lectura y escritura del saldo en secciones críticas separadas.
package lostupdate

import "sync"

// Wallet guarda un saldo protegido por un mutex.
type Wallet struct {
	mu      sync.Mutex
	balance int
}

func (w *Wallet) read() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.balance
}

func (w *Wallet) write(v int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.balance = v
}

// Deposit suma amount. Bug: no hay data race (todo acceso está bajo lock), pero dos depósitos
// concurrentes pueden leer el mismo saldo y uno se pierde.
func (w *Wallet) Deposit(amount int) { w.write(w.read() + amount) }
