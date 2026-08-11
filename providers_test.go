package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPrepareCommandCodeRequestUsesAPIKeyTransportShape(t *testing.T) {
	body := []byte(`{"model":"ignored","messages":[{"role":"system","content":"be concise"},{"role":"user","content":"hello"}],"tools":[{"type":"function","function":{"name":"lookup","description":"find","parameters":{"type":"object"}}}]}`)
	prepared, err := prepareProviderRequest("commandcode/zai-org/GLM-5", body, true)
	if err != nil {
		t.Fatalf("prepareProviderRequest() error = %v", err)
	}
	if prepared.URL != "https://api.commandcode.ai/alpha/generate" || prepared.StreamFormat != responseCommand {
		t.Fatalf("prepared request = %#v", prepared)
	}
	var payload map[string]any
	if err := json.Unmarshal(prepared.Body, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload["threadId"] == "" || payload["memory"] != "" {
		t.Fatalf("session fields = %#v", payload)
	}
	params, _ := payload["params"].(map[string]any)
	if params["model"] != "zai-org/GLM-5" || params["system"] != "be concise" {
		t.Fatalf("params = %#v", params)
	}
	applyCredential(prepared.Headers, "commandcode/zai-org/GLM-5", "user_test")
	if got := prepared.Headers.Get("Authorization"); got != "Bearer user_test" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestPrepareOpenCodeGoMessagesModelUsesAnthropicEndpoint(t *testing.T) {
	body := []byte(`{"model":"minimax-m3","messages":[{"role":"user","content":"hello"}],"stream":true}`)
	prepared, err := prepareProviderRequest("opencode-go/minimax-m3", body, true)
	if err != nil {
		t.Fatalf("prepareProviderRequest() error = %v", err)
	}
	if !strings.HasSuffix(prepared.URL, "/messages") || prepared.StreamFormat != responseAnthropic {
		t.Fatalf("prepared = %#v", prepared)
	}
	applyCredential(prepared.Headers, "opencode-go/minimax-m3", "oc_test")
	if prepared.Headers.Get("x-api-key") != "oc_test" || prepared.Headers.Get("Authorization") != "" {
		t.Fatalf("headers = %#v", prepared.Headers)
	}
}

func TestClassifyHTTPErrorPolicy(t *testing.T) {
	cases := []struct {
		status    int
		retryable bool
	}{
		{http.StatusUnauthorized, true}, {http.StatusForbidden, true}, {http.StatusTooManyRequests, true},
		{http.StatusBadRequest, false}, {http.StatusUnprocessableEntity, false}, {http.StatusInternalServerError, false},
	}
	for _, tc := range cases {
		if got := classifyHTTPError(tc.status, nil).Retryable; got != tc.retryable {
			t.Errorf("status %d Retryable = %v, want %v", tc.status, got, tc.retryable)
		}
	}
}
