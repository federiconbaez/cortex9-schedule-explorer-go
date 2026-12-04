package rt

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/federiconbaez/cortex9-schedule-explorer-go/internal/domain/pct"
)

// Config controla una exploración; Explore la lee del entorno que arma schedx.
type Config struct {
	Runs     int
	Seed     uint64
	Depth    int
	MaxSteps int
	Replay   string // comando para reproducir, sin la semilla
}

func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

// ConfigFromEnv lee SCHEDX_RUNS, SCHEDX_SEED, SCHEDX_DEPTH, SCHEDX_MAXSTEPS y SCHEDX_REPLAY.
func ConfigFromEnv() Config {
	seed, _ := strconv.ParseUint(os.Getenv("SCHEDX_SEED"), 10, 64)
	return Config{
		Runs:     envInt("SCHEDX_RUNS", 1000),
		Seed:     seed,
		Depth:    envInt("SCHEDX_DEPTH", 3),
		MaxSteps: envInt("SCHEDX_MAXSTEPS", 20000),
		Replay:   os.Getenv("SCHEDX_REPLAY"),
	}
}

// Explore corre body bajo Config.Runs planificaciones PCT distintas y reporta la primera falla con su semilla.
func Explore(t *testing.T, body func()) { ExploreWith(t, ConfigFromEnv(), body) }

// Result resume una corrida.
type Result struct {
	Seed    uint64
	Steps   int
	Hash    uint64
	Failure *pct.Failure
}

// RunOnce ejecuta body bajo la planificación de seed. t puede fallar adentro (Errorf o FailNow).
func RunOnce(t *testing.T, seed uint64, depth, k, maxSteps int, body func()) (res Result) {
	s := &sched{pol: pct.New(seed, depth, k), maxSteps: maxSteps}
	s.main = s.spawn()
	s.cur = s.main
	current = s
	res.Seed = seed
	defer func() {
		r := recover()
		current = nil
		res.Steps, res.Hash = s.pol.Steps(), s.pol.Hash()
		if r != nil && r != (abortSignal{}) {
			s.failWith(pct.Failure{Kind: pct.Panic, Detail: fmt.Sprintf("  en g0:\n%s", panicText(r))})
		}
		if s.fail == nil && t.Failed() {
			s.fail = &pct.Failure{Kind: pct.TestFail}
		}
		res.Failure = s.fail
	}()
	body()
	s.yield(op{kind: opJoin, pos: "fin del test"})
	return res
}

// ExploreWith es Explore con configuración explícita.
func ExploreWith(t *testing.T, cfg Config, body func()) {
	t.Helper()
	k := 64
	var last Result
	finished := false
	defer func() {
		if !finished && t.Failed() {
			// t.FailNow dentro del cuerpo: la corrida se cortó con Goexit.
			current = nil
			report(t, cfg, last.Seed, &pct.Failure{Kind: pct.TestFail}, 0)
		}
	}()
	for i := 0; i < cfg.Runs; i++ {
		last = Result{Seed: cfg.Seed + uint64(i)}
		last = RunOnce(t, last.Seed, cfg.Depth, k, cfg.MaxSteps, body)
		if last.Steps > k {
			k = last.Steps
		}
		if last.Failure != nil {
			finished = true
			report(t, cfg, last.Seed, last.Failure, last.Hash)
			return
		}
	}
	finished = true
	t.Logf("SCHEDX OK: %d planificaciones (profundidad %d, semillas %d..%d) sin fallas", cfg.Runs, cfg.Depth, cfg.Seed, cfg.Seed+uint64(cfg.Runs)-1)
}

func report(t *testing.T, cfg Config, seed uint64, f *pct.Failure, hash uint64) {
	t.Helper()
	msg := fmt.Sprintf("SCHEDX FALLA: %s (semilla %d, profundidad %d, traza %016x)\n%s", f.Kind, seed, cfg.Depth, hash, f.Detail)
	if cfg.Replay != "" {
		msg += fmt.Sprintf("\nreproducir: %s -seed %d -runs 1 -depth %d", cfg.Replay, seed, cfg.Depth)
	}
	t.Error(msg)
}
