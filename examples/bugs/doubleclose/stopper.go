//go:build bugs

// Package doubleclose: Stop verifica y cierra en pasos separados.
package doubleclose

import "sync"

// Service se detiene cerrando done.
type Service struct {
	mu      sync.Mutex
	stopped bool
	done    chan struct{}
}

// New crea el servicio.
func New() *Service { return &Service{done: make(chan struct{})} }

func (s *Service) isStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

// Stop detiene el servicio. Bug: dos Stop concurrentes pueden pasar el chequeo y cerrar dos veces.
func (s *Service) Stop() {
	if s.isStopped() {
		return
	}
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	close(s.done)
}
