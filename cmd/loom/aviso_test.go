package main

import (
	"testing"

	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

func TestMarcarAviso(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"T-001", "T-002"} {
		if err := state.Save(root, state.State{ID: id, Estado: state.Lista}); err != nil {
			t.Fatal(err)
		}
	}
	aprobadas := []task.Task{{ID: "T-001"}, {ID: "T-002"}}
	marcarAviso(root, aprobadas, []string{"T-001"}, "TestX")
	if a, _ := state.Get(root, "T-001"); a.Aviso == "" {
		t.Fatal("T-001 debería quedar en ámbar")
	}
	if b, _ := state.Get(root, "T-002"); b.Aviso != "" {
		t.Fatalf("T-002 sin aviso, tiene %q", b.Aviso)
	}
	marcarAviso(root, aprobadas, nil, "")
	if a, _ := state.Get(root, "T-001"); a.Aviso != "" {
		t.Fatalf("la suite verde limpia el aviso, quedó %q", a.Aviso)
	}
}
