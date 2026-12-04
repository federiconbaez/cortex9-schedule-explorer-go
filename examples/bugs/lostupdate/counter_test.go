//go:build bugs

package lostupdate

import (
	"sync"
	"testing"
)

func TestConcurrentDeposits(t *testing.T) {
	w := &Wallet{}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); w.Deposit(10) }()
	}
	wg.Wait()
	if got := w.read(); got != 20 {
		t.Errorf("saldo %d, esperaba 20", got)
	}
}
