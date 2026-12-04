//go:build bugs

package lockorder

import (
	"sync"
	"testing"
)

func TestOpposingTransfers(t *testing.T) {
	a, b := &Account{balance: 100}, &Account{balance: 100}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); Transfer(a, b, 10) }()
	go func() { defer wg.Done(); Transfer(b, a, 20) }()
	wg.Wait()
	if a.balance+b.balance != 200 {
		t.Fatalf("se perdió plata: %d", a.balance+b.balance)
	}
}
