package loop

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestFronterasReintentaUnaVezYLasGuarda(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	var prompts []string
	ag.hacer = func(veces int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		escribir(t, req.RoomPath, "src/done.txt", strings.Repeat("x\n", veces))
		return "", 0, nil
	}
	violacion := "modules/b/app imports modules/a/internal/repo"
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	opts.Fronteras = func(string, string) []string { return []string{violacion} }

	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 2 {
		t.Fatalf("outcome = %+v, quiero verde en el intento 2", outcome)
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], violacion) {
		t.Fatalf("prompts = %q, quiero la violación en el segundo", prompts)
	}
	if !reflect.DeepEqual(outcome.Fronteras, []string{violacion}) {
		t.Fatalf("Fronteras = %q, quiero %q", outcome.Fronteras, violacion)
	}
}

func TestFronterasSeArreglanEnElReintento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", strings.Repeat("x\n", veces))
		return "", 0, nil
	}
	llamadas := 0
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	opts.Fronteras = func(string, string) []string {
		llamadas++
		if llamadas == 1 {
			return []string{"modules/b/app imports modules/a/internal/repo"}
		}
		return nil
	}

	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 2 || len(outcome.Fronteras) != 0 {
		t.Fatalf("outcome = %+v, quiero verde en el intento 2 sin fronteras", outcome)
	}
}

func TestFronterasNilNoChequea(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(_ int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}

	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 1 || len(outcome.Fronteras) != 0 {
		t.Fatalf("outcome = %+v, quiero verde en el intento 1 como hoy", outcome)
	}
}

func TestFronterasSinViolacionesEsVerdeAlPrimero(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(_ int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}
	llamadas := 0
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	opts.Fronteras = func(string, string) []string {
		llamadas++
		return nil
	}

	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 1 || llamadas != 1 {
		t.Fatalf("outcome = %+v, llamadas = %d, quiero verde en el intento 1", outcome, llamadas)
	}
}
