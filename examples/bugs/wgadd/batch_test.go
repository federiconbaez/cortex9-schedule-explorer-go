//go:build bugs

package wgadd

import "testing"

func TestProcessesAll(t *testing.T) {
	if n, _ := Process([]int{1, 2, 3}); n != 3 {
		t.Errorf("procesó %d de 3", n)
	}
}
