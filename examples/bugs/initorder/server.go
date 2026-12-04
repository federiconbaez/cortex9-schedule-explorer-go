//go:build bugs

// Package initorder: el loop arranca antes de que el handler esté configurado.
package initorder

import (
	"errors"
	"sync"
)

// Server atiende pedidos encolados con un handler.
type Server struct {
	mu      sync.Mutex
	handler func(string) string
	queue   chan string
	replies chan string
}

// New crea el servidor con pedidos que pueden llegar antes de Start.
func New() *Server { return &Server{queue: make(chan string, 4), replies: make(chan string, 4)} }

// ErrNoHandler indica que se atendió un pedido sin handler.
var ErrNoHandler = errors.New("pedido atendido sin handler")

// Start lanza el loop y configura el handler. Bug: el loop puede atender antes de la configuración.
func (s *Server) Start(h func(string) string) {
	go s.loop()
	s.mu.Lock()
	s.handler = h
	s.mu.Unlock()
}

func (s *Server) loop() {
	for req := range s.queue {
		s.mu.Lock()
		h := s.handler
		s.mu.Unlock()
		if h == nil {
			s.replies <- ErrNoHandler.Error()
			continue
		}
		s.replies <- h(req)
	}
	close(s.replies)
}
