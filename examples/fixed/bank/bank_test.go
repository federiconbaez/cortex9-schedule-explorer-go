package bank

import (
	"sync"
	"testing"
)

func TestOpposingTransfers(t *testing.T) {
	a, b := &Account{ID: 1, balance: 100}, &Account{ID: 2, balance: 100}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); Transfer(a, b, 10) }()
	go func() { defer wg.Done(); Transfer(b, a, 20) }()
	wg.Wait()
	if a.balance != 110 || b.balance != 90 {
		t.Fatalf("saldos %d y %d", a.balance, b.balance)
	}
}
