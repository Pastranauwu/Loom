package topo

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/graph"
)

func grafoAcoplado() *graph.Graph {
	return &graph.Graph{Files: map[string]graph.Node{
		"modules/pagos/app.go":   {Imports: []string{"modules/pedidos"}},
		"modules/envios/app.go":  {Imports: []string{"modules/pedidos"}},
		"modules/pedidos/app.go": {},
	}}
}

func TestAcoplamientoEnArbolYJSON(t *testing.T) {
	m := Construir(Entrada{Grafo: grafoAcoplado(), RaizModulos: "modules"})

	var pedidos *Modulo
	for i := range m.Modulos {
		if m.Modulos[i].Ruta == "modules/pedidos" {
			pedidos = &m.Modulos[i]
		}
	}
	if pedidos == nil || pedidos.Acoplamiento == nil || *pedidos.Acoplamiento != 2 {
		t.Fatalf("acoplamiento de pedidos = %+v", pedidos)
	}
	if txt := Texto(m, Estilo{}); !strings.Contains(txt, "acoplamiento 2") {
		t.Fatalf("el árbol no muestra el acoplamiento:\n%s", txt)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"acoplamiento":2`) {
		t.Fatalf("el json no trae el acoplamiento: %s", data)
	}
}

func TestSinRaizModulosNoHayAcoplamiento(t *testing.T) {
	m := Construir(Entrada{Grafo: grafoAcoplado()})
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "acoplamiento") {
		t.Fatalf("sin RaizModulos no debe aparecer acoplamiento: %s", data)
	}
}
