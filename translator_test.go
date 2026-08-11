package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommandCodeStreamTranslation(t *testing.T) {
	decoder := newStreamDecoder(responseCommand, "zai-org/GLM-5")
	outputs, err := decoder.feed([]byte("{\"type\":\"text-delta\",\"text\":\"hello\"}\n{\"type\":\"finish-step\",\"usage\":{\"inputTokens\":3,\"outputTokens\":2,\"totalTokens\":5}}\n{\"type\":\"finish\",\"finishReason\":\"stop\"}\n"), true)
	if err != nil {
		t.Fatalf("feed() error = %v", err)
	}
	outputs = append(outputs, decoder.finish()...)
	joined := string(joinOutputs(outputs))
	if !strings.Contains(joined, `"content":"hello"`) || !strings.Contains(joined, `"finish_reason":"stop"`) {
		t.Fatalf("translated output = %s", joined)
	}
	if strings.Contains(joined, "data:") {
		t.Fatalf("executor payload must be raw JSON, got SSE framing: %s", joined)
	}
	if !strings.Contains(joined, `"prompt_tokens":3`) || !strings.Contains(joined, `"completion_tokens":2`) {
		t.Fatalf("translated usage = %s", joined)
	}
}

func TestOpenAIStreamTranslationStripsUpstreamSSEFraming(t *testing.T) {
	decoder := newStreamDecoder(responseOpenAI, "model-a")
	outputs, err := decoder.feed([]byte("event: message\ndata: {\"id\":\"x\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n"), true)
	if err != nil {
		t.Fatalf("feed() error = %v", err)
	}
	if len(outputs) != 1 || string(outputs[0]) != `{"id":"x","choices":[{"delta":{"content":"hi"}}]}` {
		t.Fatalf("translated outputs = %#v", outputs)
	}
}

func TestAnthropicJSONResponseTranslation(t *testing.T) {
	body := []byte(`{"id":"msg_1","model":"minimax-m3","role":"assistant","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":2}}`)
	result, _, err := anthropicJSONToOpenAI(body, "minimax-m3")
	if err != nil {
		t.Fatalf("anthropicJSONToOpenAI() error = %v", err)
	}
	var response map[string]any
	if err := json.Unmarshal(result, &response); err != nil {
		t.Fatalf("decode OpenAI response: %v", err)
	}
	choices, _ := response["choices"].([]any)
	message, _ := choices[0].(map[string]any)
	content, _ := message["message"].(map[string]any)
	if content["content"] != "hello" || message["finish_reason"] != "stop" {
		t.Fatalf("response = %#v", response)
	}
}

func TestAggregateOpenAISSEMergesToolCalls(t *testing.T) {
	outputs := [][]byte{
		[]byte("data: {\"id\":\"x\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{\\\"q\\\":\\\"\"}}]},\"finish_reason\":null}]}\n\n"),
		[]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"x\\\"}\"}}],\"finish_reason\":\"tool_calls\"}]}\n\n"),
	}
	result, _, err := aggregateOpenAISSE(outputs, "m")
	if err != nil {
		t.Fatalf("aggregateOpenAISSE() error = %v", err)
	}
	if !strings.Contains(string(result), "lookup") || !strings.Contains(string(result), "tool_calls") {
		t.Fatalf("aggregated = %s", result)
	}
}

func TestAggregateOpenAIRawJSONMergesChunks(t *testing.T) {
	outputs := [][]byte{
		[]byte(`{"id":"x","model":"m","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}`),
		[]byte(`{"choices":[{"index":0,"delta":{"content":" world"},"finish_reason":"stop"}]}`),
	}
	result, _, err := aggregateOpenAISSE(outputs, "m")
	if err != nil {
		t.Fatalf("aggregateOpenAISSE() error = %v", err)
	}
	if !strings.Contains(string(result), `"content":"hello world"`) {
		t.Fatalf("aggregated = %s", result)
	}
}

func TestNormalizeOpenAIStreamBodyForNonStreamingRequest(t *testing.T) {
	body := []byte("data: {\"id\":\"x\",\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	result, _, err := normalizeNonStreaming(responseOpenAI, body, "m")
	if err != nil {
		t.Fatalf("normalizeNonStreaming() error = %v", err)
	}
	if !strings.Contains(string(result), `"content":"hello"`) {
		t.Fatalf("normalized = %s", result)
	}
}

func joinOutputs(outputs [][]byte) []byte {
	var result []byte
	for _, output := range outputs {
		result = append(result, output...)
	}
	return result
}
