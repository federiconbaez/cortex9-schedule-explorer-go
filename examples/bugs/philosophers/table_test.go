//go:build bugs

package philosophers

import "testing"

func TestEveryoneEats(t *testing.T) {
	if got := Dine(3); got != 3 {
		t.Fatalf("comieron %d de 3", got)
	}
}
