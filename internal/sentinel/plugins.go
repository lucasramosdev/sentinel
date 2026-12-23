package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// PluginConfig é o conteúdo de .rules/plugins.yaml.
type PluginConfig struct {
	Plugins []Plugin `yaml:"plugins"`
}

// Plugin descreve um analisador externo que recebe arquivos em JSON (stdin)
// e devolve achados em JSON (stdout). O core não conhece regras de linguagem
// ou biblioteca: apenas normaliza os achados em Violation.
type Plugin struct {
	Name           string         `yaml:"name"`
	Command        []string       `yaml:"command"`
	Extensions     []string       `yaml:"extensions"`
	TimeoutSeconds int            `yaml:"timeoutSeconds"`
	Options        map[string]any `yaml:"options"`
}

type pluginRequest struct {
	Version int            `json:"version"`
	Root    string         `json:"root"`
	Files   []pluginFile   `json:"files"`
	Options map[string]any `json:"options,omitempty"`
}

type pluginFile struct {
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
}

type pluginResponse struct {
	Findings []pluginFinding `json:"findings"`
}

type pluginFinding struct {
	Path     string `json:"path"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
}

func loadPlugins(dir string) ([]Plugin, error) {
	var data []byte
	var path string
	for _, name := range []string{"plugins.yaml", "plugins.yml"} {
		candidate := filepath.Join(dir, name)
		b, err := os.ReadFile(candidate)
		if err == nil {
			data = b
			path = candidate
			break
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if path == "" {
		return nil, nil
	}

	var cfg PluginConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("erro em %s: %w", path, err)
	}

	seen := make(map[string]bool)
	for i := range cfg.Plugins {
		p := &cfg.Plugins[i]
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = fmt.Sprintf("plugin-%d", i+1)
		}
		if seen[p.Name] {
			return nil, fmt.Errorf("em %s: plugin duplicado %q", path, p.Name)
		}
		seen[p.Name] = true
		if len(p.Command) == 0 || strings.TrimSpace(p.Command[0]) == "" {
			return nil, fmt.Errorf("em %s: plugin %q sem command", path, p.Name)
		}
		if len(p.Extensions) == 0 {
			return nil, fmt.Errorf("em %s: plugin %q sem extensions", path, p.Name)
		}
		for j, ext := range p.Extensions {
			ext = strings.TrimSpace(ext)
			if ext == "" {
				return nil, fmt.Errorf("em %s: plugin %q tem extensão vazia", path, p.Name)
			}
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			p.Extensions[j] = strings.ToLower(ext)
		}
		if p.TimeoutSeconds <= 0 {
			p.TimeoutSeconds = 60
		}
	}
	return cfg.Plugins, nil
}

// runPlugins executa os plugins configurados em .rules/plugins.yaml e converte
// seus findings em Violations.
func runPlugins(root, configDir string, configsByExt map[string]LanguageConfig, ignorePatterns []string) ([]Violation, error) {
	plugins, err := loadPlugins(configDir)
	if err != nil {
		return nil, err
	}
	if len(plugins) == 0 {
		return nil, nil
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	// Coleta os arquivos respeitando sentinel.ignore e ignore por linguagem.
	var allFiles []pluginFile
	err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != absRoot && isIgnored(path, ignorePatterns) {
				return filepath.SkipDir
			}
			return nil
		}
		if isIgnored(path, ignorePatterns) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if cfg, exists := configsByExt[ext]; exists && isIgnored(path, cfg.Ignore) {
			return nil
		}
		rel, relErr := filepath.Rel(absRoot, path)
		if relErr != nil {
			rel = path
		}
		allFiles = append(allFiles, pluginFile{
			Path:         filepath.ToSlash(path),
			RelativePath: filepath.ToSlash(rel),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	var violations []Violation
	for _, plugin := range plugins {
		extSet := make(map[string]bool, len(plugin.Extensions))
		for _, ext := range plugin.Extensions {
			extSet[ext] = true
		}

		var files []pluginFile
		for _, f := range allFiles {
			if extSet[strings.ToLower(filepath.Ext(f.RelativePath))] {
				files = append(files, f)
			}
		}
		if len(files) == 0 {
			continue
		}

		findings, err := runPlugin(absRoot, plugin, files)
		if err != nil {
			return nil, err
		}
		for _, f := range findings {
			violations = append(violations, f)
		}
	}
	return violations, nil
}

func runPlugin(root string, plugin Plugin, files []pluginFile) ([]Violation, error) {
	req := pluginRequest{
		Version: 1,
		Root:    filepath.ToSlash(root),
		Files:   files,
		Options: plugin.Options,
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("plugin %s: %w", plugin.Name, err)
	}

	timeout := time.Duration(plugin.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, plugin.Command[0], plugin.Command[1:]...)
	cmd.Dir = root
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("plugin %s: timeout após %s", plugin.Name, timeout)
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, fmt.Errorf("plugin %s falhou: %w", plugin.Name, runErr)
		}
		return nil, fmt.Errorf("plugin %s falhou: %w: %s", plugin.Name, runErr, msg)
	}

	var resp pluginResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("plugin %s: saída JSON inválida: %w", plugin.Name, err)
	}

	var violations []Violation
	for i, f := range resp.Findings {
		path, err := normalizeFindingPath(root, f.Path)
		if err != nil {
			return nil, fmt.Errorf("plugin %s: finding %d: %w", plugin.Name, i, err)
		}
		if strings.TrimSpace(f.Message) == "" {
			return nil, fmt.Errorf("plugin %s: finding %d sem message", plugin.Name, i)
		}
		severity := strings.TrimSpace(f.Severity)
		if severity == "" {
			severity = "error"
		}
		if severity != "error" && severity != "warning" {
			return nil, fmt.Errorf("plugin %s: finding %d com severity inválida %q", plugin.Name, i, severity)
		}
		rule := strings.TrimSpace(f.Rule)
		if rule == "" {
			rule = plugin.Name
		}
		if f.Line < 0 {
			return nil, fmt.Errorf("plugin %s: finding %d com line inválida %d", plugin.Name, i, f.Line)
		}
		violations = append(violations, Violation{
			Path:     path,
			Rule:     rule,
			Severity: severity,
			Message:  f.Message,
			Line:     f.Line,
		})
	}
	return violations, nil
}

func normalizeFindingPath(root, p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("path vazio")
	}
	p = filepath.ToSlash(p)
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(root, filepath.FromSlash(p))
		if err != nil {
			return "", fmt.Errorf("path %q fora da raiz: %w", p, err)
		}
		p = filepath.ToSlash(rel)
	}
	p = strings.TrimPrefix(p, "./")
	if strings.HasPrefix(p, "../") || p == ".." {
		return "", fmt.Errorf("path %q fora da raiz", p)
	}
	return p, nil
}
