//go:build bugs

// Package leak: consulta réplicas y se queda con la primera respuesta.
package leak

// First devuelve la primera respuesta. Bug: el canal no tiene buffer y las réplicas más lentas quedan
// bloqueadas para siempre en el envío.
func First(replicas []func() string) string {
	ch := make(chan string)
	for _, r := range replicas {
		go func() { ch <- r() }()
	}
	return <-ch
}
