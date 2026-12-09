package main

import (
	"errors"
	"testing"
)

func TestRechazoProveedorNoEsSesionMuerta(t *testing.T) {
	if !rechazoProveedor(errors.New("opencode: 429 Your project has exceeded its monthly spending cap")) {
		t.Error("un 429 se leyó como sesión muerta y relanzaría el prompt entero")
	}
	if rechazoProveedor(errors.New("exit status 1")) || rechazoProveedor(nil) {
		t.Error("un fallo sin rastro del proveedor debe seguir siendo sesión muerta")
	}
}
