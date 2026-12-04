package pipeline

import "testing"

func TestSumOfSquares(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	sum := 0
	for v := range Squares(Feed(1, 2, 3, 4), 2, stop) {
		sum += v
	}
	if sum != 30 {
		t.Fatalf("suma %d", sum)
	}
}

func TestEarlyStopDoesNotLeak(t *testing.T) {
	stop := make(chan struct{})
	in := make(chan int, 3)
	in <- 1
	in <- 2
	in <- 3
	close(in)
	out := Squares(in, 2, stop)
	first, ok := <-out
	if !ok || first == 0 {
		t.Fatalf("primer valor %d %v", first, ok)
	}
	close(stop)
	for v := range out {
		_ = v
	}
}
