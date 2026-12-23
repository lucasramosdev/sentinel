package sentinel

const helpText = `Sentinel - validador de convenções de nomenclatura de arquivos

USO:
  sentinel [flags]              Valida os arquivos do projeto
  sentinel init [flags]         Cria .rules/, sentinel.ignore e templates das extensões
  sentinel help                 Mostra esta ajuda

FLAGS (validação):
  --root, -r string    Diretório raiz a validar (padrão: ".")
  --config string      Diretório com os YAMLs de regras (padrão: ".rules")
  --output, -o string  Modo de visualização: "ai" (padrão) ou "human".
                       "ai": saída estruturada/estável, ideal para agentes de IA e logs.
                       "human": agrupada por arquivo, resumida e colorida em terminal
                                (respeita NO_COLOR; sem cor quando a saída é redirecionada).
  --fail-on string     Quando o comando falha (exit 1): "error" (padrão) ou "warning".
                       Por padrão warnings são impressos mas não alteram o exit code.

FLAGS (init):
  --root, -r string    Diretório onde a estrutura será criada (padrão: ".")
  --ext, -e string     Extensões separadas por vírgula (ex: "go,java" ou ".go,.java").
                       Cria .rules/<ext>.yaml (template) para cada uma. Se omitida,
                       nenhum YAML é criado.

COMO AS REGRAS FUNCIONAM:
  1. Cada arquivo <ext>.yaml em -config define as regras para arquivos .<ext>.
     Ex: .rules/go.yaml -> arquivos .go; .rules/java.yaml -> arquivos .java.
  2. O YAML tem as chaves:
       ignore:    lista de nomes/padrões (glob) ignorados apenas naquela linguagem.
       names:     mapa nome-da-regra -> regex aplicada ao NOME do arquivo
                  (valor vazio = placeholder, ignorado).
       paths:     mapa nome-da-regra -> lista de globs de caminho relativo
                  (suporta **, *, ?; padrão terminado em "/" vira "/**").
       exclude:   exclusões por regra (opcional). Padrões sem "/" testam o NOME
                  do arquivo; com "/" testam o CAMINHO relativo. A regra excluída
                  deixa de casar com o arquivo (pode casar com outra regra).
       structure: regras estruturais por nome de regra (opcional).
       directories: regras de diretório (opcional), independentes de extensão:
                  paths (globs relativos), require (arquivos exigidos) e
                  when.has (condição: só aplica se houver algum arquivo que case).
     Um arquivo casa com uma regra se casar pelo nome (names) OU pelo caminho
     (paths). Assim, todos os .go em internal/dtos/** podem receber a regra
     "dtos" independentemente do nome do arquivo.
  3. Um arquivo com extensão configurada é válido se casar com PELO MENOS UM
     regex em names. Caso contrário, é reportado como violação.
     A chave de cada regra (ex: services) identifica o contrato em "structure".
  4. Extensões sem YAML correspondente são ignoradas (não validadas).
  5. sentinel.ignore na raiz (-root) aplica ignores globais no estilo .gitignore
     (padrões comparados contra o caminho completo e contra cada segmento).
     Pastas ignoradas são puladas com filepath.SkipDir.
  6. Sufixos de extensão: aceita .yaml e .yml; o nome base vira a extensão alvo.

REGRAS ESTRUTURAIS (FASE 2) - chave "structure" no YAML:
  Estrutura opcional, chaveada pelo nome da regra em "names" ou "paths".
  Campos do mesmo contrato são combinados com AND, exceto anyOf (OR).
    paths:                globs de caminho relativo permitidos (suporta **, *, ?)
    annotations:          todos os regex devem casar com algum comentário/anotação
                          (em Go comentários; em Java/TS annotations/decorators)
    forbidAnnotations:    erro se algum comentário/anotação casar com algum regex
    annotationsAny:       pelo menos um regex deve casar com algum comentário/anotação
    annotationsText:      regex aplicados ao texto de TODOS os comentários/anotações
                          concatenados em ordem de fonte, separados por "\n"
    forbidImports:        regex de imports proibidos (comparados ao caminho do import)
    forbidReferences:     regex de referências proibidas (apenas .go; identifiers e
                          selectors completos, ex: http.StatusConflict)
    requireReferences:    todas as regex devem existir nas referências (AND; .go)
    requireReferencesAny: pelo menos um regex deve existir nas referências (OR; .go)
    forbidText:           erro se algum regex casar com o conteúdo bruto do arquivo
    requireText:          todos os regex precisam casar com o conteúdo bruto
    requireTextAny:       pelo menos um regex precisa casar com o conteúdo bruto
    typeName:             regex que todo tipo declarado no arquivo deve cumprir
                          (classes/interfaces/enums/records em Java/TS; structs/types em Go)
    when:                 condição para aplicar o contrato (AND entre blocos):
                            annotationsAny / referencesAny / importsAny / sourceAny
                          Cada bloco *Any passa se algum regex casar; se a condição
                          for falsa, o contrato inteiro é ignorado para o arquivo.
    anyOf:                lista de alternativas (mesmos campos de contrato, com
                          "name" opcional). Passa se ao menos uma alternativa não
                          gerar violações. Se todas falharem, emite uma única
                          violação no contrato pai. Recursivo.
    severity:             "error" (padrão) ou "warning"; propaga para violações do
                          contrato e de suas alternativas anyOf.
  Linguagens com parsing via Tree-sitter: .go, .java, .ts, .tsx.
  Regras de texto (forbidText/requireText/requireTextAny) e when.sourceAny valem
  para qualquer extensão; regras de referências valem apenas para .go.

REGRAS DE DIRETÓRIO - chave "directories" no YAML:
  Valida diretórios como unidade, independentemente de arquivos individuais:
    paths:    globs de caminho relativo de diretórios
    when.has: (opcional) lista de globs de arquivo; a regra só se aplica se o
              diretório contiver ao menos um arquivo que case com algum deles.
              Evita listas manuais e falsos positivos em diretórios auxiliares
              (ex.: files/storage sem entity.go).
    require:  arquivos (nomes exatos ou globs) que todo diretório aplicável deve conter
  Exemplo:
    directories:
      subentidade:
        paths: ["internal/domain/*/*"]
        when:
          has: ["entity.go", "*_entity.go"]
        require: ["repository.go", "service.go"]

EXEMPLO DE .rules/java.yaml:
  names:
    services: "^[A-Z][a-zA-Z0-9]+Service\\.java$"
  paths:
    dtos: ["**/dto/**"]
  structure:
    services:
      paths: ["**/service/**"]
      annotations: ["@Service"]
      typeName: "^[A-Z][a-zA-Z0-9]+Service$"
      forbidImports: ["\\.controller\\.", "\\.infra\\."]
      forbidReferences: ["http\\.StatusConflict"]

EXEMPLO DE sentinel.ignore:
  .git
  vendor
  target
  build
  node_modules

EXEMPLOS:
  sentinel init
  sentinel init --ext go,java
  sentinel init -r ./svc -e .go,.ts
  sentinel
  sentinel --root ./servico-pagamentos --config ../padroes/.rules
  sentinel -r ./servico-pagamentos -o human
  sentinel init -r ./svc -e go,java

PLUGINS EXTERNOS (.rules/plugins.yaml):
  Permite análises específicas de linguagem/biblioteca (ex.: TypeScript/React)
  sem embutir regras no core. Cada plugin recebe JSON via stdin e devolve JSON
  via stdout.
    plugins:
      - name: typescript-react
        command: ["node", "scripts/react-plugin.mjs"]
        extensions: [".ts", ".tsx"]
        timeoutSeconds: 60
        options: { ... }         # repassado ao plugin
  Request (stdin):
    {"version":1,"root":"/abs/root","files":[{"path":"...","relativePath":"..."}],"options":{...}}
  Response (stdout):
    {"findings":[{"path":"src/pages/X.tsx","rule":"react/regra","severity":"warning","message":"...","line":10}]}
  O core normaliza os findings em violações e aplica --output/--fail-on/exit code.
  Plugins respeitam sentinel.ignore e ignore por linguagem; extensões são filtradas.

SAÍDA:
  Exit code 0: todos os arquivos seguem as regras (ou nenhuma regra configurada).
               No modo ai a saída de sucesso é apenas "arquitetura ok"; no modo
               human é "✓ Nenhuma violação encontrada."
  Exit code 1: existem arquivos fora das regras ou violações de contrato/estrutura
               (listados em stdout) ou erro de configuração/varredura (em stderr).
  Cada violação estrutural é impressa como:
     - <caminho>[:linha] [<regra>] [<severity>]: <mensagem>
  Violações de diretório usam o caminho relativo do diretório com "/" no final.

PARA AGENTES DE IA:
  - Leia AGENTS.md na raiz do projeto para o guia completo de uso e correção de
    violações antes de alterar arquivos ou regras.
`
