// Package ports define lo que la aplicación necesita del mundo: reescribir un paquete y correr sus tests.
package ports

// Overlay es el resultado de reescribir: archivos (ruta absoluta → contenido) que reemplazan o agregan
// archivos en la compilación de go test, sin tocar el disco del usuario.
type Overlay struct {
	ModuleDir string
	Package   string // ruta de importación del paquete bajo prueba
	Files     map[string][]byte
}

// Rewriter reescribe el paquete pattern (con los build tags dados) para el runtime controlado.
type Rewriter interface {
	Rewrite(dir, pattern, tags string) (Overlay, error)
}

// RunOptions configura una exploración; con Runs = 1 y una semilla es un replay.
type RunOptions struct {
	Runs     int
	Depth    int
	Seed     uint64
	MaxSteps int
	Run      string // regex de -run
	Tags     string
	Replay   string // comando que se imprime para reproducir
	Verbose  bool   // reenviar la salida de go test
}

// Finding es una falla que encontró la exploración.
type Finding struct {
	Test   string `json:"test"`
	Kind   string `json:"kind"`
	Seed   uint64 `json:"seed"`
	Trace  string `json:"trace"`
	Detail string `json:"detail"`
}

// RunResult es lo que devolvió go test sobre el overlay.
type RunResult struct {
	Passed   bool
	Findings []Finding
	Output   string
}

// Runner corre go test sobre un overlay.
type Runner interface {
	Run(ov Overlay, o RunOptions) (RunResult, error)
}
