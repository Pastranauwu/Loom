package main

import "testing"

func TestExigeDocker(t *testing.T) {
	casos := map[string]bool{
		"api de tareas":             false,
		"api de tareas, sin docker": false,
		"clasificador, con docker":  true,
		"task API, with Docker":     true,
		"task API without docker":   false,
	}
	for pedido, quiere := range casos {
		if got := exigeDocker(pedido); got != quiere {
			t.Errorf("exigeDocker(%q) = %v", pedido, got)
		}
	}
}
