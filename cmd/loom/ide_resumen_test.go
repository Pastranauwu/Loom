package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLeerChat(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "s.jsonl")
	lineas := []string{
		`{"type":"user","message":{"content":"arregla el login"}}`,
		`{"type":"assistant","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":90000,"cache_creation_input_tokens":15000}}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`,
		`{"type":"user","isMeta":true,"message":{"content":"meta"}}`,
		`{"type":"user","message":{"content":"<command-name>/clear</command-name>"}}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"y luego el registro"}]}}`,
	}
	if err := os.WriteFile(ruta, []byte(strings.Join(lineas, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	n, humano := leerChat(ruta, 3)
	if n != 105010 {
		t.Errorf("contexto = %d", n)
	}
	if strings.Join(humano, "|") != "arregla el login|y luego el registro" {
		t.Errorf("humano = %q", humano)
	}
}

func TestChatNuevoLlevaResumen(t *testing.T) {
	root := t.TempDir()
	for cli, quiere := range map[string]string{
		"claude":   "claude 'hola' --model",
		"opencode": "--prompt 'hola'",
		"codex":    "developer_instructions=",
	} {
		got := chatTechLead(cli, root, "/bin/loom", "hola")
		if !strings.Contains(got, quiere) || !strings.HasSuffix(got, "'hola'") && cli == "codex" {
			t.Errorf("%s: %s", cli, got)
		}
	}
	if r := resumenSesion(root, "codex"); !strings.Contains(r, "New loom ide chat") {
		t.Errorf("resumen = %q", r)
	}
}
