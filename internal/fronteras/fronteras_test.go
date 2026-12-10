package fronteras

import (
	"reflect"
	"testing"

	"github.com/Pastranauwu/loom/internal/graph"
	"github.com/Pastranauwu/loom/internal/idioma"
)

func TestActivo(t *testing.T) {
	if !Activo([]string{"crash-early", "modular-monolith"}) {
		t.Fatal("expected true when modular-monolith is present")
	}
	if Activo([]string{"crash-early"}) {
		t.Fatal("expected false when modular-monolith is absent")
	}
	if Activo(nil) {
		t.Fatal("expected false for nil")
	}
}

func TestViolaciones(t *testing.T) {
	t.Run("nil graph", func(t *testing.T) {
		if got := Violaciones(nil, ""); got != nil {
			t.Fatalf("got %v, want nil", got)
		}
	})

	t.Run("default root cases", func(t *testing.T) {
		g := &graph.Graph{
			Files: map[string]graph.Node{
				"modules/pagos/app/x.go": {
					Imports: []string{
						"modules/pedidos/internal/repo",
						"modules/pedidos",
						"modules/pagos/internal/repo",
						"modules/shared/dinero",
					},
				},
				"modules/pagos/app/x.ts": {
					Imports: []string{"modules/pedidos/index"},
				},
				"modules/pagos/app/x.py": {
					Imports: []string{"modules/pedidos/domain/orden"},
				},
				"modules/shared/x.go": {
					Imports: []string{"modules/pedidos"},
				},
				"cmd/app/main.go": {
					Imports: []string{
						"modules/pedidos/internal/repo",
						"modules/shared/dinero",
						"internal/util",
					},
				},
			},
		}

		want := []Violacion{
			{Archivo: "cmd/app/main.go", Import: "modules/pedidos/internal/repo", Puerta: "modules/pedidos"},
			{Archivo: "cmd/app/main.go", Import: "modules/shared/dinero", Puerta: "modules/shared"},
			{Archivo: "modules/pagos/app/x.go", Import: "modules/pedidos/internal/repo", Puerta: "modules/pedidos"},
			{Archivo: "modules/pagos/app/x.py", Import: "modules/pedidos/domain/orden", Puerta: "modules/pedidos"},
			{Archivo: "modules/shared/x.go", Import: "modules/pedidos", Puerta: ""},
		}

		got := Violaciones(g, "")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}

		gotSlash := Violaciones(g, "modules/")
		if !reflect.DeepEqual(gotSlash, want) {
			t.Fatalf("with trailing slash: got %+v, want %+v", gotSlash, want)
		}
	})

	t.Run("custom root", func(t *testing.T) {
		g := &graph.Graph{
			Files: map[string]graph.Node{
				"src/mods/a/x.go": {Imports: []string{"src/mods/b/internal/y"}},
			},
		}
		want := []Violacion{
			{Archivo: "src/mods/a/x.go", Import: "src/mods/b/internal/y", Puerta: "src/mods/b"},
		}
		if got := Violaciones(g, "src/mods"); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestIntroducidas(t *testing.T) {
	vs := []Violacion{
		{Archivo: "a.go", Import: "modules/x/int", Puerta: "modules/x"},
		{Archivo: "b.go", Import: "modules/y/int", Puerta: "modules/y"},
	}
	got := Introducidas(vs, []string{"b.go"})
	want := []Violacion{vs[1]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := Introducidas(vs, nil); got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

func TestNoCubiertos(t *testing.T) {
	if got := NoCubiertos([]string{"src/lib.rs", "a.go"}); !reflect.DeepEqual(got, []string{".rs"}) {
		t.Fatalf("got %v, want [.rs]", got)
	}
	if got := NoCubiertos([]string{"a.go", "b.ts", "c.py", "README.md", "x.yml"}); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
	if got := NoCubiertos([]string{"x.rs", "y.rs", "z.java"}); !reflect.DeepEqual(got, []string{".java", ".rs"}) {
		t.Fatalf("got %v, want [.java .rs]", got)
	}
}

func TestMensajes(t *testing.T) {
	t.Setenv("LOOM_LANGUAGE", "es")

	v1 := Violacion{
		Archivo: "modules/pagos/app/x.go",
		Import:  "modules/pedidos/internal/repo",
		Puerta:  "modules/pedidos",
	}
	want1 := "frontera rota · modules/pagos/app importa modules/pedidos/internal/repo · usa modules/pedidos"
	if got := Mensaje(v1); got != want1 {
		t.Fatalf("got %q, want %q", got, want1)
	}

	v2 := Violacion{
		Archivo: "modules/shared/x.go",
		Import:  "modules/pedidos",
		Puerta:  "",
	}
	want2 := "frontera rota · modules/shared importa modules/pedidos · el núcleo compartido no importa otros módulos"
	if got := Mensaje(v2); got != want2 {
		t.Fatalf("got %q, want %q", got, want2)
	}

	wantAviso := "fronteras sin verificar en .rs · revisa a mano que no crucen módulos"
	if got := AvisoNoCubiertos([]string{".rs"}); got != wantAviso {
		t.Fatalf("got %q, want %q", got, wantAviso)
	}
	if got := AvisoNoCubiertos(nil); got != "" {
		t.Fatalf("got %q, want empty", got)
	}

	wantDatosEs := "dueño de los datos sin verificar · ningún chequeo impide que un módulo lea o escriba tablas de otro"
	if got := AvisoDatos(); got != wantDatosEs {
		t.Fatalf("got %q, want %q", got, wantDatosEs)
	}

	t.Setenv("LOOM_LANGUAGE", "en")
	if got := AvisoDatos(); got == "" || got == wantDatosEs {
		t.Fatalf("expected non-empty English translation, got %q", got)
	}
	if got := idioma.T("%d fronteras rotas"); got == "%d fronteras rotas" {
		t.Fatalf("expected English translation for ship summary, got %q", got)
	}
}

func TestAcoplamiento(t *testing.T) {
	if got := Acoplamiento(nil, ""); len(got) != 0 {
		t.Fatalf("got %v, want empty map", got)
	}

	g := &graph.Graph{
		Files: map[string]graph.Node{
			"modules/pagos/a.go":   {Imports: []string{"modules/pedidos", "modules/pedidos/internal/repo"}},
			"modules/pagos/b.go":   {Imports: []string{"modules/pedidos"}},
			"modules/envios/a.go":  {Imports: []string{"modules/pedidos"}},
			"modules/pedidos/a.go": {},
			"cmd/main.go":          {Imports: []string{"modules/pagos"}},
		},
	}
	want := map[string]int{
		"modules/pedidos": 2,
		"modules/pagos":   0,
		"modules/envios":  0,
	}
	if got := Acoplamiento(g, ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	gInternal := &graph.Graph{
		Files: map[string]graph.Node{
			"modules/pagos/a.go":   {Imports: []string{"modules/pedidos/internal/repo"}},
			"modules/pedidos/a.go": {},
		},
	}
	wantInternal := map[string]int{
		"modules/pagos":   0,
		"modules/pedidos": 0,
	}
	if got := Acoplamiento(gInternal, "modules/"); !reflect.DeepEqual(got, wantInternal) {
		t.Fatalf("got %v, want %v", got, wantInternal)
	}
}
