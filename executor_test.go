package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginapi"
)

func TestExecuteWithFallbackTriesNextKeyBeforeNextModel(t *testing.T) {
	credentials.reset()
	cfg := pluginConfig{Enabled: true, ClinePass: providerConfig{APIKeys: []string{"key_a", "key_b"}}, Combos: map[string]comboConfig{}}
	currentConfig.Store(cfg)
	previous := invokeHost
	defer func() { invokeHost = previous }()
	seen := make([]string, 0, 2)
	invokeHost = func(method string, payload any) (json.RawMessage, error) {
		if method != "host.http.do" {
			return nil, nil
		}
		req := payload.(hostHTTPRequest)
		seen = append(seen, req.Headers.Get("Authorization"))
		status := http.StatusOK
		if len(seen) == 1 {
			status = http.StatusUnauthorized
		}
		response, _ := json.Marshal(hostHTTPResponse{StatusCode: status, Headers: http.Header{"Content-Type": []string{"application/json"}}, Body: []byte(`{"id":"ok"}`)})
		return response, nil
	}
	req := rpcExecutorRequest{ExecutorRequest: pluginapi.ExecutorRequest{
		Model:           "cline-pass/glm-5.2",
		OriginalRequest: []byte(`{"messages":[{"role":"user","content":"hello"}]}`),
	}}
	result, err := executeWithFallback(context.Background(), req, req.OriginalRequest)
	if err != nil {
		t.Fatalf("executeWithFallback() error = %v", err)
	}
	if len(seen) != 2 || seen[0] != "Bearer key_a" || seen[1] != "Bearer key_b" {
		t.Fatalf("keys tried = %#v", seen)
	}
	if string(result.Body) != `{"id":"ok"}` {
		t.Fatalf("result body = %s", result.Body)
	}
}

func TestStreamCandidateEmitsRawJSONBeforeHostStreamClose(t *testing.T) {
	previous := invokeHost
	defer func() { invokeHost = previous }()
	var emitted [][]byte
	var methods []string
	invokeHost = func(method string, payload any) (json.RawMessage, error) {
		methods = append(methods, method)
		switch method {
		case "host.http.do_stream":
			return json.Marshal(hostHTTPStreamResponse{StatusCode: http.StatusOK, StreamID: "upstream-1"})
		case "host.http.stream_read":
			return json.Marshal(hostHTTPStreamReadResponse{Payload: []byte("data: {\"id\":\"x\",\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n"), Done: true})
		case "host.http.stream_close":
			return json.RawMessage(`{}`), nil
		case "host.stream.emit":
			req := payload.(hostStreamEmitRequest)
			emitted = append(emitted, append([]byte(nil), req.Payload...))
			return json.RawMessage(`{}`), nil
		default:
			return nil, nil
		}
	}
	req := rpcExecutorRequest{ExecutorRequest: pluginapi.ExecutorRequest{
		Model:           "cline-pass/glm-5.2",
		OriginalRequest: []byte(`{"messages":[{"role":"user","content":"hello"}],"stream":true}`),
	}, StreamID: "client-1"}
	emittedBeforeClose, err := streamCandidate(context.Background(), req, req.Model, "key")
	if err != nil {
		t.Fatalf("streamCandidate() error = %v", err)
	}
	if !emittedBeforeClose || len(emitted) != 1 || strings.HasPrefix(string(emitted[0]), "data:") {
		t.Fatalf("emitted = %#v, emittedBeforeClose = %v", emitted, emittedBeforeClose)
	}
	if len(methods) < 3 || methods[len(methods)-1] != "host.http.stream_close" {
		t.Fatalf("host methods = %#v", methods)
	}
}
