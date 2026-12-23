package sentinel

import (
	"fmt"
	"os"
	"strings"
)

const (
	ansiReset  = "\033[0m"
	ansiRed    = "\033[31;1m"
	ansiYellow = "\033[33m"
	ansiCyan   = "\033[36m"
	ansiDim    = "\033[2m"
	ansiGreen  = "\033[32;1m"
)

func colorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

type painter struct {
	on bool
}

func (p painter) paint(code, s string) string {
	if !p.on {
		return s
	}
	return code + s + ansiReset
}

// printResult imprime o resultado conforme o modo de visualização ("ai" ou "human").
func printResult(mode string, orphans []string, violations []Violation) {
	if mode == "human" {
		printHuman(orphans, violations)
		return
	}
	printAI(orphans, violations)
}

// printAI mantém a saída estruturada e estável, otimizada para agentes de IA.
func printAI(orphans []string, violations []Violation) {
	if len(orphans) > 0 {
		fmt.Println("ERRO: Arquivos fora de qualquer regra de nomenclatura:")
		for _, f := range orphans {
			fmt.Printf(" - %s\n", f)
		}
	}

	if len(violations) > 0 {
		fmt.Println("ERRO: Violações de contrato/estrutura:")
		for _, v := range violations {
			loc := v.Path
			if v.Line > 0 {
				loc = fmt.Sprintf("%s:%d", v.Path, v.Line)
			}
			fmt.Printf(" - %s [%s] [%s]: %s\n", loc, v.Rule, v.effectiveSeverity(), v.Message)
		}
	}

	if len(orphans) == 0 && len(violations) == 0 {
		fmt.Println("arquitetura ok")
	}
}

// printHuman imprime uma visão agrupada por arquivo, com cores quando em terminal.
func printHuman(orphans []string, violations []Violation) {
	p := painter{on: colorEnabled()}

	if len(orphans) == 0 && len(violations) == 0 {
		fmt.Printf("%s Nenhuma violação encontrada.\n", p.paint(ansiGreen, "✓"))
		return
	}

	filesWithViolations := make(map[string]bool)
	for _, f := range orphans {
		filesWithViolations[f] = true
	}
	for _, v := range violations {
		filesWithViolations[v.Path] = true
	}
	total := len(orphans) + len(violations)
	errorCount := len(orphans)
	warningCount := 0
	for _, v := range violations {
		if v.effectiveSeverity() == "warning" {
			warningCount++
		} else {
			errorCount++
		}
	}

	headerColor := ansiRed
	headerSymbol := "✗"
	if errorCount == 0 {
		headerColor = ansiYellow
		headerSymbol = "⚠"
	}
	fmt.Printf("%s Sentinel encontrou %d violação(ões) (%d error, %d warning) em %d arquivo(s).\n\n",
		p.paint(headerColor, headerSymbol), total, errorCount, warningCount, len(filesWithViolations))

	if len(orphans) > 0 {
		fmt.Printf("%s (%d)\n", p.paint(ansiYellow, "Arquivos fora de regra"), len(orphans))
		for _, f := range orphans {
			fmt.Printf("  %s\n", p.paint(ansiCyan, f))
		}
		fmt.Println()
	}

	if len(violations) > 0 {
		// Agrupa por arquivo preservando a ordem de aparição.
		var order []string
		byFile := make(map[string][]Violation)
		for _, v := range violations {
			if _, seen := byFile[v.Path]; !seen {
				order = append(order, v.Path)
			}
			byFile[v.Path] = append(byFile[v.Path], v)
		}

		fmt.Printf("%s (%d)\n", p.paint(ansiYellow, "Violações de contrato/estrutura"), len(violations))
		for i, path := range order {
			if i > 0 {
				fmt.Println()
			}
			fmt.Printf("  %s\n", p.paint(ansiCyan, path))
			for _, v := range byFile[path] {
				lines := humanViolationLines(v)
				sev := v.effectiveSeverity()
				symbol := "✗"
				color := ansiRed
				if sev == "warning" {
					symbol = "⚠"
					color = ansiYellow
				}
				lineLabel := ""
				if v.Line > 0 {
					lineLabel = fmt.Sprintf(": %d", v.Line)
				}
				fmt.Printf("    %s %s %s %s%s\n", p.paint(color, symbol),
					p.paint(ansiDim, "["+v.Rule+"]"),
					p.paint(color, "["+sev+"]"), lines[0], lineLabel)
				for _, extra := range lines[1:] {
					fmt.Printf("      %s\n", p.paint(ansiDim, extra))
				}
			}
		}
	}
}

// humanViolationLines retorna a mensagem principal e linhas auxiliares legíveis.
func humanViolationLines(v Violation) []string {
	msg := v.Message
	const prefix = `caminho "`
	const mid = `" não permitido (esperado casar com: `
	if strings.HasPrefix(msg, prefix) {
		if idx := strings.Index(msg, mid); idx != -1 {
			rest := strings.TrimSuffix(msg[idx+len(mid):], ")")
			patterns := strings.Split(rest, ", ")
			lines := []string{"caminho não permitido"}
			for _, pat := range patterns {
				lines = append(lines, "esperado: "+pat)
			}
			return lines
		}
	}
	return []string{msg}
}
