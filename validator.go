package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tree_sitter_java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// Violation representa uma violação de contrato ou de estrutura de pastas.
type Violation struct {
	Path    string
	Rule    string
	Message string
}

type fileInfo struct {
	imports     []string
	annotations []string
	typeNames   []string
	references  []string
}

var supportedLanguages = map[string]bool{
	".go":   true,
	".java": true,
	".ts":   true,
	".tsx":  true,
}

// validateStructure aplica os contratos de "structure" às regras de nomenclatura
// que casaram com o arquivo.
func validateStructure(root, path, filename string, cfg LanguageConfig) []Violation {
	relPath, err := filepath.Rel(root, path)
	if err != nil {
		relPath = path
	}
	relPath = filepath.ToSlash(relPath)

	matched := cfg.matchingRules(filename, relPath)
	if len(matched) == 0 {
		return nil
	}

	ext := filepath.Ext(filename)
	var info fileInfo
	analyzed := false
	var analyzeErr error

	var violations []Violation
	add := func(ruleName, msg string) {
		violations = append(violations, Violation{Path: relPath, Rule: ruleName, Message: msg})
	}

	for _, ruleName := range matched {
		contract, ok := cfg.Structure[ruleName]
		if !ok {
			continue
		}

		// Regras de estrutura de pastas (não exigem parsing).
		if len(contract.Paths) > 0 {
			okPath := false
			for _, re := range contract.pathRes {
				if re.MatchString(relPath) {
					okPath = true
					break
				}
			}
			if !okPath {
				add(ruleName, fmt.Sprintf("caminho %q não permitido (esperado casar com: %s)", relPath, strings.Join(contract.Paths, ", ")))
			}
		}

		astRules := len(contract.Annotations) > 0 || len(contract.ForbidImports) > 0 ||
			len(contract.ForbidReferences) > 0 || contract.TypeName != ""
		if !astRules {
			continue
		}

		if !supportedLanguages[ext] {
			add(ruleName, fmt.Sprintf("validação estrutural não suportada para arquivos %s", ext))
			continue
		}

		if !analyzed {
			analyzed = true
			src, err := os.ReadFile(path)
			if err != nil {
				analyzeErr = err
			} else {
				info, analyzeErr = analyzeSource(ext, src)
			}
		}
		if analyzeErr != nil {
			add(ruleName, fmt.Sprintf("erro ao analisar arquivo: %v", analyzeErr))
			continue
		}

		// Anotações / decorators.
		for i, pattern := range contract.Annotations {
			found := false
			for _, ann := range info.annotations {
				if contract.annotationRes[i].MatchString(ann) {
					found = true
					break
				}
			}
			if !found {
				add(ruleName, fmt.Sprintf("anotação/decorator exigido ausente: %s", pattern))
			}
		}

		// Imports proibidos.
		for _, imp := range info.imports {
			for i, pattern := range contract.ForbidImports {
				if contract.forbidImportRes[i].MatchString(imp) {
					add(ruleName, fmt.Sprintf("import proibido %q (padrão: %s)", imp, pattern))
				}
			}
		}

		// Referências proibidas (símbolos/selectors).
		if len(contract.ForbidReferences) > 0 {
			if ext != ".go" {
				add(ruleName, "forbidReferences suportado apenas para arquivos .go")
			} else {
				seenRef := make(map[string]bool)
				for _, ref := range info.references {
					for i, pattern := range contract.ForbidReferences {
						if !contract.forbidReferenceRes[i].MatchString(ref) {
							continue
						}
						msg := fmt.Sprintf("referência proibida %q (padrão: %s)", ref, pattern)
						if !seenRef[msg] {
							seenRef[msg] = true
							add(ruleName, msg)
						}
					}
				}
			}
		}

		// Nomes de tipos declarados (classes/structs/interfaces/etc).
		if contract.typeNameRe != nil {
			if len(info.typeNames) == 0 {
				add(ruleName, fmt.Sprintf("nenhum tipo declarado encontrado (esperado: %s)", contract.TypeName))
			} else {
				for _, name := range info.typeNames {
					if !contract.typeNameRe.MatchString(name) {
						add(ruleName, fmt.Sprintf("tipo %q não corresponde a %q", name, contract.TypeName))
					}
				}
			}
		}
	}

	return violations
}

func languageForExt(ext string) *ts.Language {
	switch ext {
	case ".go":
		return ts.NewLanguage(tree_sitter_go.Language())
	case ".java":
		return ts.NewLanguage(tree_sitter_java.Language())
	case ".ts":
		return ts.NewLanguage(tree_sitter_typescript.LanguageTypescript())
	case ".tsx":
		return ts.NewLanguage(tree_sitter_typescript.LanguageTSX())
	}
	return nil
}

func analyzeSource(ext string, src []byte) (fileInfo, error) {
	lang := languageForExt(ext)
	if lang == nil {
		return fileInfo{}, fmt.Errorf("linguagem não suportada: %s", ext)
	}

	parser := ts.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(lang); err != nil {
		return fileInfo{}, err
	}

	tree := parser.Parse(src, nil)
	if tree == nil {
		return fileInfo{}, fmt.Errorf("falha no parsing")
	}
	defer tree.Close()

	root := tree.RootNode()
	var info fileInfo

	switch ext {
	case ".go":
		extractGo(root, src, &info)
	case ".java":
		extractJava(root, src, &info)
	case ".ts", ".tsx":
		extractTypeScript(root, src, &info)
	}

	return info, nil
}

func text(n *ts.Node, src []byte) string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.Utf8Text(src))
}

func walkNode(n *ts.Node, fn func(*ts.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for i := uint(0); i < n.NamedChildCount(); i++ {
		walkNode(n.NamedChild(i), fn)
	}
}

func stripQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') || (first == '`' && last == '`') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func extractGo(root *ts.Node, src []byte, info *fileInfo) {
	// Tipos de topo de arquivo.
	for i := uint(0); i < root.NamedChildCount(); i++ {
		child := root.NamedChild(i)
		if child == nil || child.Kind() != "type_declaration" {
			continue
		}
		for j := uint(0); j < child.NamedChildCount(); j++ {
			spec := child.NamedChild(j)
			if spec == nil {
				continue
			}
			if spec.Kind() == "type_spec" || spec.Kind() == "type_alias" {
				if name := spec.ChildByFieldName("name"); name != nil {
					info.typeNames = append(info.typeNames, text(name, src))
				}
			}
		}
	}

	// Imports, comentários e referências (Go não tem annotations; comentários servem de marcador).
	seenRef := make(map[string]bool)
	addRef := func(ref string) {
		if ref == "" || seenRef[ref] {
			return
		}
		seenRef[ref] = true
		info.references = append(info.references, ref)
	}
	walkNode(root, func(n *ts.Node) {
		switch n.Kind() {
		case "import_spec":
			if p := n.ChildByFieldName("path"); p != nil {
				info.imports = append(info.imports, stripQuotes(text(p, src)))
			}
		case "comment":
			info.annotations = append(info.annotations, text(n, src))
		case "selector_expression":
			// Ex.: http.StatusConflict (preserva pacote/objeto + símbolo).
			addRef(text(n, src))
		case "identifier", "type_identifier", "field_identifier":
			addRef(text(n, src))
		}
	})
}

func isJavaTypeDeclaration(kind string) bool {
	switch kind {
	case "class_declaration", "interface_declaration", "enum_declaration",
		"record_declaration", "annotation_type_declaration":
		return true
	}
	return false
}

func extractJava(root *ts.Node, src []byte, info *fileInfo) {
	for i := uint(0); i < root.NamedChildCount(); i++ {
		decl := root.NamedChild(i)
		if decl == nil || !isJavaTypeDeclaration(decl.Kind()) {
			continue
		}
		if name := decl.ChildByFieldName("name"); name != nil {
			info.typeNames = append(info.typeNames, text(name, src))
		}
		// Anotações ficam dentro do nó "modifiers" (filho direto).
		for j := uint(0); j < decl.NamedChildCount(); j++ {
			child := decl.NamedChild(j)
			if child == nil {
				continue
			}
			if child.Kind() == "modifiers" {
				for k := uint(0); k < child.NamedChildCount(); k++ {
					mod := child.NamedChild(k)
					if mod != nil && (mod.Kind() == "annotation" || mod.Kind() == "marker_annotation") {
						info.annotations = append(info.annotations, text(mod, src))
					}
				}
			} else if child.Kind() == "annotation" || child.Kind() == "marker_annotation" {
				info.annotations = append(info.annotations, text(child, src))
			}
		}
	}

	walkNode(root, func(n *ts.Node) {
		if n.Kind() == "import_declaration" {
			imp := cleanJavaImport(text(n, src))
			if imp != "" {
				info.imports = append(info.imports, imp)
			}
		}
	})
}

func cleanJavaImport(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "import")
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "static")
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ";")
	return strings.TrimSpace(s)
}

func isTypeScriptTypeDeclaration(kind string) bool {
	switch kind {
	case "class_declaration", "abstract_class_declaration", "interface_declaration",
		"enum_declaration", "type_alias_declaration":
		return true
	}
	return false
}

func extractTypeScript(root *ts.Node, src []byte, info *fileInfo) {
	// Coleta declarações de topo, inclusive dentro de export_statement.
	var visitDecl func(n *ts.Node, parent *ts.Node)
	visitDecl = func(n *ts.Node, parent *ts.Node) {
		if n == nil {
			return
		}
		if isTypeScriptTypeDeclaration(n.Kind()) {
			if name := n.ChildByFieldName("name"); name != nil {
				info.typeNames = append(info.typeNames, text(name, src))
			}
			// Decorators podem estar na própria declaração ou no export_statement pai.
			for i := uint(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(i)
				if child != nil && child.Kind() == "decorator" {
					info.annotations = append(info.annotations, text(child, src))
				}
			}
			if parent != nil && parent.Kind() == "export_statement" {
				for i := uint(0); i < parent.NamedChildCount(); i++ {
					child := parent.NamedChild(i)
					if child != nil && child.Kind() == "decorator" {
						info.annotations = append(info.annotations, text(child, src))
					}
				}
			}
			return
		}
		if n.Kind() == "export_statement" || n == root {
			for i := uint(0); i < n.NamedChildCount(); i++ {
				visitDecl(n.NamedChild(i), n)
			}
		}
	}
	visitDecl(root, nil)

	walkNode(root, func(n *ts.Node) {
		if n.Kind() == "import_statement" {
			if srcNode := n.ChildByFieldName("source"); srcNode != nil {
				imp := stripQuotes(text(srcNode, src))
				if imp != "" {
					info.imports = append(info.imports, imp)
				}
			}
		}
	})
}
