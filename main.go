package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "help" || os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Print(helpText)
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "init" {
		initCmd := flag.NewFlagSet("init", flag.ExitOnError)
		root := initCmd.String("root", ".", "diretório raiz onde os arquivos serão criados")
		initCmd.StringVar(root, "r", ".", "alias para --root")
		exts := initCmd.String("ext", "", "extensões a criar em .rules/ (ex: go,java ou .go,.java)")
		initCmd.StringVar(exts, "e", "", "alias para --ext")
		initCmd.Parse(os.Args[2:])

		if err := runInit(*root, parseExtensions(*exts)); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		return
	}

	root := flag.String("root", ".", "diretório raiz do projeto a validar")
	flag.StringVar(root, "r", ".", "alias para --root")
	configDir := flag.String("config", ".rules", "diretório com os arquivos YAML de regras")
	outputMode := flag.String("output", "ai", "modo de visualização: ai (padrão) ou human")
	flag.StringVar(outputMode, "o", "ai", "alias para --output")
	failOn := flag.String("fail-on", "error", "quando falhar: error (padrão) ou warning")
	flag.Parse()

	if *outputMode != "ai" && *outputMode != "human" {
		fmt.Fprintf(os.Stderr, "Valor inválido para --output: %q (use \"ai\" ou \"human\")\n", *outputMode)
		os.Exit(1)
	}
	if *failOn != "error" && *failOn != "warning" {
		fmt.Fprintf(os.Stderr, "Valor inválido para --fail-on: %q (use \"error\" ou \"warning\")\n", *failOn)
		os.Exit(1)
	}

	configsByExt, err := loadConfigs(*configDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao carregar configurações em %s: %v\n", *configDir, err)
		os.Exit(1)
	}

	if len(configsByExt) == 0 {
		plugins, perr := loadPlugins(*configDir)
		if perr != nil {
			fmt.Fprintf(os.Stderr, "Erro ao carregar plugins em %s: %v\n", *configDir, perr)
			os.Exit(1)
		}
		if len(plugins) == 0 {
			fmt.Println("AVISO: Nenhuma regra de nomenclatura configurada.")
			return
		}
	}

	ignorePath := filepath.Join(*root, "sentinel.ignore")
	ignorePatterns, err := loadIgnorePatterns(ignorePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao carregar %s: %v\n", ignorePath, err)
		os.Exit(1)
	}

	orphanedFiles, violations := validateFiles(*root, configsByExt, ignorePatterns)

	pluginViolations, err := runPlugins(*root, *configDir, configsByExt, ignorePatterns)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao executar plugins: %v\n", err)
		os.Exit(1)
	}
	violations = append(violations, pluginViolations...)

	printResult(*outputMode, orphanedFiles, violations)

	if shouldFail(*failOn, orphanedFiles, violations) {
		os.Exit(1)
	}
}

// shouldFail define o exit code conforme --fail-on ("error" ou "warning").
func shouldFail(failOn string, orphans []string, violations []Violation) bool {
	if len(orphans) > 0 {
		return true
	}
	for _, v := range violations {
		if failOn == "warning" || v.effectiveSeverity() == "error" {
			return true
		}
	}
	return false
}
