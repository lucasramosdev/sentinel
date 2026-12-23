package sentinel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePluginScript(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, "plugin.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPluginsFindingsAndFiltering(t *testing.T) {
	root := t.TempDir()
	rulesDir := filepath.Join(root, ".rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Script captura o request e devolve um finding warning com linha.
	capture := filepath.Join(root, "request.json")
	script := writePluginScript(t, root, `cat > "`+capture+`"
printf '%s' '{"findings":[{"path":"src/a.ts","rule":"ts/regra","severity":"warning","message":"achado do plugin","line":12}]}'
`)
	pluginsYAML := `
plugins:
  - name: fake
    command: ["` + script + `"]
    extensions: [".ts"]
    options:
      answer: 42
`
	if err := os.WriteFile(filepath.Join(rulesDir, "plugins.yaml"), []byte(pluginsYAML), 0644); err != nil {
		t.Fatal(err)
	}

	// Arquivos: .ts deve ir, .tsx não (extensão), ignored não.
	for _, rel := range []string{"src/a.ts", "src/b.tsx", "ignored/c.ts"} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "sentinel.ignore"), []byte("ignored\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Configuração de linguagem para testar ignore por linguagem também.
	configs := map[string]LanguageConfig{
		".ts": {},
	}

	violations, err := runPlugins(root, rulesDir, configs, []string{"ignored"})
	if err != nil {
		t.Fatalf("runPlugins: %v", err)
	}
	if len(violations) != 1 {
		t.Fatalf("esperava 1 violação, veio %+v", violations)
	}
	v := violations[0]
	if v.Path != "src/a.ts" || v.Rule != "ts/regra" || v.Severity != "warning" || v.Line != 12 || v.Message != "achado do plugin" {
		t.Fatalf("violação inesperada: %+v", v)
	}

	reqBytes, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	req := string(reqBytes)
	if !strings.Contains(req, "src/a.ts") {
		t.Errorf("request deveria conter src/a.ts: %s", req)
	}
	if strings.Contains(req, "b.tsx") {
		t.Errorf("request não deveria conter arquivo de extensão não configurada: %s", req)
	}
	if strings.Contains(req, "ignored/c.ts") {
		t.Errorf("request não deveria conter arquivo ignorado: %s", req)
	}
	if !strings.Contains(req, `"answer":42`) {
		t.Errorf("request deveria conter options: %s", req)
	}
}

func TestPluginsRespectLanguageIgnore(t *testing.T) {
	root := t.TempDir()
	rulesDir := filepath.Join(root, ".rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatal(err)
	}
	capture := filepath.Join(root, "request.json")
	script := writePluginScript(t, root, `cat > "`+capture+`"
printf '%s' '{"findings":[]}'
`)
	pluginsYAML := `
plugins:
  - name: fake
    command: ["` + script + `"]
    extensions: [".ts"]
`
	if err := os.WriteFile(filepath.Join(rulesDir, "plugins.yaml"), []byte(pluginsYAML), 0644); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "src", "a.ts")
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	configs := map[string]LanguageConfig{
		".ts": {Ignore: []string{"a.ts"}},
	}
	violations, err := runPlugins(root, rulesDir, configs, nil)
	if err != nil {
		t.Fatalf("runPlugins: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("não esperava violações: %+v", violations)
	}
	if _, err := os.Stat(capture); err == nil {
		t.Errorf("plugin não deveria ser executado quando não há arquivos elegíveis")
	}
}

func TestPluginsErrors(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"exit nonzero", "cat >/dev/null\necho 'boom' >&2\nexit 1\n", "falhou"},
		{"json inválido", "cat >/dev/null\necho 'not json'\n", "JSON inválida"},
		{"severity inválida", `cat >/dev/null
printf '%s' '{"findings":[{"path":"a.ts","severity":"info","message":"m"}]}'`, "severity inválida"},
		{"path fora", `cat >/dev/null
printf '%s' '{"findings":[{"path":"../escape.ts","severity":"error","message":"m"}]}'`, "fora da raiz"},
		{"sem message", `cat >/dev/null
printf '%s' '{"findings":[{"path":"a.ts","severity":"error"}]}'`, "sem message"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			rulesDir := filepath.Join(root, ".rules")
			if err := os.MkdirAll(rulesDir, 0755); err != nil {
				t.Fatal(err)
			}
			script := writePluginScript(t, root, tc.body)
			pluginsYAML := "plugins:\n  - name: fake\n    command: [\"" + script + "\"]\n    extensions: [\".ts\"]\n"
			if err := os.WriteFile(filepath.Join(rulesDir, "plugins.yaml"), []byte(pluginsYAML), 0644); err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(root, "a.ts")
			if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
				t.Fatal(err)
			}
			_, err := runPlugins(root, rulesDir, map[string]LanguageConfig{}, nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("esperava erro contendo %q, veio %v", tc.wantErr, err)
			}
		})
	}
}

func TestLoadPluginsValidation(t *testing.T) {
	write := func(yml string) ([]Plugin, error) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "plugins.yaml"), []byte(yml), 0644); err != nil {
			t.Fatal(err)
		}
		return loadPlugins(dir)
	}
	if _, err := write("plugins:\n  - name: a\n    extensions: ['.ts']\n"); err == nil {
		t.Error("esperava erro para plugin sem command")
	}
	if _, err := write("plugins:\n  - name: a\n    command: ['true']\n"); err == nil {
		t.Error("esperava erro para plugin sem extensions")
	}
	if _, err := write("plugins:\n  - name: a\n    command: ['true']\n    extensions: ['.ts']\n  - name: a\n    command: ['true']\n    extensions: ['.ts']\n"); err == nil {
		t.Error("esperava erro para plugin duplicado")
	}
	plugins, err := write("plugins:\n  - name: a\n    command: ['true']\n    extensions: ['ts']\n")
	if err != nil {
		t.Fatal(err)
	}
	if plugins[0].Extensions[0] != ".ts" || plugins[0].TimeoutSeconds != 60 {
		t.Errorf("normalização inesperada: %+v", plugins[0])
	}
}
