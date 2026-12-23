# Sentinel

CLI de alta performance escrita em Go para impor convenções de nomenclatura de arquivos e regras estruturais de código em projetos de qualquer linguagem.

- **Configuration-driven**: regras vivem nos repositórios alvo (ou em um repositório central de padrões da equipe).
- **Agnóstico de linguagem**: o binário é compilado uma única vez; cada linguagem tem seu próprio YAML de regras.
- **Deny-by-default por extensão**: qualquer arquivo de uma extensão configurada precisa casar com uma regra.
- **Multi-repo e CI/CD**: use `-config` para apontar para um diretório central de regras.

## Instalação

Requer Go e compilador C (CGO habilitado) por causa do Tree-sitter.

```bash
# A partir do código-fonte
git clone https://github.com/lucasramosdev/sentinel.git
cd sentinel
go install .

# Ou, se o repositório estiver publicado
go install github.com/lucasramosdev/sentinel@latest
```

O binário fica em `$(go env GOPATH)/bin` (geralmente `~/go/bin`). Garanta que está no `PATH`:

```bash
export PATH="$HOME/go/bin:$PATH"
```

## Uso

```bash
# Criar estrutura padrão (.rules/ e sentinel.ignore; sem YAMLs)
sentinel init

# Criar .rules/ com templates (placeholders) para as extensões informadas
sentinel init --ext go,java
sentinel init -e .go,.ts

# Validar o diretório atual (usa ./.rules e ./sentinel.ignore)
sentinel

# Validar outro diretório
sentinel -root ./servico-pagamentos

# Usar regras centralizadas
sentinel -root ./servico-pagamentos -config ../padroes-arquitetura/.rules

# Visualização para humano (agrupada por arquivo, com cores em terminal)
sentinel --output human

# Ajuda
sentinel help
```

### Flags

| Flag | Padrão | Descrição |
|------|--------|-----------|
| `--root`, `-r` | `.` | Diretório raiz a validar (ou onde o `init` cria os arquivos) |
| `--config` | `.rules` | Diretório com os YAMLs de regras |
| `--output`, `-o` | `ai` | Modo de visualização: `ai` (saída estruturada/estável) ou `human` (agrupada por arquivo, resumida e colorida em terminal) |
| `--fail-on` | `error` | Quando falhar (exit 1): `error` (apenas violações `error`) ou `warning` (qualquer warning também falha) |
| `--ext`, `-e` | vazio | (somente `init`) Extensões separadas por vírgula para criar `.rules/<ext>.yaml` com template; se omitida, nenhum YAML é criado |

Saída:
- **Exit 0**: tudo válido (ou nenhuma regra configurada).
- **Exit 1**: arquivos fora das regras e/ou violações de contrato/estrutura (stdout), ou erro de configuração/varredura (stderr).

Modos de saída (`--output` / `-o`):
- `ai` (padrão): formato estruturado e estável, otimizado para agentes de IA e logs (`- caminho [regra]: mensagem`). Em caso de sucesso imprime apenas `arquitetura ok` para economizar tokens.
- `human`: resumo agrupado por arquivo, com cores ANSI quando em terminal e `NO_COLOR` respeitado; sem cor quando redirecionado.

## Regras

### Nomenclatura

Cada arquivo `<ext>.yaml` (ou `<ext>.yml`) dentro de `-config` define as regras para arquivos `.<ext>`.
Ex.: `go.yaml` → `*.go`, `java.yaml` → `*.java`, `ts.yaml` → `*.ts`.

```yaml
ignore:            # opcional: globs ignorados apenas nesta linguagem
  - "main.go"
  - "*_test.go"

names:             # nome-da-regra: regex aplicada ao NOME do arquivo
  services: "^[a-z0-9_]+_service\\.go$"
  components: "^[a-z0-9_]+_component\\.go$"

paths:             # nome-da-regra: globs de caminho relativo (seleção por pasta)
  dtos: ["internal/dtos/**"]

exclude:           # exclusões por regra (nome do arquivo ou caminho relativo)
  dtos:
    - "*_test.go"
```

- Um arquivo com extensão configurada é válido se casar com **pelo menos uma** regra: pelo nome (`names`) ou pelo caminho (`paths`).
- `paths` usa globs de caminho relativo com `**`, `*` e `?` (padrão terminado em `/` vira `/**`). Ex.: todos os `.go` em `internal/dtos/**` recebem a regra `dtos`, independentemente do nome do arquivo.
- Regras em `paths` podem ser usadas em `structure` mesmo sem existir em `names`.
- `exclude` remove uma regra de um arquivo específico: padrões sem `/` testam o nome do arquivo; com `/` testam o caminho relativo. O arquivo pode casar com outra regra (ou ser ignorado em `ignore`); se nenhuma regra restar, continua sendo reportado como fora de regra.
- Extensões sem YAML correspondente não são validadas.
- Em regex YAML, escape barras invertidas (`\\.` em vez de `\.`).

### Ignore global

`sentinel.ignore` na raiz (`-root`) funciona como `.gitignore`: cada padrão é comparado com o caminho completo e com cada segmento; diretórios ignorados são pulados.

```gitignore
.git
vendor
target
build
node_modules
```

### Estrutura e contratos (Fase 2)

Bloco `structure` opcional, chaveado pelo nome de uma regra de `names`:

```yaml
names:
  services: "^[A-Z][a-zA-Z0-9]+Service\\.java$"
paths:
  dtos: ["**/dto/**"]

structure:
  services:
    severity: error                          # error (padrão) ou warning
    paths: ["**/service/**"]                # diretórios permitidos (glob com **, *, ?)
    annotations: ["@Service"]               # todos exigidos (comentários/anotações)
    forbidAnnotations: ["(?i)^//\\s*(Arrange|Act|Assert)\\b"]
    annotationsAny: ["^//\\s*Given\\b", "^//\\s*When\\b"]   # pelo menos um
    annotationsText: ["(?s)Given.*When.*Then"]                   # texto concatenado em ordem
    forbidImports: ["\\.controller\\.", "\\.infra\\."]
    forbidReferences: ["http\\.StatusConflict"]  # símbolos proibidos (apenas .go)
    requireReferences: ["^(ginkgo\\.)?Describe$"]  # todos exigidos (apenas .go)
    requireReferencesAny: ["@Entity", "@Table"]      # pelo menos um (apenas .go)
    forbidText: ["TODO"]                    # conteúdo bruto do arquivo
    requireText: ["package "]
    requireTextAny: ["// Given", "Describe"]
    typeName: "^[A-Z][a-zA-Z0-9]+Service$"  # regex para todo tipo declarado no arquivo
    when:                                   # opcional: só aplica se a condição for verdadeira
      annotationsAny: ["^//\\s*Given\\b"]
      referencesAny: ["status"]
      importsAny: ["net/http"]
      sourceAny: ["response\\.Code"]
    anyOf:                                  # opcional: OR entre alternativas
      - name: comentarios
        annotations: ["^//\\s*Given\\b", "^//\\s*When\\b", "^//\\s*Then\\b"]
      - name: ginkgo
        requireReferences: ["^(ginkgo\\.)?Describe$", "^(ginkgo\\.)?It$"]
  dtos:
    paths: ["**/dto/**"]
    typeName: "^[A-Z][a-zA-Z0-9]+DTO$"
```

- **`paths`**: o caminho relativo do arquivo precisa casar com ao menos um glob (`**/service/**` cobre `service/X.java` e `a/b/service/X.java`; padrão terminado em `/` vira `/**`).
- **`annotations`**: Java valida `@Annotation` em declarações de tipo; TS valida `@decorator` em classes; Go usa comentários como marcadores (ex.: `// @Handler`).
- **`forbidImports`**: cada import do arquivo é testado contra os regex; se casar, violação.
- **`forbidReferences`** (apenas `.go`): regex contra referências do arquivo (identifiers e selectors completos). Permite distinguir símbolos do mesmo pacote: `http\.StatusConflict` bloqueia `http.StatusConflict` sem bloquear `http.DetectContentType`. Útil para impedir que rotas chamem `Repository` diretamente.
- **`forbidAnnotations` / `annotationsAny` / `annotationsText`**: restrições e alternativas sobre comentários/anotações; `annotationsText` recebe todos concatenados em ordem de fonte separados por `\n` (permite validar ordem).
- **`requireReferences` (AND) / `requireReferencesAny` (OR)** (apenas `.go`): exigem referências/símbolos presentes no arquivo.
- **`forbidText` / `requireText` / `requireTextAny`**: regras sobre o conteúdo bruto do arquivo; valem para qualquer extensão.
- **`when`**: condição de aplicação com `annotationsAny`, `referencesAny`, `importsAny`, `sourceAny` combinados com AND; se falsa, o contrato é ignorado para o arquivo.
- **`anyOf`**: alternativas de contrato (OR); passa se ao menos uma não gerar violações. Se todas falharem, emite uma única violação no contrato pai citando as alternativas tentadas. Recursivo. Alternativas usam a severidade do contrato pai.
- **`severity`**: `error` (padrão) ou `warning`. Warnings são exibidos mas não falham o comando por padrão; use `--fail-on warning` para fazê-los falhar.
- **`typeName`**: todos os tipos de topo declarados devem casar com o regex (classes/interfaces/enums/records em Java/TS; `type X ...` em Go). Sem tipo declarado também é violação.
- Linguagens com parsing via Tree-sitter: `.go`, `.java`, `.ts`, `.tsx`.

Campos de um mesmo contrato são combinados com AND, exceto `anyOf` (OR). O Sentinel não contém regras específicas de linguagem/estilo: primitivas genéricas permitem expressar convenções (inclusive BDD) inteiramente no YAML.

### Regras de diretório

Valida diretórios como unidade, independentemente de arquivos individuais:

```yaml
directories:
  subentidade:
    paths: ["internal/domain/*/*"]              # diretórios que casam com o glob
    when:
      has: ["entity.go", "*_entity.go"]         # opcional: só aplica se houver algum desses
    require: ["repository.go", "service.go"]    # arquivos exigidos (nomes ou globs)
```

Todo diretório cujo caminho relativo casar com `paths` e satisfizer `when.has` (se definido) deve conter todos os arquivos de `require`. O `when.has` evita manter lista manual de subentidades e evita confundir diretórios auxiliares (`files`, `storage`) que não possuem `entity.go`. Diretórios ignorados pelo `sentinel.ignore` não são validados.

## Estrutura do projeto

```
sentinel/
├── main.go        # Entrypoint, flags e subcomandos (init, help)
├── config.go      # Leitura dos YAMLs, compilação de regex/globs e sentinel.ignore
├── matcher.go     # Varredura (filepath.WalkDir) e aplicação das regras
├── validator.go   # Parsing Tree-sitter e validação de contratos/estrutura
├── init.go        # Lógica do `sentinel init`
├── help.go        # Texto do `sentinel help`
├── AGENTS.md      # Guia para agentes de IA
├── go.mod
├── sentinel.ignore
└── .rules/
    ├── go.yaml
    ├── java.yaml
    └── ts.yaml
```

## Roadmap

- [x] **Fase 1**: validação de nomenclatura por extensão, ignore em dois níveis, flags, `init`
- [x] **Fase 2**: parsing via Tree-sitter, contratos (annotations, imports/referências proibidas, nomes de tipos), seleção por caminho, restrição de pastas e validação de diretórios
- [ ] **Fase 3**: templates de CI/CD (GitHub Actions/GitLab CI), `-format` (`json`, `sarif`), flag `-lang`
- [ ] **Fase 4**: testes automatizados, GoReleaser para Linux/macOS/Windows
