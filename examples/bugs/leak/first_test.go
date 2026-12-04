//go:build bugs

package leak

import "testing"

func TestFirstAnswer(t *testing.T) {
	got := First([]func() string{func() string { return "a" }, func() string { return "a" }})
	if got != "a" {
		t.Fatalf("respuesta %q", got)
	}
}
