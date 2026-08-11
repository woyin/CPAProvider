package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginapi"
)

type executionError struct {
	Status    int
	Retryable bool
	Message   string
}

func (e *executionError) Error() string {
	if e == nil {
		return ""
	}
	if e.Status > 0 {
		return fmt.Sprintf("upstream status %d: %s", e.Status, e.Message)
	}
	return e.Message
}

type attemptResult struct {
	Body    []byte
	Headers http.Header
	Status  int
}

func execute(raw []byte) ([]byte, error) {
	var req rpcExecutorRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	body := requestBody(req.ExecutorRequest)
	if len(body) == 0 {
		return errorEnvelope("executor_error", "request body is empty"), nil
	}
	result, err := executeWithFallback(ctx, req, body)
	if err != nil {
		return executionErrorEnvelope(err), nil
	}
	return okEnvelope(pluginapi.ExecutorResponse{Payload: result.Body, Headers: result.Headers})
}

func executionErrorEnvelope(err error) []byte {
	if err == nil {
		return errorEnvelope("executor_error", "unknown executor error")
	}
	item := &envelopeError{Code: "executor_error", Message: err.Error()}
	var typed *executionError
	if errors.As(err, &typed) && typed != nil {
		item.HTTPStatus = typed.Status
		item.Retryable = typed.Retryable
	}
	raw, marshalErr := json.Marshal(envelope{OK: false, Error: item})
	if marshalErr != nil {
		return errorEnvelope("executor_error", err.Error())
	}
	return raw
}

func executeWithFallback(ctx context.Context, req rpcExecutorRequest, body []byte) (attemptResult, error) {
	cfg := loadedConfig()
	if !cfg.Enabled {
		return attemptResult{}, fmt.Errorf("plugin is disabled")
	}
	candidates, err := candidatesForRequest(cfg, req.Model, body)
	if err != nil {
		return attemptResult{}, err
	}
	if len(candidates) == 0 {
		return attemptResult{}, fmt.Errorf("no eligible Combo member for %q", req.Model)
	}
	var lastErr error
	for _, candidate := range candidates {
		if !candidateSupports(candidate, body) {
			lastErr = fmt.Errorf("member %s does not support requested capabilities", candidate)
			continue
		}
		provider, _, _ := splitMember(candidate)
		keys := keysForProvider(cfg, provider)
		ordered := credentials.ordered(provider, keys, time.Now())
		if len(ordered) == 0 {
			wait := credentials.allQuarantined(provider, keys, time.Now())
			if wait > 0 {
				lastErr = fmt.Errorf("all keys for %s are temporarily quarantined", provider)
			} else {
				lastErr = fmt.Errorf("no API keys configured for %s", provider)
			}
			continue
		}
		allRetryable := true
		for _, key := range ordered {
			attempt, attemptErr := executeCandidate(ctx, req, candidate, key, body)
			if attemptErr == nil {
				credentials.success(provider, key)
				return attempt, nil
			}
			lastErr = attemptErr
			var typed *executionError
			if !errors.As(attemptErr, &typed) || !typed.Retryable {
				allRetryable = false
				break
			}
			credentials.quarantine(provider, key, typed.Status, time.Now())
			if ctx.Err() != nil {
				return attemptResult{}, ctx.Err()
			}
		}
		if !allRetryable {
			return attemptResult{}, lastErr
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("all Combo members failed")
	}
	return attemptResult{}, lastErr
}

func candidatesForRequest(cfg pluginConfig, model string, body []byte) ([]string, error) {
	model = strings.TrimSpace(model)
	if combo, ok := comboForModel(cfg, model); ok {
		return combo.candidates(body), nil
	}
	if _, ok := modelByID(model); !ok {
		return nil, fmt.Errorf("unknown model %q", model)
	}
	return []string{model}, nil
}

func candidateSupports(member string, body []byte) bool {
	definition, ok := modelByID(member)
	if !ok {
		return false
	}
	capability := requestCapabilities(body)
	if capability.Tools && !definition.Tools {
		return false
	}
	if capability.Vision && !definition.Vision {
		return false
	}
	if capability.Files && !definition.Files {
		return false
	}
	if definition.ContextLength > 0 && capability.ContextTokens > definition.ContextLength {
		return false
	}
	return true
}

func executeCandidate(ctx context.Context, req rpcExecutorRequest, member, key string, body []byte) (attemptResult, error) {
	prepared, err := prepareProviderRequest(member, body, false)
	if err != nil {
		return attemptResult{}, &executionError{Message: err.Error()}
	}
	applyCredential(prepared.Headers, member, key)
	responseRaw, err := callHostContext(ctx, pluginabi.MethodHostHTTPDo, hostHTTPRequest{
		HostCallbackID: req.HostCallbackID,
		Method:         http.MethodPost,
		URL:            prepared.URL,
		Headers:        prepared.Headers,
		Body:           prepared.Body,
	})
	if err != nil {
		return attemptResult{}, &executionError{Retryable: retryableTransportError(err), Message: err.Error()}
	}
	var response hostHTTPResponse
	if err := json.Unmarshal(responseRaw, &response); err != nil {
		return attemptResult{}, &executionError{Retryable: true, Message: fmt.Sprintf("decode upstream response: %v", err)}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return attemptResult{}, classifyHTTPError(response.StatusCode, response.Body)
	}
	bodyOut, headers, err := normalizeNonStreaming(prepared.StreamFormat, response.Body, member)
	if err != nil {
		return attemptResult{}, &executionError{Message: err.Error()}
	}
	return attemptResult{Body: bodyOut, Headers: headers, Status: response.StatusCode}, nil
}

func applyCredential(headers http.Header, member, key string) {
	provider, _, _ := splitMember(member)
	switch provider {
	case providerOpenCode:
		if openCodeMessagesModel(strings.TrimPrefix(member, provider+"/")) {
			headers.Set("x-api-key", key)
			headers.Del("Authorization")
		} else {
			headers.Set("Authorization", "Bearer "+key)
			headers.Del("x-api-key")
		}
	case providerClinePass, providerCommand:
		headers.Set("Authorization", "Bearer "+key)
	}
}

func classifyHTTPError(status int, body []byte) *executionError {
	message := strings.TrimSpace(string(body))
	if len(message) > 512 {
		message = message[:512]
	}
	if message == "" {
		message = http.StatusText(status)
	}
	retryable := status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests || status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
	return &executionError{Status: status, Retryable: retryable, Message: message}
}

func executeStream(raw []byte) ([]byte, error) {
	var req rpcExecutorRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.StreamID) == "" {
		return errorEnvelope("executor_error", "stream_id is required"), nil
	}
	go func() {
		ctx := context.Background()
		if err := executeStreamWithFallback(ctx, req); err != nil {
			closePluginStream(req.StreamID, err.Error())
			return
		}
		closePluginStream(req.StreamID, "")
	}()
	return okEnvelope(map[string]any{"headers": http.Header{"Content-Type": []string{"text/event-stream"}}})
}

func executeStreamWithFallback(ctx context.Context, req rpcExecutorRequest) error {
	cfg := loadedConfig()
	body := requestBody(req.ExecutorRequest)
	candidates, err := candidatesForRequest(cfg, req.Model, body)
	if err != nil {
		return err
	}
	var lastErr error
	for _, candidate := range candidates {
		if !candidateSupports(candidate, body) {
			lastErr = fmt.Errorf("member %s does not support requested capabilities", candidate)
			continue
		}
		provider, _, _ := splitMember(candidate)
		keys := credentials.ordered(provider, keysForProvider(cfg, provider), time.Now())
		if len(keys) == 0 {
			lastErr = fmt.Errorf("no usable API keys for %s", provider)
			continue
		}
		for _, key := range keys {
			emitted, attemptErr := streamCandidate(ctx, req, candidate, key)
			if attemptErr == nil {
				credentials.success(provider, key)
				return nil
			}
			lastErr = attemptErr
			var typed *executionError
			if !errors.As(attemptErr, &typed) || !typed.Retryable || emitted {
				return attemptErr
			}
			credentials.quarantine(provider, key, typed.Status, time.Now())
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("all stream candidates failed")
	}
	return lastErr
}

func streamCandidate(ctx context.Context, req rpcExecutorRequest, member, key string) (bool, error) {
	prepared, err := prepareProviderRequest(member, requestBody(req.ExecutorRequest), true)
	if err != nil {
		return false, &executionError{Message: err.Error()}
	}
	applyCredential(prepared.Headers, member, key)
	responseRaw, err := callHostContext(ctx, pluginabi.MethodHostHTTPDoStream, hostHTTPRequest{
		HostCallbackID: req.HostCallbackID,
		Method:         http.MethodPost,
		URL:            prepared.URL,
		Headers:        prepared.Headers,
		Body:           prepared.Body,
	})
	if err != nil {
		return false, &executionError{Retryable: retryableTransportError(err), Message: err.Error()}
	}
	var response hostHTTPStreamResponse
	if err := json.Unmarshal(responseRaw, &response); err != nil {
		return false, &executionError{Retryable: true, Message: fmt.Sprintf("decode upstream stream: %v", err)}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = closeHostHTTPStream(response.StreamID)
		return false, classifyHTTPError(response.StatusCode, nil)
	}
	if response.StreamID == "" {
		return false, &executionError{Retryable: true, Message: "upstream stream has no stream_id"}
	}
	defer func() { _ = closeHostHTTPStream(response.StreamID) }()
	decoder := newStreamDecoder(prepared.StreamFormat, member)
	emitted := false
	for {
		chunkRaw, err := callHostContext(ctx, pluginabi.MethodHostHTTPStreamRead, hostHTTPStreamReadRequest{StreamID: response.StreamID})
		if err != nil {
			return emitted, &executionError{Retryable: !emitted && retryableTransportError(err), Message: err.Error()}
		}
		var chunk hostHTTPStreamReadResponse
		if err := json.Unmarshal(chunkRaw, &chunk); err != nil {
			return emitted, &executionError{Retryable: !emitted, Message: err.Error()}
		}
		if chunk.Error != "" {
			return emitted, &executionError{Retryable: !emitted, Message: chunk.Error}
		}
		outputs, err := decoder.feed(chunk.Payload, chunk.Done)
		if err != nil {
			return emitted, &executionError{Retryable: !emitted, Message: err.Error()}
		}
		for _, output := range outputs {
			if len(output) == 0 || isDoneSSE(output) {
				continue
			}
			emitted = true
			if err := emitPluginStreamChunk(req.StreamID, output); err != nil {
				return emitted, &executionError{Message: err.Error()}
			}
		}
		if chunk.Done {
			for _, output := range decoder.finish() {
				if len(output) == 0 || isDoneSSE(output) {
					continue
				}
				emitted = true
				if err := emitPluginStreamChunk(req.StreamID, output); err != nil {
					return emitted, &executionError{Message: err.Error()}
				}
			}
			return emitted, nil
		}
	}
}

func retryableTransportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	message := strings.ToLower(err.Error())
	return !strings.Contains(message, "context canceled") && !strings.Contains(message, "deadline exceeded")
}

func isDoneSSE(payload []byte) bool {
	return strings.TrimSpace(string(payload)) == "data: [DONE]\n\n" || strings.TrimSpace(string(payload)) == "data: [DONE]"
}

func closePluginStream(streamID, message string) {
	if strings.TrimSpace(streamID) == "" {
		return
	}
	_, _ = callHostContext(context.Background(), pluginabi.MethodHostStreamClose, hostStreamCloseRequest{StreamID: streamID, Error: strings.TrimSpace(message)})
}

func emitPluginStreamChunk(streamID string, payload []byte) error {
	if strings.TrimSpace(streamID) == "" {
		return fmt.Errorf("plugin stream id is required")
	}
	_, err := callHostContext(context.Background(), pluginabi.MethodHostStreamEmit, hostStreamEmitRequest{StreamID: streamID, Payload: payload})
	return err
}

func closeHostHTTPStream(streamID string) error {
	if strings.TrimSpace(streamID) == "" {
		return nil
	}
	_, err := callHostContext(context.Background(), pluginabi.MethodHostHTTPStreamClose, hostHTTPStreamCloseRequest{StreamID: streamID})
	return err
}
