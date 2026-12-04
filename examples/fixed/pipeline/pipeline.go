// Package pipeline es un pipeline correcto con canales, select, range y cancelación por canal.
package pipeline

import (
	"sync"
	"time"
)

// Squares eleva al cuadrado los valores de in con workers goroutines y cierra la salida al terminar.
// Si stop se cierra, los workers abandonan sin bloquearse.
func Squares(in <-chan int, workers int, stop <-chan struct{}) <-chan int {
	out := make(chan int, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for v := range in {
				select {
				case out <- v * v:
				case <-stop:
					return
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

// Feed envía los valores a un canal nuevo y lo cierra; espera un poco entre envíos.
func Feed(vals ...int) <-chan int {
	ch := make(chan int)
	go func() {
		defer close(ch)
		for _, v := range vals {
			ch <- v
			time.Sleep(time.Millisecond)
		}
	}()
	return ch
}
