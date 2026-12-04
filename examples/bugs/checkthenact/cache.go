//go:build bugs

// Package checkthenact: un cache que verifica bajo RLock y escribe bajo Lock sin volver a verificar.
package checkthenact

import "sync"

// Cache memoiza load por clave.
type Cache struct {
	mu    sync.RWMutex
	data  map[string]int
	load  func(string) int
	loads int
}

// New crea el cache.
func New(load func(string) int) *Cache { return &Cache{data: map[string]int{}, load: load} }

// Get devuelve el valor de key. Bug: entre el RUnlock y el Lock otra goroutine puede cargar la misma clave.
func (c *Cache) Get(key string) int {
	c.mu.RLock()
	v, ok := c.data[key]
	c.mu.RUnlock()
	if ok {
		return v
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loads++
	v = c.load(key)
	c.data[key] = v
	return v
}

// Loads cuenta cuántas veces se llamó a load.
func (c *Cache) Loads() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.loads
}
