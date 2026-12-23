package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Contract define regras estruturais aplicadas aos arquivos que casam com uma
// regra de nomenclatura (chave em "names").
type Contract struct {
	Annotations      []string `yaml:"annotations"`
	ForbidImports    []string `yaml:"forbidImports"`
	ForbidReferences []string `yaml:"forbidReferences"`
	TypeName         string   `yaml:"typeName"`
	Paths            []string `yaml:"paths"`

	annotationRes      []*regexp.Regexp
	forbidImportRes    []*regexp.Regexp
	forbidReferenceRes []*regexp.Regexp
	typeNameRe         *regexp.Regexp
	pathRes            []*regexp.Regexp
}

// DirectoryRule valida diretórios como unidade: todo diretório cujo caminho
// relativo casar com Paths deve conter os arquivos exigidos em Require.
type DirectoryRule struct {
	Paths   []string            `yaml:"paths"`
	Require []string            `yaml:"require"`
	When    *DirectoryCondition `yaml:"when"`

	pathRes []*regexp.Regexp
}

// DirectoryCondition restringe quando uma regra de diretório se aplica.
// Com Has preenchido, a regra só vale se o diretório contiver ao menos um
// arquivo (não-diretório) que case com algum dos globs.
type DirectoryCondition struct {
	Has []string `yaml:"has"`
}

type ruleExclusion struct {
	re        *regexp.Regexp
	matchPath bool
}

type LanguageConfig struct {
	Ignore      []string                 `yaml:"ignore"`
	Names       map[string]string        `yaml:"names"`
	Paths       map[string][]string      `yaml:"paths"`
	Structure   map[string]Contract      `yaml:"structure"`
	Directories map[string]DirectoryRule `yaml:"directories"`
	Exclude     map[string][]string      `yaml:"exclude"`
	compiled    map[string]*regexp.Regexp
	// pathRules guarda, por regra, os globs de caminho compilados (seletores).
	pathRules map[string][]*regexp.Regexp
	// excludeRules guarda, por regra, exclusões compiladas (nome ou caminho).
	excludeRules map[string][]ruleExclusion
}

func loadConfigs(dir string) (map[string]LanguageConfig, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	configsByExt := make(map[string]LanguageConfig)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := filepath.Ext(entry.Name())
		if ext != ".yaml" && ext != ".yml" {
			continue
		}

		targetExt := "." + strings.TrimSuffix(entry.Name(), ext)

		fullPath := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, err
		}

		var cfg LanguageConfig
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("erro em %s: %w", entry.Name(), err)
		}

		cfg.compiled = make(map[string]*regexp.Regexp, len(cfg.Names))
		for ruleName, pattern := range cfg.Names {
			if strings.TrimSpace(pattern) == "" {
				// Placeholder vazio (ex.: template do init): não valida nada.
				continue
			}
			re, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("regex inválido em %s (%s): %w", entry.Name(), ruleName, err)
			}
			cfg.compiled[ruleName] = re
		}

		cfg.pathRules = make(map[string][]*regexp.Regexp, len(cfg.Paths))
		for ruleName, patterns := range cfg.Paths {
			for _, pattern := range patterns {
				re, err := compilePathGlob(pattern)
				if err != nil {
					return nil, fmt.Errorf("em %s (paths.%s): %w", entry.Name(), ruleName, err)
				}
				cfg.pathRules[ruleName] = append(cfg.pathRules[ruleName], re)
			}
		}

		for ruleName, contract := range cfg.Structure {
			_, inNames := cfg.Names[ruleName]
			_, inPaths := cfg.Paths[ruleName]
			if !inNames && !inPaths {
				return nil, fmt.Errorf("em %s: structure.%s não corresponde a nenhuma regra em names ou paths", entry.Name(), ruleName)
			}
			if err := contract.compile(); err != nil {
				return nil, fmt.Errorf("em %s (structure.%s): %w", entry.Name(), ruleName, err)
			}
			cfg.Structure[ruleName] = contract
		}

		cfg.excludeRules = make(map[string][]ruleExclusion, len(cfg.Exclude))
		for ruleName, patterns := range cfg.Exclude {
			_, inNames := cfg.Names[ruleName]
			_, inPaths := cfg.Paths[ruleName]
			if !inNames && !inPaths {
				return nil, fmt.Errorf("em %s: exclude.%s não corresponde a nenhuma regra em names ou paths", entry.Name(), ruleName)
			}
			for _, pattern := range patterns {
				p := strings.TrimSpace(pattern)
				if p == "" {
					continue
				}
				re, err := compilePathGlob(p)
				if err != nil {
					return nil, fmt.Errorf("em %s (exclude.%s): %w", entry.Name(), ruleName, err)
				}
				cfg.excludeRules[ruleName] = append(cfg.excludeRules[ruleName], ruleExclusion{
					re:        re,
					matchPath: strings.Contains(p, "/"),
				})
			}
		}

		for ruleName, rule := range cfg.Directories {
			rule.pathRes = nil
			for _, pattern := range rule.Paths {
				re, err := compilePathGlob(pattern)
				if err != nil {
					return nil, fmt.Errorf("em %s (directories.%s): %w", entry.Name(), ruleName, err)
				}
				rule.pathRes = append(rule.pathRes, re)
			}
			cfg.Directories[ruleName] = rule
		}

		configsByExt[targetExt] = cfg
	}

	return configsByExt, nil
}

func (c *Contract) compile() error {
	c.annotationRes = nil
	for _, p := range c.Annotations {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("annotations inválido %q: %w", p, err)
		}
		c.annotationRes = append(c.annotationRes, re)
	}

	c.forbidImportRes = nil
	for _, p := range c.ForbidImports {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("forbidImports inválido %q: %w", p, err)
		}
		c.forbidImportRes = append(c.forbidImportRes, re)
	}

	c.forbidReferenceRes = nil
	for _, p := range c.ForbidReferences {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("forbidReferences inválido %q: %w", p, err)
		}
		c.forbidReferenceRes = append(c.forbidReferenceRes, re)
	}

	c.typeNameRe = nil
	if c.TypeName != "" {
		re, err := regexp.Compile(c.TypeName)
		if err != nil {
			return fmt.Errorf("typeName inválido %q: %w", c.TypeName, err)
		}
		c.typeNameRe = re
	}

	c.pathRes = nil
	for _, p := range c.Paths {
		re, err := compilePathGlob(p)
		if err != nil {
			return fmt.Errorf("paths inválido %q: %w", p, err)
		}
		c.pathRes = append(c.pathRes, re)
	}
	return nil
}

// compilePathGlob converte um glob de caminho relativo em regex, com suporte a:
//   - *  : qualquer sequência dentro de um segmento
//   - ?  : um caractere dentro de um segmento
//   - ** : qualquer número de segmentos (inclusive zero)
//   - padrão terminado em "/" equivale a "/**"
func compilePathGlob(pattern string) (*regexp.Regexp, error) {
	p := strings.TrimSpace(filepath.ToSlash(pattern))
	if p == "" {
		return nil, fmt.Errorf("padrão vazio")
	}
	if strings.HasSuffix(p, "/") {
		p += "**"
	}

	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i += 2
		case p[i] == '*':
			b.WriteString("[^/]*")
			i++
		case p[i] == '?':
			b.WriteString("[^/]")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(string(p[i])))
			i++
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

func loadIgnorePatterns(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var patterns []string
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		patterns = append(patterns, trimmed)
	}

	return patterns, nil
}

func (c LanguageConfig) hasRules() bool {
	return len(c.compiled) > 0 || len(c.pathRules) > 0
}

func (c LanguageConfig) matchesAny(filename, relPath string) bool {
	return len(c.matchingRules(filename, relPath)) > 0
}

func (c LanguageConfig) isRuleExcluded(ruleName, filename, relPath string) bool {
	for _, ex := range c.excludeRules[ruleName] {
		target := filename
		if ex.matchPath {
			target = relPath
		}
		if ex.re.MatchString(target) {
			return true
		}
	}
	return false
}

// matchingRules retorna, em ordem alfabética, os nomes das regras que casam com
// o arquivo, seja pelo nome (names) ou pelo caminho relativo (paths).
func (c LanguageConfig) matchingRules(filename, relPath string) []string {
	seen := make(map[string]bool)
	var names []string
	add := func(ruleName string) {
		if !seen[ruleName] {
			seen[ruleName] = true
			names = append(names, ruleName)
		}
	}
	for ruleName, re := range c.compiled {
		if re.MatchString(filename) && !c.isRuleExcluded(ruleName, filename, relPath) {
			add(ruleName)
		}
	}
	for ruleName, res := range c.pathRules {
		if c.isRuleExcluded(ruleName, filename, relPath) {
			continue
		}
		for _, re := range res {
			if re.MatchString(relPath) {
				add(ruleName)
				break
			}
		}
	}
	sort.Strings(names)
	return names
}
