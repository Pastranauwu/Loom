package dna

import (
	"strings"
	"testing"
)

func TestMonolitoPorDefecto(t *testing.T) {
	casos := []struct {
		nombre  string
		esVacio bool
		textos  []string
		quiere  bool
	}{
		{"repo con código", false, []string{"tienda en línea"}, false},
		{"tienda", true, []string{"tienda en línea con pedidos y pagos"}, true},
		{"cli mayúsculas", true, []string{"una CLI para convertir archivos"}, false},
		{"command-line", true, []string{"a command-line tool"}, false},
		{"sdk", true, []string{"un SDK de pagos"}, false},
		{"librería", true, []string{"librería de fechas"}, false},
		{"cli dentro de una palabra", true, []string{"portal de clientes"}, true},
		{"package plural", true, []string{"gestor de packages internos"}, true},
		{"sin textos", true, nil, true},
		{"cualquier texto cuenta", true, []string{"app web", "expone un package de utilidades"}, false},
	}
	for _, c := range casos {
		if got := MonolitoPorDefecto(c.esVacio, c.textos...); got != c.quiere {
			t.Errorf("%s: MonolitoPorDefecto(%v, %q) = %v, quiero %v", c.nombre, c.esVacio, c.textos, got, c.quiere)
		}
	}
}

func TestModularMonolithEnListaYBloque(t *testing.T) {
	dir := t.TempDir()
	var tiene bool
	for _, a := range Lista(dir) {
		if a.Nombre == ModularMonolith {
			tiene = true
		}
	}
	if !tiene {
		t.Fatalf("Lista(dir vacío) no contiene %s", ModularMonolith)
	}
	b, desc := Bloque(dir, []string{ModularMonolith})
	if len(desc) != 0 || !strings.Contains(b, ModularMonolith) {
		t.Errorf("Bloque = %q, desconocidos = %v", b, desc)
	}
}
