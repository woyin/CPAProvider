package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Tools           []any         `json:"tools"`
	Stream          bool          `json:"stream"`
	MaxTokens       int           `json:"max_tokens"`
	MaxOutputTokens int           `json:"max_output_tokens"`
	Temperature     *float64      `json:"temperature"`
	TopP            *float64      `json:"top_p"`
	ToolChoice      any           `json:"tool_choice"`
	ResponseFormat  any           `json:"response_format"`
}

type chatMessage struct {
	Role             string     `json:"role"`
	Content          any        `json:"content"`
	Name             string     `json:"name,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	ToolCalls        []toolCall `json:"tool_calls,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
}

type toolCall struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function,omitempty"`
}

func parseChatRequest(body []byte) chatRequest {
	var request chatRequest
	_ = json.Unmarshal(body, &request)
	return request
}

func estimateContextTokens(request chatRequest) int64 {
	if len(request.Messages) == 0 {
		return 0
	}
	var bytes int64
	for _, message := range request.Messages {
		encoded, _ := json.Marshal(message)
		bytes += int64(len(encoded))
	}
	for _, tool := range request.Tools {
		encoded, _ := json.Marshal(tool)
		bytes += int64(len(encoded))
	}
	// This is a routing estimate, deliberately conservative and deterministic;
	// providers perform their own authoritative token accounting upstream.
	return (bytes + 3) / 4
}

func requestCapabilities(body []byte) requestCapability {
	request := parseChatRequest(body)
	capability := requestCapability{Tools: len(request.Tools) > 0, ContextTokens: estimateContextTokens(request)}
	for _, message := range request.Messages {
		inspectContent(message.Content, &capability)
	}
	return capability
}

type requestCapability struct {
	Tools         bool
	Vision        bool
	Files         bool
	ContextTokens int64
}

func inspectContent(content any, capability *requestCapability) {
	switch value := content.(type) {
	case []any:
		for _, part := range value {
			inspectContent(part, capability)
		}
	case map[string]any:
		typeName, _ := value["type"].(string)
		typeName = strings.ToLower(typeName)
		switch {
		case strings.Contains(typeName, "image"):
			capability.Vision = true
		case strings.Contains(typeName, "file"), strings.Contains(typeName, "document"):
			capability.Files = true
		}
		for _, nested := range value {
			if nestedMap, ok := nested.(map[string]any); ok {
				inspectContent(nestedMap, capability)
			}
		}
	}
}

func validateOpenAIRequest(body []byte) (chatRequest, error) {
	request := parseChatRequest(body)
	if len(request.Messages) == 0 {
		return chatRequest{}, fmt.Errorf("messages must contain at least one message")
	}
	for i, message := range request.Messages {
		if strings.TrimSpace(message.Role) == "" {
			return chatRequest{}, fmt.Errorf("messages[%d].role is required", i)
		}
	}
	return request, nil
}

func cloneChatBody(body []byte, model string, stream bool) ([]byte, chatRequest, error) {
	request, err := validateOpenAIRequest(body)
	if err != nil {
		return nil, chatRequest{}, err
	}
	request.Model = model
	request.Stream = stream
	if request.MaxTokens == 0 && request.MaxOutputTokens == 0 {
		request.MaxTokens = defaultMaxTokens
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, chatRequest{}, fmt.Errorf("encode chat request: %w", err)
	}
	return encoded, request, nil
}
