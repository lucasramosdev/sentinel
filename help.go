package main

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
  Estrutura opcional, chaveada pelo nome da regra em "names":
    paths:          globs de caminho relativo permitidos (suporta **, *, ?)
    annotations:      regex de anotações/decorators exigidos (ex: "@Service");
                      em Go, comentários servem como marcadores (ex: "// @Handler")
    forbidImports:    regex de imports proibidos (comparados ao caminho do import)
    forbidReferences: regex de referências/símbolos proibidos (apenas .go).
                      Captura identifiers e selectors completos, então
                      "http\\.StatusConflict" não bloqueia "http.DetectContentType"
    typeName:         regex que todo tipo declarado no arquivo deve cumprir
                      (classes/interfaces/enums/records em Java/TS; structs/types em Go)
  Linguagens com parsing via Tree-sitter: .go, .java, .ts, .tsx.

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

SAÍDA:
  Exit code 0: todos os arquivos seguem as regras (ou nenhuma regra configurada).
               No modo ai a saída de sucesso é apenas "arquitetura ok"; no modo
               human é "✓ Nenhuma violação encontrada."
  Exit code 1: existem arquivos fora das regras ou violações de contrato/estrutura
               (listados em stdout) ou erro de configuração/varredura (em stderr).
  Cada violação estrutural é impressa como:
     - <caminho> [<regra>]: <mensagem>
  Violações de diretório usam o caminho relativo do diretório com "/" no final.

PARA AGENTES DE IA:
  - Leia AGENTS.md na raiz do projeto para o guia completo de uso e correção de
    violações antes de alterar arquivos ou regras.
`
