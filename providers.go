package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

type preparedRequest struct {
	URL          string
	Headers      http.Header
	Body         []byte
	StreamFormat responseFormat
}

type responseFormat string

const (
	responseOpenAI    responseFormat = "openai"
	responseCommand   responseFormat = "commandcode"
	responseAnthropic responseFormat = "anthropic"
)

func prepareProviderRequest(member string, body []byte, stream bool) (preparedRequest, error) {
	provider, model, ok := splitMember(member)
	if !ok {
		return preparedRequest{}, fmt.Errorf("invalid member %q", member)
	}
	request, err := validateOpenAIRequest(body)
	if err != nil {
		return preparedRequest{}, err
	}
	switch provider {
	case providerClinePass:
		payload, err := json.Marshal(requestWithModel(request, model, stream))
		if err != nil {
			return preparedRequest{}, fmt.Errorf("encode ClinePass request: %w", err)
		}
		return preparedRequest{
			URL: "https://api.cline.bot/api/v1/chat/completions",
			Headers: http.Header{
				"Authorization": []string{"Bearer "}, // filled by executeCandidate
				"Content-Type":  []string{"application/json"},
				"HTTP-Referer":  []string{"https://cline.bot"},
				"X-Title":       []string{"Cline"},
			},
			Body: payload, StreamFormat: responseOpenAI,
		}, nil
	case providerCommand:
		payload, err := commandCodeRequest(model, request, stream)
		if err != nil {
			return preparedRequest{}, err
		}
		return preparedRequest{
			URL: "https://api.commandcode.ai/alpha/generate",
			Headers: http.Header{
				"Authorization":          []string{"Bearer "}, // filled by executeCandidate
				"Content-Type":           []string{"application/json"},
				"Accept":                 []string{"text/event-stream"},
				"x-command-code-version": []string{"0.25.7"},
				"x-cli-environment":      []string{"cli"},
				"x-session-id":           []string{randomID()},
			},
			Body: payload, StreamFormat: responseCommand,
		}, nil
	case providerOpenCode:
		messagesFormat := openCodeMessagesModel(model)
		if messagesFormat {
			payload, err := openCodeAnthropicRequest(model, request, stream)
			if err != nil {
				return preparedRequest{}, err
			}
			return preparedRequest{
				URL: "https://opencode.ai/zen/go/v1/messages",
				Headers: http.Header{
					"x-api-key":         []string{""}, // filled by executeCandidate
					"anthropic-version": []string{"2023-06-01"},
					"Content-Type":      []string{"application/json"},
					"Accept":            []string{"text/event-stream"},
				},
				Body: payload, StreamFormat: responseAnthropic,
			}, nil
		}
		payload, err := json.Marshal(requestWithReasoning(requestWithModel(request, model, stream), providerOpenCode, model))
		if err != nil {
			return preparedRequest{}, fmt.Errorf("encode OpenCode Go request: %w", err)
		}
		return preparedRequest{
			URL: "https://opencode.ai/zen/go/v1/chat/completions",
			Headers: http.Header{
				"Authorization": []string{"Bearer "}, // filled by executeCandidate
				"Content-Type":  []string{"application/json"},
				"Accept":        []string{"text/event-stream"},
			},
			Body: payload, StreamFormat: responseOpenAI,
		}, nil
	default:
		return preparedRequest{}, fmt.Errorf("unsupported provider %q", provider)
	}
}

func requestWithModel(request chatRequest, model string, stream bool) chatRequest {
	request.Model = model
	request.Stream = stream
	if request.MaxTokens == 0 && request.MaxOutputTokens == 0 {
		request.MaxTokens = defaultMaxTokens
	}
	return request
}

func commandCodeRequest(model string, request chatRequest, stream bool) ([]byte, error) {
	params := map[string]any{
		"model":       model,
		"messages":    commandCodeMessages(request.Messages),
		"stream":      true,
		"max_tokens":  chooseMaxTokens(request),
		"temperature": chooseTemperature(request),
	}
	if system := commandCodeSystem(request.Messages); system != "" {
		params["system"] = system
	}
	if len(request.Tools) > 0 {
		params["tools"] = commandCodeTools(request.Tools)
	}
	if request.TopP != nil {
		params["top_p"] = *request.TopP
	}
	workingDir, err := os.Getwd()
	if err != nil || strings.TrimSpace(workingDir) == "" {
		workingDir = "."
	}
	return json.Marshal(map[string]any{
		"threadId": randomID(),
		"memory":   "",
		"config": map[string]any{
			"workingDir":    workingDir,
			"date":          time.Now().UTC().Format("2006-01-02"),
			"environment":   runtime.GOOS,
			"structure":     []string{},
			"isGitRepo":     false,
			"currentBranch": "",
			"mainBranch":    "",
			"gitStatus":     "",
			"recentCommits": []string{},
		},
		"params": params,
	})
}

func commandCodeSystem(messages []chatMessage) string {
	parts := make([]string, 0)
	for _, message := range messages {
		if message.Role == "system" {
			if text := flattenContent(message.Content); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

func commandCodeMessages(messages []chatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		if message.Role == "system" {
			continue
		}
		content := []map[string]any{}
		if message.Role == "tool" {
			content = append(content, map[string]any{
				"type": "tool-result", "toolCallId": message.ToolCallID, "toolName": message.Name,
				"output": map[string]any{"type": "text", "value": flattenContent(message.Content)},
			})
		} else {
			if text := flattenContent(message.Content); text != "" {
				content = append(content, map[string]any{"type": "text", "text": text})
			}
			if message.Role == "assistant" {
				for _, call := range message.ToolCalls {
					var input any = map[string]any{}
					if call.Function.Arguments != "" {
						_ = json.Unmarshal([]byte(call.Function.Arguments), &input)
					}
					content = append(content, map[string]any{"type": "tool-call", "toolCallId": call.ID, "toolName": call.Function.Name, "input": input})
				}
			}
		}
		if len(content) == 0 {
			content = append(content, map[string]any{"type": "text", "text": ""})
		}
		out = append(out, map[string]any{"role": message.Role, "content": content})
	}
	return out
}

func commandCodeTools(tools []any) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, raw := range tools {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		fn, _ := item["function"].(map[string]any)
		if fn == nil {
			fn = item
		}
		out = append(out, map[string]any{
			"name": fn["name"], "description": fn["description"],
			"input_schema": firstNonNil(fn["parameters"], fn["input_schema"], map[string]any{"type": "object"}),
		})
	}
	return out
}

func openCodeMessagesModel(model string) bool {
	switch strings.ToLower(model) {
	case "minimax-m3", "minimax-m2.7", "minimax-m2.5", "qwen3.7-max", "qwen3.7-plus", "qwen3.6-plus":
		return true
	default:
		return false
	}
}

func openCodeAnthropicRequest(model string, request chatRequest, stream bool) ([]byte, error) {
	messages := make([]map[string]any, 0, len(request.Messages))
	systemParts := make([]string, 0)
	for _, message := range request.Messages {
		if message.Role == "system" {
			if text := flattenContent(message.Content); text != "" {
				systemParts = append(systemParts, text)
			}
			continue
		}
		role := message.Role
		if role == "tool" {
			role = "user"
		}
		blocks := []map[string]any{}
		if text := flattenContent(message.Content); text != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": text})
		}
		for _, call := range message.ToolCalls {
			input := map[string]any{}
			_ = json.Unmarshal([]byte(call.Function.Arguments), &input)
			blocks = append(blocks, map[string]any{"type": "tool_use", "id": call.ID, "name": call.Function.Name, "input": input})
		}
		if message.Role == "tool" {
			blocks = []map[string]any{{"type": "tool_result", "tool_use_id": message.ToolCallID, "content": flattenContent(message.Content)}}
		}
		if len(blocks) == 0 {
			blocks = append(blocks, map[string]any{"type": "text", "text": ""})
		}
		messages = append(messages, map[string]any{"role": role, "content": blocks})
	}
	payload := map[string]any{
		"model": model, "messages": messages, "max_tokens": chooseMaxTokens(request), "stream": stream,
	}
	if len(systemParts) > 0 {
		payload["system"] = strings.Join(systemParts, "\n\n")
	}
	if len(request.Tools) > 0 {
		payload["tools"] = anthropicTools(request.Tools)
	}
	if request.Temperature != nil {
		payload["temperature"] = *request.Temperature
	}
	return json.Marshal(payload)
}

func anthropicTools(tools []any) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, raw := range tools {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		fn, _ := item["function"].(map[string]any)
		if fn == nil {
			fn = item
		}
		out = append(out, map[string]any{"name": fn["name"], "description": fn["description"], "input_schema": firstNonNil(fn["parameters"], fn["input_schema"], map[string]any{"type": "object"})})
	}
	return out
}

func requestWithReasoning(request chatRequest, provider, model string) chatRequest {
	if provider != providerOpenCode || !needsReasoningInjection(model) {
		return request
	}
	for i := range request.Messages {
		message := &request.Messages[i]
		if message.Role != "assistant" {
			continue
		}
		if len(message.ToolCalls) > 0 || strings.Contains(strings.ToLower(model), "deepseek") {
			// The OpenCode gateway requires a non-empty echoed reasoning field on
			// some model families. Preserve an explicit client value when present.
			if strings.TrimSpace(message.ReasoningContent) == "" {
				message.ReasoningContent = " "
			}
		}
	}
	return request
}

func needsReasoningInjection(model string) bool {
	model = strings.ToLower(model)
	return strings.HasPrefix(model, "kimi-") || strings.Contains(model, "deepseek")
}

func flattenContent(content any) string {
	switch value := content.(type) {
	case nil:
		return ""
	case string:
		return value
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			parts = append(parts, flattenContent(item))
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	case map[string]any:
		if text, ok := value["text"].(string); ok {
			return text
		}
		if text, ok := value["value"].(string); ok {
			return text
		}
		return ""
	default:
		return fmt.Sprint(value)
	}
}

func firstNonNil(values ...any) any {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func chooseMaxTokens(request chatRequest) int {
	if request.MaxTokens > 0 {
		return request.MaxTokens
	}
	if request.MaxOutputTokens > 0 {
		return request.MaxOutputTokens
	}
	return defaultMaxTokens
}

func chooseTemperature(request chatRequest) float64 {
	if request.Temperature != nil {
		return *request.Temperature
	}
	return 0.3
}

func randomID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("session-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw[:])
}
