package mcp

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

func TestServeListaYLlama(t *testing.T) {
	tools := []Tool{{Name: "eco", Schema: map[string]any{"type": "object"},
		Call: func(a map[string]any) (string, error) { return "hola " + a["x"].(string), nil }}}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"eco","arguments":{"x":"a"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"nope"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := Serve(strings.NewReader(in), &out, "loom", "t", tools); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`"serverInfo"`, `"name":"eco"`, `hola a`, `-32601`} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %s en %s", want, got)
		}
	}
	if n := strings.Count(got, "\n"); n != 4 {
		t.Errorf("respuestas = %d, quiero 4 (la notificación no responde)", n)
	}
}

func TestRecursosListaLeeYAvisaCambio(t *testing.T) {
	docs := []Resource{{URI: "loom://task/T-001", Name: "T-001", MimeType: "text/markdown",
		Read: func() (string, error) { return "contrato uno", nil }}}
	var mu sync.Mutex
	Recursos = func() []Resource { mu.Lock(); defer mu.Unlock(); return append([]Resource{}, docs...) }
	defer func() { Recursos = nil }()
	tools := []Tool{{Name: "nueva", Schema: map[string]any{"type": "object"}, Call: func(map[string]any) (string, error) {
		mu.Lock()
		docs = append(docs, Resource{URI: "loom://task/T-002"})
		mu.Unlock()
		return "ok", nil
	}}}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"loom://task/T-001"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"loom://task/T-009"}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := Serve(strings.NewReader(in), &out, "loom", "t", tools); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"resources":{"listChanged":true}`, `contrato uno`, `-32002`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("falta %s en %s", want, out.String())
		}
	}
	out.Reset()
	in = `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nueva"}}` + "\n" +
		`{"jsonrpc":"2.0","id":5,"method":"resources/list"}` + "\n"
	if err := Serve(strings.NewReader(in), &out, "loom", "t", tools); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "notifications/resources/list_changed") || !strings.Contains(out.String(), "loom://task/T-00") {
		t.Errorf("sin aviso de cambio o sin lista: %s", out.String())
	}
}
