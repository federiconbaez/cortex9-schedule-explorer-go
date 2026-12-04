// Package unsupported usa primitivas que schedx no puede controlar.
package unsupported

import (
	"sync"
	"time"
)

// Waiter usa sync.Cond.
type Waiter struct {
	mu   sync.Mutex
	cond *sync.Cond
}

// Timeout espera en un canal del paquete time.
func Timeout(ch chan int) int {
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		return -1
	}
}
