package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginapi"
)

func TestPluginRegistrationAndModelRoute(t *testing.T) {
	cfg := pluginConfig{
		Enabled:     true,
		ClinePass:   providerConfig{APIKeys: []string{"cline_test"}},
		CommandCode: providerConfig{APIKeys: []string{"user_test"}},
		Combos: map[string]comboConfig{
			"coding": {Members: []string{"commandcode/zai-org/GLM-5", "cline-pass/glm-5.2"}},
		},
	}
	if err := validateConfig(&cfg); err != nil {
		t.Fatalf("validateConfig() error = %v", err)
	}
	currentConfig.Store(cfg)
	raw, err := handleMethod("model.register", nil)
	if err != nil {
		t.Fatalf("model.register error = %v", err)
	}
	var registrationEnvelope envelope
	if err := json.Unmarshal(raw, &registrationEnvelope); err != nil {
		t.Fatalf("decode registration envelope: %v", err)
	}
	var registrationResponse struct {
		Provider string           `json:"Provider"`
		Models   []map[string]any `json:"Models"`
	}
	if err := json.Unmarshal(registrationEnvelope.Result, &registrationResponse); err != nil {
		t.Fatalf("decode registration response: %v", err)
	}
	if registrationResponse.Provider != pluginIdentifier || len(registrationResponse.Models) == 0 {
		t.Fatalf("registration response = %#v", registrationResponse)
	}

	routeRaw, err := routeModel(mustJSON(t, map[string]any{
		"RequestedModel": "combo/coding",
		"SourceFormat":   "chat-completions",
	}))
	if err != nil {
		t.Fatalf("routeModel error = %v", err)
	}
	var routeEnvelope envelope
	if err := json.Unmarshal(routeRaw, &routeEnvelope); err != nil {
		t.Fatalf("decode route envelope: %v", err)
	}
	var route pluginRouteResponse
	if err := json.Unmarshal(routeEnvelope.Result, &route); err != nil {
		t.Fatalf("decode route response: %v", err)
	}
	if !route.Handled || route.TargetKind != "self" || route.Target != pluginIdentifier {
		t.Fatalf("route = %#v", route)
	}
}

func TestCountTokensReturnsExecutorPayload(t *testing.T) {
	raw, err := countTokens(mustJSON(t, map[string]any{
		"original_request": []byte(`{"messages":[{"role":"user","content":"hello"}]}`),
	}))
	if err != nil {
		t.Fatalf("countTokens() error = %v", err)
	}
	var outer envelope
	if err := json.Unmarshal(raw, &outer); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	var response pluginapi.ExecutorResponse
	if err := json.Unmarshal(outer.Result, &response); err != nil {
		t.Fatalf("decode executor response: %v", err)
	}
	if string(response.Payload) == "" || !strings.Contains(string(response.Payload), "total_tokens") {
		t.Fatalf("response payload = %q", response.Payload)
	}
}

func TestPluginRegistrationLeavesHostEnabledControlToCPA(t *testing.T) {
	for _, field := range pluginRegistration().Metadata.ConfigFields {
		if field.Name == "enabled" || field.Name == "priority" {
			t.Fatalf("host-owned field %q must not be declared by the plugin", field.Name)
		}
	}
}

func TestModelRouterDeclinesUnsupportedFormats(t *testing.T) {
	currentConfig.Store(pluginConfig{Enabled: true, Combos: map[string]comboConfig{
		"coding": {Members: []string{"cline-pass/glm-5.2"}},
	}})
	raw, err := routeModel(mustJSON(t, map[string]any{
		"RequestedModel": "combo/coding",
		"SourceFormat":   "responses",
	}))
	if err != nil {
		t.Fatalf("routeModel error = %v", err)
	}
	var outer envelope
	if err := json.Unmarshal(raw, &outer); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	var route pluginRouteResponse
	if err := json.Unmarshal(outer.Result, &route); err != nil {
		t.Fatalf("decode route response: %v", err)
	}
	if route.Handled {
		t.Fatalf("unsupported responses format was handled: %#v", route)
	}
}

type pluginRouteResponse struct {
	Handled    bool   `json:"Handled"`
	TargetKind string `json:"TargetKind"`
	Target     string `json:"Target"`
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal test JSON: %v", err)
	}
	return raw
}
