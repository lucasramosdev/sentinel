package sentinel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRules(t *testing.T, yml string) string {
	t.Helper()
	dir := t.TempDir()
	rulesDir := filepath.Join(dir, ".rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rulesDir, "go.yaml"), []byte(yml), 0644); err != nil {
		t.Fatal(err)
	}
	return rulesDir
}

func runValidation(t *testing.T, rulesYAML string, files map[string]string) ([]string, []Violation) {
	t.Helper()
	rulesDir := writeRules(t, rulesYAML)
	configs, err := loadConfigs(rulesDir)
	if err != nil {
		t.Fatalf("loadConfigs: %v", err)
	}
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return validateFiles(root, configs, nil)
}

func TestConfigCompileNewFields(t *testing.T) {
	yml := `
paths:
  r: ["**/*.go"]
structure:
  r:
    severity: warning
    when:
      annotationsAny: ['^// Given']
      referencesAny: ['Describe']
      importsAny: ['testing']
      sourceAny: ['package']
    annotations: ['^// Given']
    forbidAnnotations: ['^// Arrange']
    annotationsAny: ['^// Given']
    annotationsText: ['(?s)Given.*When.*Then']
    forbidImports: ['ginkgo']
    forbidReferences: ['ginkgo']
    requireReferences: ['Describe']
    requireReferencesAny: ['Describe']
    forbidText: ['TODO']
    requireText: ['package']
    requireTextAny: ['package']
    typeName: '^X$'
    paths: ['**/*.go']
    anyOf:
      - name: a
        annotations: ['^// Given']
      - name: b
        anyOf:
          - name: c
            requireTextAny: ['package']
`
	rulesDir := writeRules(t, yml)
	configs, err := loadConfigs(rulesDir)
	if err != nil {
		t.Fatalf("loadConfigs: %v", err)
	}
	cfg := configs[".go"]
	c := cfg.Structure["r"]
	if c.effectiveSeverity() != "warning" {
		t.Fatalf("severity = %q", c.effectiveSeverity())
	}
	if len(c.AnyOf) != 2 || len(c.AnyOf[1].AnyOf) != 1 {
		t.Fatalf("anyOf não compilado recursivamente: %+v", c.AnyOf)
	}
	if len(c.forbidAnnotationRes) != 1 || len(c.When.sourceAnyRes) != 1 {
		t.Fatalf("regex não compilados")
	}
}

func TestConfigCompileInvalidRegex(t *testing.T) {
	fields := []string{
		"annotations", "forbidAnnotations", "annotationsAny", "annotationsText",
		"forbidImports", "forbidReferences", "requireReferences", "requireReferencesAny",
		"forbidText", "requireText", "requireTextAny", "when:\n      sourceAny",
		"when:\n      annotationsAny", "when:\n      referencesAny", "when:\n      importsAny",
	}
	for _, field := range fields {
		yml := "paths:\n  r: [\"**/*.go\"]\nstructure:\n  r:\n    " + field + ": [\"[\"]\n"
		rulesDir := writeRules(t, yml)
		if _, err := loadConfigs(rulesDir); err == nil {
			t.Errorf("esperava erro de regex inválido para %q", field)
		}
	}

	// anyOf aninhado inválido
	nested := `
paths:
  r: ["**/*.go"]
structure:
  r:
    anyOf:
      - name: a
        requireText: ["["]
`
	if _, err := loadConfigs(writeRules(t, nested)); err == nil {
		t.Error("esperava erro de regex inválido em anyOf")
	}

	// severity inválido
	badSev := `
paths:
  r: ["**/*.go"]
structure:
  r:
    severity: info
`
	if _, err := loadConfigs(writeRules(t, badSev)); err == nil || !strings.Contains(err.Error(), "severity") {
		t.Errorf("esperava erro de severity inválido, veio %v", err)
	}
}
