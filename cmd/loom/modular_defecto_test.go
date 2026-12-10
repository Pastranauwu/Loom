package main

import (
	"slices"
	"testing"

	"github.com/Pastranauwu/loom/internal/dna"
	"github.com/Pastranauwu/loom/internal/spec"
)

func TestModularPorDefectoActiva(t *testing.T) {
	lista, cambio := activarModular(nil, true, &spec.Spec{Feature: "tienda en línea con pedidos y pagos"})
	if !cambio || !slices.Contains(lista, dna.ModularMonolith) {
		t.Errorf("repo vacío y spec de tienda: lista = %v, cambio = %v", lista, cambio)
	}
}

func TestModularPorDefectoNoActivaCli(t *testing.T) {
	lista, cambio := activarModular(nil, true, &spec.Spec{Feature: "una CLI para convertir archivos"})
	if cambio || len(lista) != 0 {
		t.Errorf("un CLI no se vuelve modular: lista = %v, cambio = %v", lista, cambio)
	}
}

func TestModularPorDefectoNoActivaRepoExistente(t *testing.T) {
	lista, cambio := activarModular(nil, false, &spec.Spec{Feature: "tienda en línea con pedidos y pagos"})
	if cambio || len(lista) != 0 {
		t.Errorf("un repo con código no se vuelve modular solo: lista = %v, cambio = %v", lista, cambio)
	}
}

func TestModularPorDefectoNoDuplica(t *testing.T) {
	lista, cambio := activarModular([]string{"crash-early", dna.ModularMonolith}, true, &spec.Spec{Feature: "tienda en línea"})
	if cambio {
		t.Errorf("ya presente: no debe cambiar, lista = %v", lista)
	}
	c := 0
	for _, n := range lista {
		if n == dna.ModularMonolith {
			c++
		}
	}
	if c != 1 {
		t.Errorf("modular-monolith aparece %d veces: %v", c, lista)
	}
}

func TestModularPorDefectoNoActivaPorRequirement(t *testing.T) {
	lista, cambio := activarModular(nil, true, &spec.Spec{
		Feature:      "app web",
		Requirements: []string{"expone un package de utilidades"},
	})
	if cambio || len(lista) != 0 {
		t.Errorf("un requirement de package no se vuelve modular: lista = %v, cambio = %v", lista, cambio)
	}
}
