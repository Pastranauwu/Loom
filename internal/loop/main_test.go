package loop

import (
	"os"
	"testing"
	"time"
)

// Los cuartos viven fuera del repo (room.Dir): en pruebas van a una
// carpeta temporal, no al ~/.loom/rooms de quien las corre.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "loom-rooms-")
	if err != nil {
		panic(err)
	}
	os.Setenv("LOOM_ROOMS", dir)
	os.Setenv("LOOM_LANGUAGE", "es") // los tests fijan el texto en español
	esperasInfra = []time.Duration{0, 0}
	esperasCuota = []time.Duration{0, 0, 0}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
