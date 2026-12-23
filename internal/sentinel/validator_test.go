package sentinel

import (
	"strings"
	"testing"
)

func mustNoViolations(t *testing.T, rules string, files map[string]string) {
	t.Helper()
	orphans, violations := runValidation(t, rules, files)
	if len(orphans) != 0 {
		t.Fatalf("orfãos inesperados: %v", orphans)
	}
	if len(violations) != 0 {
		t.Fatalf("violações inesperadas: %+v", violations)
	}
}

func mustViolations(t *testing.T, rules string, files map[string]string) []Violation {
	t.Helper()
	orphans, violations := runValidation(t, rules, files)
	if len(orphans) != 0 {
		t.Fatalf("orfãos inesperados: %v", orphans)
	}
	if len(violations) == 0 {
		t.Fatalf("esperava violações, não houve nenhuma")
	}
	return violations
}

const basePathsRule = "paths:\n  r: [\"**/*.go\"]\nstructure:\n  r:\n"

func TestForbidAnnotations(t *testing.T) {
	rules := basePathsRule + "    forbidAnnotations: ['^//\\s*(Arrange|Act|Assert)\\b']\n"
	// Bloqueia Arrange/Act/Assert
	v := mustViolations(t, rules, map[string]string{
		"a_test.go": "package x\n// Arrange\nfunc f() {}\n",
	})
	if len(v) != 1 || !strings.Contains(v[0].Message, "proibido") {
		t.Fatalf("violação inesperada: %+v", v)
	}
	if v[0].Severity != "error" {
		t.Fatalf("severity default deveria ser error, veio %q", v[0].Severity)
	}
	// Comentário comum passa
	mustNoViolations(t, rules, map[string]string{
		"a_test.go": "package x\n// Given um usuário\nfunc f() {}\n",
	})
}

func TestAnnotationsAny(t *testing.T) {
	rules := basePathsRule + "    annotationsAny: ['^//\\s*Given\\b', '^//\\s*When\\b']\n"
	mustNoViolations(t, rules, map[string]string{
		"a.go": "package x\n// Given algo\nfunc f() {}\n",
	})
	v := mustViolations(t, rules, map[string]string{
		"a.go": "package x\n// nada aqui\nfunc f() {}\n",
	})
	if !strings.Contains(v[0].Message, "nenhuma anotação") {
		t.Fatalf("mensagem inesperada: %s", v[0].Message)
	}
}

func TestAnnotationsTextOrder(t *testing.T) {
	rules := basePathsRule + "    annotationsText: ['(?s)// Given\\n// When\\n// Then']\n"
	mustNoViolations(t, rules, map[string]string{
		"bdd.go": "package x\n// Given\n// When\n// Then\nfunc f() {}\n",
	})
	mustViolations(t, rules, map[string]string{
		"bdd.go": "package x\n// Then\n// When\n// Given\nfunc f() {}\n",
	})
}

func TestRequireReferences(t *testing.T) {
	rules := basePathsRule + "    requireReferences: ['^(ginkgo\\.)?Describe$', '^(ginkgo\\.)?It$']\n"
	// Qualificado e dot-import (bare Describe/It)
	mustNoViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tginkgo.Describe(\"d\", func() {\n\t\tIt(\"i\", func() {})\n\t})\n}\n",
	})
	v := mustViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tginkgo.Describe(\"d\", func() {})\n}\n",
	})
	if !strings.Contains(v[0].Message, "referência exigida ausente") {
		t.Fatalf("mensagem inesperada: %+v", v)
	}
}

func TestRequireReferencesAny(t *testing.T) {
	rules := basePathsRule + "    requireReferencesAny: ['^(ginkgo\\.)?Describe$', '^(ginkgo\\.)?It$']\n"
	mustNoViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tIt(\"i\", func() {})\n}\n",
	})
	v := mustViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tprintln(\"x\")\n}\n",
	})
	if !strings.Contains(v[0].Message, "nenhuma referência") {
		t.Fatalf("mensagem inesperada: %s", v[0].Message)
	}
}

func TestTextRules(t *testing.T) {
	// forbidText
	rules := basePathsRule + "    forbidText: ['TODO']\n"
	mustViolations(t, rules, map[string]string{"a.go": "package x\n// TODO\n"})
	mustNoViolations(t, rules, map[string]string{"a.go": "package x\n// ok\n"})

	// requireText (AND)
	rules = basePathsRule + "    requireText: ['package x', 'func f']\n"
	mustNoViolations(t, rules, map[string]string{"a.go": "package x\nfunc f() {}\n"})
	mustViolations(t, rules, map[string]string{"a.go": "package x\nfunc g() {}\n"})

	// requireTextAny (OR)
	rules = basePathsRule + "    requireTextAny: ['func f', 'func g']\n"
	mustNoViolations(t, rules, map[string]string{"a.go": "package x\nfunc g() {}\n"})
	v := mustViolations(t, rules, map[string]string{"a.go": "package x\nfunc h() {}\n"})
	if !strings.Contains(v[0].Message, "nenhum texto") {
		t.Fatalf("mensagem inesperada: %s", v[0].Message)
	}
}

func TestAnyOf(t *testing.T) {
	rules := basePathsRule + `    anyOf:
      - name: bdd-com-comentarios
        annotations: ['^//\s*Given\b', '^//\s*When\b', '^//\s*Then\b']
      - name: ginkgo
        requireReferences: ['^(ginkgo\.)?Describe$', '^(ginkgo\.)?It$']
`
	// passa por comentários
	mustNoViolations(t, rules, map[string]string{
		"a_test.go": "package x\n// Given\n// When\n// Then\nfunc f() {}\n",
	})
	// passa por ginkgo (violações internas da alternativa de comentários não são emitidas)
	mustNoViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tginkgo.Describe(\"d\", func() {\n\t\tginkgo.It(\"i\", func() {})\n\t})\n}\n",
	})
	// todas falham -> apenas 1 violação no contrato pai, com nomes das tentadas
	v := mustViolations(t, rules, map[string]string{
		"a_test.go": "package x\nfunc f() {\n\tprintln(\"x\")\n}\n",
	})
	if len(v) != 1 {
		t.Fatalf("esperava 1 violação do anyOf, veio %d: %+v", len(v), v)
	}
	if !strings.Contains(v[0].Message, "nenhuma alternativa de anyOf") ||
		!strings.Contains(v[0].Message, "bdd-com-comentarios") ||
		!strings.Contains(v[0].Message, "ginkgo") {
		t.Fatalf("mensagem inesperada: %s", v[0].Message)
	}
}

func TestAnyOfNested(t *testing.T) {
	rules := basePathsRule + `    anyOf:
      - name: externa
        anyOf:
          - name: interna-falha
            requireText: ["NAO_EXISTE"]
          - name: interna-ok
            requireText: ["package x"]
`
	mustNoViolations(t, rules, map[string]string{"a.go": "package x\n"})

	rulesFail := basePathsRule + `    anyOf:
      - name: externa
        anyOf:
          - name: interna-falha
            requireText: ["NAO_EXISTE"]
`
	v := mustViolations(t, rulesFail, map[string]string{"a.go": "package x\n"})
	if len(v) != 1 || !strings.Contains(v[0].Message, "externa") {
		t.Fatalf("esperava 1 violação da alternativa externa, veio %+v", v)
	}
}

func TestWhen(t *testing.T) {
	rules := basePathsRule + `    when:
      sourceAny: ['http\.StatusConflict']
    requireText: ['response\.Body']
`
	// condição verdadeira -> contrato aplicado e falha
	mustViolations(t, rules, map[string]string{
		"a.go": "package x\nfunc f() { if c == http.StatusConflict {} }\n",
	})
	// condição falsa -> contrato ignorado
	mustNoViolations(t, rules, map[string]string{
		"a.go": "package x\nfunc f() { if c == 200 {} }\n",
	})

	// when com múltiplos blocos (AND) e *Any
	rules2 := basePathsRule + `    when:
      importsAny: ['net/http']
      referencesAny: ['StatusConflict']
    forbidText: ['StatusConflict']
`
	mustViolations(t, rules2, map[string]string{
		"a.go": "package x\nimport \"net/http\"\nfunc f() { _ = http.StatusConflict }\n",
	})
	mustNoViolations(t, rules2, map[string]string{
		"a.go": "package x\nimport \"net/http\"\nfunc f() { _ = http.StatusOK }\n",
	})
	// when.annotationsAny
	rules3 := basePathsRule + `    when:
      annotationsAny: ['^//\s*Given\b']
    forbidText: ['Given']
`
	mustViolations(t, rules3, map[string]string{"a.go": "package x\n// Given algo\n"})
	mustNoViolations(t, rules3, map[string]string{"a.go": "package x\n// outra coisa\n"})
}

func TestSeverityAndFailOn(t *testing.T) {
	warnRules := basePathsRule + "    severity: warning\n    forbidText: ['BAD']\n"
	_, violations := runValidation(t, warnRules, map[string]string{"a.go": "package x\n// BAD\n"})
	if len(violations) != 1 || violations[0].effectiveSeverity() != "warning" {
		t.Fatalf("esperava warning, veio %+v", violations)
	}
	if shouldFail("error", nil, violations) {
		t.Error("warning não deveria falhar com --fail-on error")
	}
	if !shouldFail("warning", nil, violations) {
		t.Error("warning deveria falhar com --fail-on warning")
	}

	errRules := basePathsRule + "    forbidText: ['BAD']\n"
	_, violations = runValidation(t, errRules, map[string]string{"a.go": "package x\n// BAD\n"})
	if !shouldFail("error", nil, violations) {
		t.Error("error deveria falhar com --fail-on error")
	}
	if shouldFail("error", nil, nil) {
		t.Error("sem violações não deveria falhar")
	}
}

func TestBackwardCompatibility(t *testing.T) {
	rules := `
names:
  services: "^[a-z0-9_]+_service\\.go$"
structure:
  services:
    annotations: ['^//\s*@Service']
    typeName: "^[A-Z][a-zA-Z0-9]*Service$"
`
	// Arquivo válido
	mustNoViolations(t, rules, map[string]string{
		"order_service.go": "package x\n// @Service\ntype OrderService struct{}\n",
	})
	// Sem anotação e tipo errado
	_, violations := runValidation(t, rules, map[string]string{
		"order_service.go": "package x\ntype Order struct{}\n",
	})
	if len(violations) != 2 {
		t.Fatalf("esperava 2 violações, veio %+v", violations)
	}
	for _, v := range violations {
		if v.effectiveSeverity() != "error" {
			t.Fatalf("severity default deveria ser error: %+v", v)
		}
	}
}

func TestAnyOfSeverityUsesParent(t *testing.T) {
	rules := basePathsRule + `    severity: warning
    anyOf:
      - name: a
        requireText: ["NAO_EXISTE"]
      - name: b
        requireText: ["TAMBEM_NAO"]
`
	_, violations := runValidation(t, rules, map[string]string{"a.go": "package x\n"})
	if len(violations) != 1 || violations[0].effectiveSeverity() != "warning" {
		t.Fatalf("violação anyOf deveria usar severity do pai (warning): %+v", violations)
	}
}
