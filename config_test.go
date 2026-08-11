package main

import (
	"encoding/json"
	"testing"
)

func TestValidateConfigAcceptsPinnedCommandCodeModelIDs(t *testing.T) {
	cfg := pluginConfig{
		Enabled:     true,
		CommandCode: providerConfig{APIKeys: []string{"user_test"}},
		Combos: map[string]comboConfig{
			"coding": {Members: []string{
				"commandcode/deepseek/deepseek-v4-pro",
				"cline-pass/glm-5.2",
			}},
		},
	}
	if err := validateConfig(&cfg); err != nil {
		t.Fatalf("validateConfig() error = %v", err)
	}
	if got := cfg.Combos["coding"].Members[0]; got != "commandcode/deepseek/deepseek-v4-pro" {
		t.Fatalf("member = %q", got)
	}
}

func TestValidateConfigCanonicalizesMemberWhitespace(t *testing.T) {
	cfg := pluginConfig{Enabled: true, Combos: map[string]comboConfig{
		"coding": {Members: []string{" commandcode / deepseek/deepseek-v4-pro "}},
	}}
	if err := validateConfig(&cfg); err != nil {
		t.Fatalf("validateConfig() error = %v", err)
	}
	if got := cfg.Combos["coding"].Members[0]; got != "commandcode/deepseek/deepseek-v4-pro" {
		t.Fatalf("canonical member = %q", got)
	}
}

func TestValidateConfigRejectsNestedComboAndUnknownModel(t *testing.T) {
	for name, member := range map[string]string{
		"nested":  "combo/other",
		"unknown": "cline-pass/not-a-model",
	} {
		t.Run(name, func(t *testing.T) {
			cfg := pluginConfig{Enabled: true, Combos: map[string]comboConfig{"coding": {Members: []string{member}}}}
			if err := validateConfig(&cfg); err == nil {
				t.Fatalf("validateConfig() accepted %q", member)
			}
		})
	}
}

func TestConfigureIsAtomicOnInvalidReplacement(t *testing.T) {
	valid := pluginConfig{Enabled: true, CommandCode: providerConfig{APIKeys: []string{"user_test"}}, Combos: map[string]comboConfig{}}
	currentConfig.Store(valid)
	invalidYAML := []byte("enabled: true\ncombos:\n  broken:\n    members: [cline-pass/not-a-model]\n")
	raw, _ := json.Marshal(struct {
		ConfigYAML []byte `json:"config_yaml"`
	}{invalidYAML})
	if err := configure(raw); err == nil {
		t.Fatal("configure() accepted invalid replacement")
	}
	if got := loadedConfig().CommandCode.APIKeys; len(got) != 1 || got[0] != "user_test" {
		t.Fatalf("config was replaced after failure: %#v", got)
	}
}

func TestComboRulesMatchCapabilitiesInOrder(t *testing.T) {
	cfg := comboConfig{
		Members: []string{"cline-pass/glm-5.2"},
		Rules: []comboRule{
			{When: capabilityWhen{Vision: true}, Members: []string{"opencode-go/glm-5.2"}},
			{When: capabilityWhen{Tools: true}, Members: []string{"commandcode/zai-org/GLM-5"}},
		},
	}
	body := []byte(`{"model":"combo/coding","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"f"}}]}`)
	if got := cfg.candidates(body); len(got) != 1 || got[0] != "commandcode/zai-org/GLM-5" {
		t.Fatalf("tools rule = %#v", got)
	}
	visionBody := []byte(`{"model":"combo/coding","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.invalid/a.png"}}]}]}`)
	if got := cfg.candidates(visionBody); len(got) != 1 || got[0] != "opencode-go/glm-5.2" {
		t.Fatalf("vision rule = %#v", got)
	}
}
