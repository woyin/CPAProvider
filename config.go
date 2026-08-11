package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

const (
	providerClinePass = "cline-pass"
	providerCommand   = "commandcode"
	providerOpenCode  = "opencode-go"
	comboPrefix       = "combo/"
	defaultMaxTokens  = 4096
	maxKeyBackoffSecs = 300
)

// pluginConfig is intentionally declarative. Credentials are held by the
// plugin because this single bundled executor owns the upstream API-key
// pools; no provider auth files or OAuth flow are required in v1.
type pluginConfig struct {
	Enabled     bool                   `yaml:"enabled"`
	ClinePass   providerConfig         `yaml:"clinepass"`
	CommandCode providerConfig         `yaml:"command_code"`
	OpenCodeGo  providerConfig         `yaml:"opencode_go"`
	Combos      map[string]comboConfig `yaml:"combos"`
}

type providerConfig struct {
	APIKeys []string `yaml:"api_keys"`
}

type comboConfig struct {
	Members []string    `yaml:"members"`
	Rules   []comboRule `yaml:"rules"`
}

type comboRule struct {
	When    capabilityWhen `yaml:"when"`
	Members []string       `yaml:"members"`
}

type capabilityWhen struct {
	Tools            bool  `yaml:"tools"`
	Vision           bool  `yaml:"vision"`
	Files            bool  `yaml:"files"`
	MinContextTokens int64 `yaml:"min_context_tokens"`
	MaxContextTokens int64 `yaml:"max_context_tokens"`
}

var currentConfig atomic.Value // stores validated pluginConfig

func defaultPluginConfig() pluginConfig {
	return pluginConfig{Enabled: true, Combos: map[string]comboConfig{}}
}

func configure(raw []byte) error {
	cfg := defaultPluginConfig()
	if len(raw) > 0 {
		var req struct {
			ConfigYAML []byte `json:"config_yaml"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return fmt.Errorf("decode plugin configuration request: %w", err)
		}
		if len(req.ConfigYAML) > 0 {
			if err := yaml.Unmarshal(req.ConfigYAML, &cfg); err != nil {
				return fmt.Errorf("decode plugin config YAML: %w", err)
			}
		}
	}
	if err := validateConfig(&cfg); err != nil {
		return err
	}
	currentConfig.Store(cfg)
	credentials.reset()
	return nil
}

func loadedConfig() pluginConfig {
	if raw := currentConfig.Load(); raw != nil {
		if cfg, ok := raw.(pluginConfig); ok {
			return cfg
		}
	}
	return defaultPluginConfig()
}

func validateConfig(cfg *pluginConfig) error {
	if cfg == nil {
		return fmt.Errorf("plugin config is nil")
	}
	if cfg.Combos == nil {
		cfg.Combos = map[string]comboConfig{}
	}
	normalizedCombos := make(map[string]comboConfig, len(cfg.Combos))
	for rawName, combo := range cfg.Combos {
		name := strings.TrimSpace(rawName)
		if name == "" || strings.ContainsAny(name, "/\t\r\n") {
			return fmt.Errorf("combos: invalid name %q", name)
		}
		if len(combo.Members) == 0 {
			return fmt.Errorf("combos.%s.members must contain at least one member", name)
		}
		members, err := normalizeMembers(combo.Members)
		if err != nil {
			return fmt.Errorf("combos.%s.members: %w", name, err)
		}
		combo.Members = members
		for i := range combo.Rules {
			if len(combo.Rules[i].Members) == 0 {
				return fmt.Errorf("combos.%s.rules[%d].members must contain at least one member", name, i)
			}
			when := combo.Rules[i].When
			if when.MinContextTokens < 0 || when.MaxContextTokens < 0 || (when.MinContextTokens > 0 && when.MaxContextTokens > 0 && when.MinContextTokens > when.MaxContextTokens) {
				return fmt.Errorf("combos.%s.rules[%d].when has an invalid context range", name, i)
			}
			members, err := normalizeMembers(combo.Rules[i].Members)
			if err != nil {
				return fmt.Errorf("combos.%s.rules[%d].members: %w", name, i, err)
			}
			combo.Rules[i].Members = members
		}
		if _, exists := normalizedCombos[name]; exists {
			return fmt.Errorf("combos: duplicate name %q", name)
		}
		normalizedCombos[name] = combo
		if name != strings.TrimSpace(strings.TrimPrefix(name, comboPrefix)) {
			// A config key is the unqualified name. Accepting combo/foo here would
			// create an ambiguous public model identifier.
			return fmt.Errorf("combos.%s must omit the %q prefix", name, comboPrefix)
		}
	}
	cfg.Combos = normalizedCombos
	trimKeys := func(keys []string) ([]string, error) {
		seen := make(map[string]struct{}, len(keys))
		out := make([]string, 0, len(keys))
		for _, key := range keys {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				return nil, fmt.Errorf("duplicate API key")
			}
			seen[key] = struct{}{}
			out = append(out, key)
		}
		return out, nil
	}
	var err error
	if cfg.ClinePass.APIKeys, err = trimKeys(cfg.ClinePass.APIKeys); err != nil {
		return fmt.Errorf("clinepass.api_keys: %w", err)
	}
	if cfg.CommandCode.APIKeys, err = trimKeys(cfg.CommandCode.APIKeys); err != nil {
		return fmt.Errorf("command_code.api_keys: %w", err)
	}
	if cfg.OpenCodeGo.APIKeys, err = trimKeys(cfg.OpenCodeGo.APIKeys); err != nil {
		return fmt.Errorf("opencode_go.api_keys: %w", err)
	}
	return nil
}

func normalizeMembers(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, member := range raw {
		member = strings.TrimSpace(member)
		if member == "" {
			return nil, fmt.Errorf("empty member")
		}
		provider, model, ok := splitMember(member)
		if !ok {
			return nil, fmt.Errorf("member %q must be provider/model", member)
		}
		if provider != providerClinePass && provider != providerCommand && provider != providerOpenCode {
			return nil, fmt.Errorf("unknown provider %q", provider)
		}
		if !catalogHasModel(provider, model) {
			return nil, fmt.Errorf("unknown model %q for provider %q", model, provider)
		}
		canonical := provider + "/" + model
		if _, ok := seen[canonical]; ok {
			return nil, fmt.Errorf("duplicate member %q", canonical)
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	return out, nil
}

func splitMember(member string) (provider, model string, ok bool) {
	idx := strings.IndexByte(member, '/')
	if idx <= 0 || idx == len(member)-1 {
		return "", "", false
	}
	provider = strings.ToLower(strings.TrimSpace(member[:idx]))
	model = strings.TrimSpace(member[idx+1:])
	return provider, model, model != ""
}

func comboForModel(cfg pluginConfig, model string) (comboConfig, bool) {
	name := strings.TrimPrefix(strings.TrimSpace(model), comboPrefix)
	combo, ok := cfg.Combos[name]
	return combo, ok && strings.HasPrefix(strings.TrimSpace(model), comboPrefix)
}

func (c comboConfig) candidates(body []byte) []string {
	for _, rule := range c.Rules {
		if rule.When.matches(body) {
			return append([]string(nil), rule.Members...)
		}
	}
	return append([]string(nil), c.Members...)
}

func (w capabilityWhen) matches(body []byte) bool {
	request := parseChatRequest(body)
	if w.Tools && len(request.Tools) == 0 {
		return false
	}
	capability := requestCapabilities(body)
	if w.Vision && !capability.Vision {
		return false
	}
	if w.Files && !capability.Files {
		return false
	}
	contextTokens := capability.ContextTokens
	if w.MinContextTokens > 0 && contextTokens < w.MinContextTokens {
		return false
	}
	if w.MaxContextTokens > 0 && contextTokens > w.MaxContextTokens {
		return false
	}
	return true
}

func allCatalogModels(cfg pluginConfig) []modelDefinition {
	models := make([]modelDefinition, 0, len(providerCatalog())+len(cfg.Combos))
	for _, provider := range providerCatalog() {
		models = append(models, provider.Models...)
	}
	comboNames := make([]string, 0, len(cfg.Combos))
	for name := range cfg.Combos {
		comboNames = append(comboNames, name)
	}
	sort.Strings(comboNames)
	for _, name := range comboNames {
		models = append(models, modelDefinition{ID: comboPrefix + name, Name: comboPrefix + name, Provider: "combo", ContextLength: 0, Tools: true})
	}
	return models
}
