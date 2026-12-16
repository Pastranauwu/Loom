package task

import "testing"

func TestRedoIdaYVuelta(t *testing.T) {
	x, err := Parse(Task{ID: "T-001", Titulo: "x", ListoCuando: "true", Rehacer: true}.Marshal())
	if err != nil || !x.Rehacer {
		t.Fatalf("redo no sobrevivió: %v %+v", err, x)
	}
}
