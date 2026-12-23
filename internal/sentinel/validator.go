package sentinel

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tree_sitter_java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// Violation representa uma violação de contrato ou de estrutura de pastas.
type Violation struct {
	Path     string
	Rule     string
	Severity string
	Message  string
	Line     int
}

func (v Violation) effectiveSeverity() string {
	if v.Severity == "" {
		return "error"
	}
	return v.Severity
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

// fileContext carrega sob demanda o conteúdo bruto e a análise AST do arquivo.
type fileContext struct {
	path    string
	relPath string
	ext     string

	src       []byte
	srcLoaded bool
	srcErr    error

	info       fileInfo
	infoLoaded bool
	infoErr    error
}

func (c *fileContext) source() ([]byte, error) {
	if !c.srcLoaded {
		c.srcLoaded = true
		c.src, c.srcErr = os.ReadFile(c.path)
	}
	return c.src, c.srcErr
}

func (c *fileContext) ast() (fileInfo, error) {
	if !c.infoLoaded {
		c.infoLoaded = true
		if !supportedLanguages[c.ext] {
			c.infoErr = fmt.Errorf("linguagem não suportada: %s", c.ext)
			return c.info, c.infoErr
		}
		src, err := c.source()
		if err != nil {
			c.infoErr = err
			return c.info, c.infoErr
		}
		c.info, c.infoErr = analyzeSource(c.ext, src)
	}
	return c.info, c.infoErr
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

	ctx := &fileContext{
		path:    path,
		relPath: relPath,
		ext:     filepath.Ext(filename),
	}

	var violations []Violation
	for _, ruleName := range matched {
		contract, ok := cfg.Structure[ruleName]
		if !ok {
			continue
		}
		violations = append(violations, evaluateContract(&contract, ctx, ruleName)...)
	}
	return violations
}

// evaluateContract aplica um contrato (e suas alternativas anyOf) a um arquivo.
func evaluateContract(c *Contract, ctx *fileContext, ruleName string) []Violation {
	severity := c.effectiveSeverity()
	var violations []Violation
	add := func(msg string) {
		violations = append(violations, Violation{
			Path:     ctx.relPath,
			Rule:     ruleName,
			Severity: severity,
			Message:  msg,
		})
	}

	// Condição de aplicação: se falsa, o contrato inteiro é ignorado.
	if c.When != nil && !conditionMatches(c.When, ctx) {
		return nil
	}

	// Regras de estrutura de pastas (não exigem parsing).
	if len(c.Paths) > 0 {
		okPath := false
		for _, re := range c.pathRes {
			if re.MatchString(ctx.relPath) {
				okPath = true
				break
			}
		}
		if !okPath {
			add(fmt.Sprintf("caminho %q não permitido (esperado casar com: %s)", ctx.relPath, strings.Join(c.Paths, ", ")))
		}
	}

	hasAnnotationRules := len(c.Annotations) > 0 || len(c.ForbidAnnotations) > 0 ||
		len(c.AnnotationsAny) > 0 || len(c.AnnotationsText) > 0
	hasReferenceRules := len(c.ForbidReferences) > 0 || len(c.RequireReferences) > 0 ||
		len(c.RequireReferencesAny) > 0
	hasImportRules := len(c.ForbidImports) > 0
	astRules := hasAnnotationRules || hasReferenceRules || hasImportRules || c.typeNameRe != nil

	if astRules {
		if !supportedLanguages[ctx.ext] {
			add(fmt.Sprintf("validação estrutural não suportada para arquivos %s", ctx.ext))
		} else {
			info, err := ctx.ast()
			if err != nil {
				add(fmt.Sprintf("erro ao analisar arquivo: %v", err))
			} else {
				evaluateASTRules(c, ctx, info, add)
			}
		}
	}

	// Regras sobre o conteúdo bruto do arquivo.
	if len(c.ForbidText) > 0 || len(c.RequireText) > 0 || len(c.RequireTextAny) > 0 {
		src, err := ctx.source()
		if err != nil {
			add(fmt.Sprintf("erro ao ler arquivo: %v", err))
		} else {
			content := string(src)
			for i, pattern := range c.ForbidText {
				if c.forbidTextRes[i].MatchString(content) {
					add(fmt.Sprintf("texto proibido encontrado (padrão: %s)", pattern))
				}
			}
			for i, pattern := range c.RequireText {
				if !c.requireTextRes[i].MatchString(content) {
					add(fmt.Sprintf("texto exigido ausente: %s", pattern))
				}
			}
			if len(c.RequireTextAny) > 0 && !anyRegexMatchesString(c.requireTextAnyRes, content) {
				add(fmt.Sprintf("nenhum texto exigido encontrado (esperado algum de: %s)", strings.Join(c.RequireTextAny, ", ")))
			}
		}
	}

	// anyOf: OR entre alternativas. Violações internas só são emitidas se TODAS
	// as alternativas falharem (e, nesse caso, apenas uma violação do contrato pai).
	if len(c.AnyOf) > 0 {
		passed := false
		var tried []string
		for i := range c.AnyOf {
			alt := &c.AnyOf[i]
			name := alt.Name
			if name == "" {
				name = fmt.Sprintf("alternativa-%d", i+1)
			}
			tried = append(tried, name)
			if len(evaluateContract(alt, ctx, ruleName)) == 0 {
				passed = true
				break
			}
		}
		if !passed {
			add(fmt.Sprintf("nenhuma alternativa de anyOf satisfeita (tentadas: %s)", strings.Join(tried, ", ")))
		}
	}

	return violations
}

func evaluateASTRules(c *Contract, ctx *fileContext, info fileInfo, add func(string)) {
	// Anotações / decorators / comentários.
	for i, pattern := range c.Annotations {
		found := false
		for _, ann := range info.annotations {
			if c.annotationRes[i].MatchString(ann) {
				found = true
				break
			}
		}
		if !found {
			add(fmt.Sprintf("anotação/decorator exigido ausente: %s", pattern))
		}
	}

	seenForbidAnn := make(map[string]bool)
	for _, ann := range info.annotations {
		for i, pattern := range c.ForbidAnnotations {
			if !c.forbidAnnotationRes[i].MatchString(ann) {
				continue
			}
			msg := fmt.Sprintf("anotação/comentário proibido %q (padrão: %s)", ann, pattern)
			if !seenForbidAnn[msg] {
				seenForbidAnn[msg] = true
				add(msg)
			}
		}
	}

	if len(c.AnnotationsAny) > 0 && !anyRegexMatchesValues(c.annotationsAnyRes, info.annotations) {
		add(fmt.Sprintf("nenhuma anotação/comentário exigido encontrado (esperado algum de: %s)", strings.Join(c.AnnotationsAny, ", ")))
	}

	if len(c.AnnotationsText) > 0 {
		joined := strings.Join(info.annotations, "\n")
		for i, pattern := range c.AnnotationsText {
			if !c.annotationsTextRes[i].MatchString(joined) {
				add(fmt.Sprintf("texto de anotações/comentários não corresponde a %q", pattern))
			}
		}
	}

	// Imports proibidos.
	for _, imp := range info.imports {
		for i, pattern := range c.ForbidImports {
			if c.forbidImportRes[i].MatchString(imp) {
				add(fmt.Sprintf("import proibido %q (padrão: %s)", imp, pattern))
			}
		}
	}

	// Referências (símbolos/selectors).
	hasReferenceRules := len(c.ForbidReferences) > 0 || len(c.RequireReferences) > 0 ||
		len(c.RequireReferencesAny) > 0
	if hasReferenceRules {
		if ctx.ext != ".go" {
			add("regras de referências suportadas apenas para arquivos .go")
		} else {
			seenRef := make(map[string]bool)
			for _, ref := range info.references {
				for i, pattern := range c.ForbidReferences {
					if !c.forbidReferenceRes[i].MatchString(ref) {
						continue
					}
					msg := fmt.Sprintf("referência proibida %q (padrão: %s)", ref, pattern)
					if !seenRef[msg] {
						seenRef[msg] = true
						add(msg)
					}
				}
			}
			for i, pattern := range c.RequireReferences {
				if !anyRegexMatchesValues([]*regexp.Regexp{c.requireReferenceRes[i]}, info.references) {
					add(fmt.Sprintf("referência exigida ausente: %s", pattern))
				}
			}
			if len(c.RequireReferencesAny) > 0 && !anyRegexMatchesValues(c.requireReferenceAnyRes, info.references) {
				add(fmt.Sprintf("nenhuma referência exigida encontrada (esperado algum de: %s)", strings.Join(c.RequireReferencesAny, ", ")))
			}
		}
	}

	// Nomes de tipos declarados (classes/structs/interfaces/etc).
	if c.typeNameRe != nil {
		if len(info.typeNames) == 0 {
			add(fmt.Sprintf("nenhum tipo declarado encontrado (esperado: %s)", c.TypeName))
		} else {
			for _, name := range info.typeNames {
				if !c.typeNameRe.MatchString(name) {
					add(fmt.Sprintf("tipo %q não corresponde a %q", name, c.TypeName))
				}
			}
		}
	}
}

func conditionMatches(w *FileCondition, ctx *fileContext) bool {
	if w == nil || w.empty() {
		return true
	}

	if len(w.SourceAny) > 0 {
		src, err := ctx.source()
		if err != nil || !anyRegexMatchesString(w.sourceAnyRes, string(src)) {
			return false
		}
	}

	needsInfo := len(w.AnnotationsAny) > 0 || len(w.ReferencesAny) > 0 || len(w.ImportsAny) > 0
	if needsInfo {
		info, err := ctx.ast()
		if err != nil {
			return false
		}
		if len(w.AnnotationsAny) > 0 && !anyRegexMatchesValues(w.annotationAnyRes, info.annotations) {
			return false
		}
		if len(w.ReferencesAny) > 0 && !anyRegexMatchesValues(w.referenceAnyRes, info.references) {
			return false
		}
		if len(w.ImportsAny) > 0 && !anyRegexMatchesValues(w.importAnyRes, info.imports) {
			return false
		}
	}

	return true
}

func anyRegexMatchesValues(res []*regexp.Regexp, values []string) bool {
	for _, re := range res {
		for _, v := range values {
			if re.MatchString(v) {
				return true
			}
		}
	}
	return false
}

func anyRegexMatchesString(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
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
