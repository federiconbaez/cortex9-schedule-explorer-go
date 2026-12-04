//go:build bugs

package initorder

import "testing"

func TestEarlyRequest(t *testing.T) {
	s := New()
	s.queue <- "hola"
	s.Start(func(r string) string { return r + "!" })
	close(s.queue)
	for rep := range s.replies {
		if rep != "hola!" {
			t.Errorf("respuesta %q", rep)
		}
	}
}
