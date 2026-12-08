package executor

import "testing"

// Un CLI de Todos sin fila en capacidades quedaría sin sesión ni consulta
// sin que nadie lo note.
func TestTodoEjecutorDeclaraCapacidades(t *testing.T) {
	for _, e := range Todos {
		if _, ok := capacidades[e.Name()]; !ok {
			t.Errorf("%s no tiene fila en capacidades", e.Name())
		}
	}
	if c := Caps("claude"); !c.Consulta || !c.Sesion {
		t.Errorf("claude perdió consulta o sesión: %+v", c)
	}
	if c := Caps("codex"); c.Sesion {
		t.Errorf("codex corre --ephemeral, no puede continuar sesión")
	}
}
