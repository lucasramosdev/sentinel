package sentinel

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func validateFiles(root string, configsByExt map[string]LanguageConfig, ignorePatterns []string) ([]string, []Violation) {
	var orphanedFiles []string
	var violations []Violation

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if path != root && isIgnored(path, ignorePatterns) {
				return filepath.SkipDir
			}
			violations = append(violations, validateDirectory(root, path, configsByExt)...)
			return nil
		}

		if isIgnored(path, ignorePatterns) {
			return nil
		}

		cfg, exists := configsByExt[filepath.Ext(d.Name())]
		if !exists || !cfg.hasRules() {
			return nil
		}

		if isIgnored(path, cfg.Ignore) {
			return nil
		}

		relPath, relErr := filepath.Rel(root, path)
		if relErr != nil {
			relPath = path
		}
		relPath = filepath.ToSlash(relPath)

		if !cfg.matchesAny(d.Name(), relPath) {
			orphanedFiles = append(orphanedFiles, path)
			return nil
		}

		if len(cfg.Structure) > 0 {
			violations = append(violations, validateStructure(root, path, d.Name(), cfg)...)
		}

		return nil
	})

	if err != nil {
		return append(orphanedFiles, "Erro na varredura: "+err.Error()), violations
	}

	return orphanedFiles, violations
}

// validateDirectory aplica as regras de "directories" de todos os YAMLs ao diretório.
func validateDirectory(root, dirPath string, configsByExt map[string]LanguageConfig) []Violation {
	relDir, err := filepath.Rel(root, dirPath)
	if err != nil {
		relDir = dirPath
	}
	relDir = filepath.ToSlash(relDir)
	if relDir == "" {
		relDir = "."
	}

	exts := make([]string, 0, len(configsByExt))
	for ext := range configsByExt {
		exts = append(exts, ext)
	}
	sort.Strings(exts)

	var violations []Violation
	for _, ext := range exts {
		cfg := configsByExt[ext]
		if len(cfg.Directories) == 0 {
			continue
		}
		ruleNames := make([]string, 0, len(cfg.Directories))
		for name := range cfg.Directories {
			ruleNames = append(ruleNames, name)
		}
		sort.Strings(ruleNames)

		var entries []os.DirEntry
		loaded := false

		for _, ruleName := range ruleNames {
			rule := cfg.Directories[ruleName]
			matched := false
			for _, re := range rule.pathRes {
				if re.MatchString(relDir) {
					matched = true
					break
				}
			}
			if !matched || len(rule.Require) == 0 {
				continue
			}
			if !loaded {
				entries, err = os.ReadDir(dirPath)
				if err != nil {
					continue
				}
				loaded = true
			}
			if !directoryMatchesWhen(rule.When, entries) {
				continue
			}
			for _, req := range rule.Require {
				found := false
				for _, entry := range entries {
					if entry.IsDir() {
						continue
					}
					if ok, _ := filepath.Match(req, entry.Name()); ok {
						found = true
						break
					}
				}
				if !found {
					violations = append(violations, Violation{
						Path:    relDir + "/",
						Rule:    ruleName,
						Message: fmt.Sprintf("diretório exige arquivo ausente: %s", req),
					})
				}
			}
		}
	}
	return violations
}

func directoryMatchesWhen(cond *DirectoryCondition, entries []os.DirEntry) bool {
	if cond == nil || len(cond.Has) == 0 {
		return true
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, pattern := range cond.Has {
			if ok, _ := filepath.Match(pattern, entry.Name()); ok {
				return true
			}
		}
	}
	return false
}

func isIgnored(path string, patterns []string) bool {
	normalized := filepath.ToSlash(path)
	parts := strings.Split(normalized, "/")

	for _, pattern := range patterns {
		if matched, _ := filepath.Match(pattern, normalized); matched {
			return true
		}
		for _, part := range parts {
			if matched, _ := filepath.Match(pattern, part); matched {
				return true
			}
		}
	}

	return false
}
