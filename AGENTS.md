# Sentinel — Guia para Agentes de IA

Sentinel é uma CLI em Go que valida convenções de nomenclatura de arquivos de forma
configuration-driven e agnóstica de linguagem. Regras ficam no repositório alvo
(ou em um diretório central via `-config`).

## Comandos

```bash
sentinel init                     # cria .rules/ e sentinel.ignore (sem YAMLs)
sentinel init -ext go,java        # cria .rules/{go,java}.yaml com template
sentinel help                     # imprime ajuda completa
sentinel                          # valida usando ./.rules e ./sentinel.ignore
sentinel -root ./svc -config ../padroes/.rules
```

Flags:
- `--root` / `-r` (padrão `.`): diretório a validar (ou onde o `init` cria os arquivos).
- `--config` (padrão `.rules`): diretório com YAMLs de regras.
- `--output` / `-o` (padrão `ai`): formato de saída. `ai` = saída estruturada
  (ótima para agentes/parsers); `human` = agrupada por arquivo, resumida e colorida.
- `--fail-on` (padrão `error`): `error` só falha com violações error; `warning`
  falha com qualquer warning também.
- Em `init`, `--root`/`-r` define onde a estrutura é criada (não sobrescreve existentes).
- Em `init`, `--ext` / `-e` (lista separada por vírgula, com ou sem ponto) cria
  `.rules/<ext>.yaml` com um template (regra de nome e de structure como placeholders
  vazios); se omitida, nenhum YAML é criado. Valores vazios em `names` são ignorados
  na validação. (O pacote `flag` do Go também aceita uma única barra: `-root`.)

## Formato das regras

Cada `<ext>.yaml` (ou `<ext>.yml`) dentro de `-config` vale para arquivos `.<ext>`.
Ex.: `go.yaml` → `*.go`, `java.yaml` → `*.java`.

```yaml
ignore:            # opcional: globs ignorados só nesta linguagem
  - "main.go"
  - "*_test.go"
names:             # regra: regex aplicada ao NOME do arquivo (não ao caminho)
  services: "^[a-z0-9_]+_service\\.go$"
  components: "^[a-z0-9_]+_component\\.go$"
paths:             # regra: globs de caminho relativo (seleção por pasta)
  dtos: ["internal/dtos/**"]
exclude:           # exclusões por regra (sem "/" = nome; com "/" = caminho relativo)
  dtos: ["*_test.go"]
```

Semântica:
- Um arquivo com extensão configurada é válido se casar com **pelo menos uma** regra,
  seja pelo nome (`names`) ou pelo caminho relativo (`paths`).
- `paths` usa globs com `**`, `*` e `?`; padrão terminado em `/` vira `/**`.
  Ex.: `internal/dtos/**` aplica a regra a todos os arquivos daquela extensão na pasta.
- Uma regra pode existir só em `names`, só em `paths` ou em ambos (união/OR).
- `exclude.<regra>` remove a regra para os arquivos que casarem: padrões sem `/`
  comparam com o nome do arquivo; com `/` comparam com o caminho relativo.
  Se o arquivo não casar com nenhuma outra regra, continua sendo violação (orfão).
- Extensões sem YAML correspondente são ignoradas.
- `sentinel.ignore` em `-root` é global, estilo `.gitignore`: cada padrão é comparado
  com o caminho completo e com cada segmento do caminho; diretórios ignorados são pulados.
- `ignore` no YAML compara pelo nome do arquivo/caminho (mesma lógica glob).
- Em regex YAML, escape barras invertidas (`\\.` em vez de `\.`).

## Regras estruturais (Fase 2)

Bloco `structure` opcional, chaveado pelo nome de uma regra de `names`:

```yaml
structure:
  services:
    severity: error                    # error (padrão) ou warning
    when:                              # opcional: só aplica se condição verdadeira
      annotationsAny: ["^//\\s*Given\\b"]
      referencesAny: ["Describe"]
      importsAny: ["net/http"]
      sourceAny: ["response\\.Code"]
    paths: ["**/service/**"]           # globs de caminho relativo permitidos (**, *, ?)
    annotations: ["@Service"]           # todos exigidos (comentários/anotações)
    forbidAnnotations: ["(?i)^//\\s*(Arrange|Act|Assert)\\b"]
    annotationsAny: ["^//\\s*Given\\b"]     # pelo menos um
    annotationsText: ["(?s)Given.*When.*Then"]  # texto concatenado em ordem de fonte
    forbidImports: ["\\.controller\\.", "\\.infra\\."]  # regex de imports proibidos
    forbidReferences: ["http\\.StatusConflict"]  # símbolos proibidos (apenas .go)
    requireReferences: ["^(ginkgo\\.)?Describe$"]      # todos exigidos (.go)
    requireReferencesAny: ["Describe", "It"]             # pelo menos um (.go)
    forbidText: ["TODO"]               # conteúdo bruto do arquivo
    requireText: ["package "]
    requireTextAny: ["// Given", "Describe"]
    typeName: "^[A-Z][a-zA-Z0-9]+Service$"  # regex para todo tipo declarado no arquivo
    anyOf:                              # OR entre alternativas (recursivo)
      - name: comentarios
        annotations: ["^//\\s*Given\\b", "^//\\s*When\\b", "^//\\s*Then\\b"]
      - name: ginkgo
        requireReferences: ["^(ginkgo\\.)?Describe$", "^(ginkgo\\.)?It$"]

directories:
  subentidade:
    paths: ["internal/domain/*/*"]                 # diretórios que casam com o glob
    when:
      has: ["entity.go", "*_entity.go"]            # opcional: só aplica se houver algum
    require: ["repository.go", "service.go"]       # arquivos exigidos (nomes ou globs)
```

Detalhes:
- Parsing via Tree-sitter para `.go`, `.java`, `.ts` e `.tsx`.
- `paths`: o caminho relativo do arquivo precisa casar com ao menos um glob.
  `**/service/**` cobre `service/X.java` e `a/b/service/X.java`; `/` final vira `/**`.
- `annotations`: exigidas em cada arquivo que casa com a regra. Em Java valida
  `@Annotation` de declarações de tipo; em TS valida `@decorator` de classes; em Go
  valida comentários no arquivo (use marcadores como `// @Handler`).
- `forbidImports`: cada import do arquivo é testado contra os regex; se casar, violação.
- `forbidReferences` (apenas `.go`): testa identifiers e selectors completos extraídos
  via Tree-sitter. Ex.: `http\.StatusConflict` bloqueia `http.StatusConflict` mas não
  `http.DetectContentType`; `Repository` detecta chamadas diretas a repositórios.
- Campos novos: `forbidAnnotations`, `annotationsAny`, `annotationsText`,
  `requireReferences`, `requireReferencesAny`, `forbidText`, `requireText`,
  `requireTextAny`, `when` (annotationsAny/referencesAny/importsAny/sourceAny),
  `anyOf` (alternativas com `name` opcional), `severity` (`error`/`warning`).
  `annotations` continua exigindo todos; campos do contrato combinam com AND,
  exceto `anyOf` (OR, emite uma única violação no pai se todas falharem).
  Violações trazem `[error]`/`[warning]`; warnings não falham por padrão
  (`--fail-on warning` muda isso).
- `directories`: cada diretório cujo caminho relativo casar com `paths` e satisfizer
  `when.has` (se definido) precisa conter todos os arquivos de `require` (nomes exatos
  ou globs). Independe da extensão do YAML. `when.has` evita lista manual e falsos
  positivos em diretórios auxiliares como `files`/`storage`.
- `typeName`: todos os tipos de topo declarados no arquivo devem casar com o regex
  (classes/interfaces/enums/records em Java/TS; `type X ...` em Go). Se não houver
  tipo declarado, também é violação.
- Uma chave de `structure` sem regra correspondente em `names` gera erro de config.
- Linguagem com contrato AST mas extensão não suportada gera violação.

## Plugins externos (`.rules/plugins.yaml`)

Análises específicas de linguagem/biblioteca (ex.: TypeScript/React, React Query)
entram como plugins externos, não no core:

```yaml
plugins:
  - name: typescript-react
    command: ["node", "scripts/plugin.mjs"]
    extensions: [".ts", ".tsx"]
    timeoutSeconds: 60
    options: {}
```

- Request JSON no stdin: `{version:1, root, files:[{path, relativePath}], options}`.
- Response JSON no stdout: `{findings:[{path, rule?, severity?, message, line?}]}`.
- `severity` padrão `error`; `rule` padrão é o `name` do plugin; `path` relativo à raiz.
- Findings entram na mesma saída/severidade/`--fail-on`/exit code.
- Plugins respeitam `sentinel.ignore` e `ignore` da linguagem; `plugins.yaml` não é
  uma linguagem. Erros de plugin (exit != 0, JSON/finding inválido) saem com exit 1.
- Use `root`/`files` no plugin para ler o projeto e usar ferramentas da stack
  (TypeScript Compiler API, ESLint etc.). Testes de comportamento ficam no CI.

## Interpretação da saída

- Exit 0: tudo válido, ou nenhum YAML configurado (imprime AVISO).
  No modo `ai` (padrão), sucesso imprime apenas `arquitetura ok`.
- Exit 1: `ERRO: Arquivos fora de qualquer regra de nomenclatura:` e/ou
  `ERRO: Violações de contrato/estrutura:` (linhas `- caminho [regra]: mensagem`),
  ou falha ao carregar config/ignore (em stderr).

## O que fazer ao corrigir violações

1. Leia o YAML da extensão do arquivo listado e identifique os sufixos/padrões exigidos.
2. Prefira **renomear** o arquivo para cumprir a regra (ex.: `foo.go` → `foo_service.go`)
   em vez de relaxar a regra.
3. Se um arquivo deve ser exceção legítima, adicione-o em `ignore` do YAML da linguagem
   (ou ao `sentinel.ignore` se for pasta/arquivo irrelevante global).
4. Só altere padrões em `names` se a convenção do time realmente mudou.
5. Após qualquer mudança, rode `sentinel` novamente e garanta exit 0.

## Estrutura do projeto (para contribuir no próprio Sentinel)

- `main.go`: entrypoint, flags, subcomandos `init` e `help`.
- `config.go`: carrega YAMLs por extensão, compila regex e `sentinel.ignore`.
- `matcher.go`: varredura com `filepath.WalkDir` e aplicação das regras.
- `init.go`: lógica do `init`.
- `validator.go`: parsing Tree-sitter, contratos, referências e validação estrutural.
- `matcher.go`: varredura, seleção por nome/caminho e regras de diretório.
- `plugins.go`: carregamento e execução de plugins externos (JSON stdin/stdout).
- `help.go`: texto de ajuda (`sentinel help`).
- `output.go`: renderização dos modos `ai` e `human`.
