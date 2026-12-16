package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSinPluginsApagaLosDelUsuario(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(f, []byte(`{"enabledPlugins":{"caveman@caveman":true,"ponytail@ponytail":true,"viejo@x":false}}`), 0o644)
	got := sinPlugins(f)
	if !strings.Contains(got, `"ponytail@ponytail":false`) || !strings.Contains(got, `"caveman@caveman":false`) || strings.Contains(got, "viejo@") {
		t.Fatalf("sinPlugins = %q", got)
	}
	if !strings.Contains(got, `"disableClaudeAiConnectors":true`) {
		t.Fatalf("los conectores de claude.ai siguen encendidos: %q", got)
	}
	// sin plugins que apagar, los conectores se apagan igual
	if got := sinPlugins(filepath.Join(t.TempDir(), "no-existe.json")); !strings.Contains(got, `"disableClaudeAiConnectors":true`) || strings.Contains(got, "enabledPlugins") {
		t.Fatalf("sin settings = %q", got)
	}
}

func TestChatTechLeadPorCLI(t *testing.T) {
	root := t.TempDir()
	for cli, quiere := range map[string][]string{
		"claude":   {"claude --model", "mcp__loom__loom_map", "--append-system-prompt"},
		"opencode": {"OPENCODE_CONFIG_CONTENT=", `"loom_map":"allow"`, `"loom_*":"ask"`, "--agent loom-techlead"},
		"codex":    {"codex -c", `mcp_servers.loom.args=["mcp"]`, "developer_instructions="},
	} {
		got := chatTechLead(cli, root, "/bin/loom", "")
		for _, q := range quiere {
			if !strings.Contains(got, q) {
				t.Errorf("%s: falta %q en %s", cli, q, got)
			}
		}
	}
}
