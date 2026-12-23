package sentinel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultSentinelIgnore = `.git
vendor
target
build
node_modules
`

// parseExtensions normaliza uma lista separada por vírgulas/espaços (ex: "go,java" ou ".go .java").
func parseExtensions(raw string) []string {
	var exts []string
	seen := make(map[string]bool)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	}) {
		ext := strings.TrimPrefix(strings.TrimSpace(part), ".")
		if ext == "" {
			continue
		}
		ext = strings.ToLower(ext)
		if seen[ext] {
			continue
		}
		seen[ext] = true
		exts = append(exts, ext)
	}
	return exts
}

func rulesTemplate(ext string) string {
	return fmt.Sprintf(`# Regras para arquivos .%s
#
# names: chave = nome da regra; valor = regex aplicada ao NOME do arquivo.
# Um arquivo com essa extensão só é válido se casar com pelo menos um regex.
names:
  minha_regra: "" # preencha com o regex (ex.: "^[a-z0-9_]+_service\\.%s$")

# ignore: (opcional) arquivos/padrões ignorados só nesta linguagem
#   - "arquivo.%s"
#   - "*_test.%s"

# paths: (opcional) seleciona arquivos pelo caminho relativo (globs com **, *, ?),
# usando a mesma chave de names. Um arquivo casa com a regra se casar pelo nome OU caminho.
# paths:
#   minha_regra:
#     - "internal/**/dtos/**"

# exclude: (opcional) exclusões por regra. Padrões sem "/" testam o NOME do arquivo;
# padrões com "/" testam o CAMINHO relativo. Arquivo excluído não casa com a regra.
# exclude:
#   minha_regra:
#     - "*_test.go"

# structure: (opcional) regras estruturais, usando a mesma chave de names.
# Preencha apenas o que quiser validar; campos vazios são ignorados.
structure:
  minha_regra:
    paths: []           # diretórios permitidos (globs; ** = qualquer pasta)
    annotations: []     # annotations/decorators exigidos (regex)
    forbidImports: []   # imports proibidos (regex)
    forbidReferences: [] # referências proibidas (regex; apenas .go)
    typeName: ""        # regex para os tipos declarados no arquivo

# directories: (opcional) valida diretórios como unidade.
# Todo diretório cujo caminho relativo casar com paths deve conter os arquivos
# listados em require (nomes exatos ou globs).
directories:
  minha_entidade:
    paths: []           # ex.: ["internal/domain/*/*"]
    when:
      has: []           # opcional: só valida se houver arquivo que case (ex.: ["entity.go"])
    require: []         # ex.: ["repository.go", "service.go"]
`, ext, ext, ext, ext)
}

func runInit(root string, extensions []string) error {
	rulesDir := filepath.Join(root, ".rules")
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		return fmt.Errorf("erro ao criar diretório %s: %w", rulesDir, err)
	}

	files := map[string]string{
		filepath.Join(root, "sentinel.ignore"): defaultSentinelIgnore,
	}
	for _, ext := range extensions {
		files[filepath.Join(rulesDir, ext+".yaml")] = rulesTemplate(ext)
	}

	for path, content := range files {
		if _, err := os.Stat(path); err == nil {
			fmt.Printf("Ignorado (já existe): %s\n", path)
			continue
		}

		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return fmt.Errorf("erro ao criar %s: %w", path, err)
		}

		fmt.Printf("Criado: %s\n", path)
	}

	return nil
}
