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

## Plugins externos (análises específicas de linguagem/biblioteca)

O core do Sentinel não embute regras de TypeScript, React ou React Query. Para
análises semânticas/tipos/comportamento de biblioteca, use `.rules/plugins.yaml`:

```yaml
plugins:
  - name: typescript-react
    command: ["node", "scripts/sentinel-react-plugin.mjs"]
    extensions: [".ts", ".tsx"]
    timeoutSeconds: 60
    options:
      forbidAny: true
      # opções livremente interpretadas pelo plugin
```

O Sentinel executa o comando com `cwd` na raiz validada, envia um JSON no stdin e
lê um JSON no stdout:

```json
// stdin (request)
{
  "version": 1,
  "root": "/abs/path/projeto",
  "files": [
    {"path": "/abs/path/projeto/src/pages/Orders.tsx", "relativePath": "src/pages/Orders.tsx"}
  ],
  "options": {"forbidAny": true}
}

// stdout (response)
{
  "findings": [
    {
      "path": "src/pages/Orders.tsx",
      "rule": "react-query/optimistic-rollback",
      "severity": "error",
      "message": "useMutation com update otimista sem rollback em onError",
      "line": 42
    }
  ]
}
```

Regras:
- `rule` padrão é o `name` do plugin; `severity` padrão é `error` (`error` ou `warning`);
- `path` pode ser relativo à raiz (recomendado) ou absoluto; `line` é opcional;
- o plugin pode ler arquivos do disco usando `root`/`files`, por exemplo para usar
  o TypeScript Compiler API (`typescript` do projeto) e o type checker;
- `plugins.yaml` não é tratado como configuração de linguagem;
- plugins respeitam `sentinel.ignore` e o `ignore` do YAML da extensão;
- erro de execução, JSON inválido ou finding inválido faz o comando falhar com exit 1.

Exemplo de plugin mínimo em Node (detecção real de nó de tipo `any` via TypeScript,
sem confundir com `expect.any(String)` ou string `"any"`):

```js
// scripts/sentinel-react-plugin.mjs
import ts from "typescript";
import fs from "node:fs";
import path from "node:path";

let input = "";
for await (const chunk of process.stdin) input += chunk;
const req = JSON.parse(input);
const findings = [];

for (const f of req.files) {
  const src = fs.readFileSync(f.path, "utf8");
  const sf = ts.createSourceFile(f.path, src, ts.ScriptTarget.Latest, true);
  const visit = (node) => {
    if (node.kind === ts.SyntaxKind.AnyKeyword && req.options?.forbidAny) {
      findings.push({
        path: f.relativePath,
        rule: "typescript/no-any",
        severity: "error",
        message: "uso explícito do tipo any",
        line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
      });
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
}
process.stdout.write(JSON.stringify({ findings }));
```

Análises de camadas/chamadas e React Query podem viver no mesmo plugin (AST/type
checker/ESLint API do projeto); testes de comportamento continuam no Vitest/CI.

## Estrutura do projeto

```
sentinel/
├── main.go        # Entrypoint, flags e subcomandos (init, help)
├── config.go      # Leitura dos YAMLs, compilação de regex/globs e sentinel.ignore
├── matcher.go     # Varredura (filepath.WalkDir) e aplicação das regras
├── validator.go   # Parsing Tree-sitter e validação de contratos/estrutura
├── plugins.go     # Suporte a plugins externos (.rules/plugins.yaml)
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
