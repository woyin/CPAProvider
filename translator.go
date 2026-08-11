package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type streamDecoder struct {
	format responseFormat
	model  string
	buffer string
	state  translatorState
}

type translatorState struct {
	ID             string
	Created        int64
	Model          string
	ChunkIndex     int
	ToolIndex      int
	ToolIndexByID  map[string]int
	ToolNames      map[string]string
	FinishReason   string
	Usage          map[string]any
	SeenMessage    bool
	Finished       bool
	CurrentToolIdx int
}

func newStreamDecoder(format responseFormat, model string) *streamDecoder {
	return &streamDecoder{format: format, model: model, state: translatorState{
		ID:             "chatcmpl-" + randomID(),
		Created:        time.Now().Unix(),
		Model:          model,
		ToolIndexByID:  map[string]int{},
		ToolNames:      map[string]string{},
		CurrentToolIdx: -1,
	}}
}

func (d *streamDecoder) feed(payload []byte, done bool) ([][]byte, error) {
	if len(payload) == 0 && !done {
		return nil, nil
	}
	d.buffer += string(payload)
	return d.consumeLines(false)
}

func (d *streamDecoder) finish() [][]byte {
	outputs, _ := d.consumeLines(true)
	return outputs
}

func (d *streamDecoder) consumeLines(flush bool) ([][]byte, error) {
	var outputs [][]byte
	for {
		idx := strings.IndexByte(d.buffer, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSpace(d.buffer[:idx])
		d.buffer = d.buffer[idx+1:]
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, "id:") {
			continue
		}
		converted, err := d.convertLine(line)
		if err != nil {
			return outputs, err
		}
		outputs = append(outputs, converted...)
	}
	if flush && strings.TrimSpace(d.buffer) != "" {
		line := strings.TrimSpace(d.buffer)
		d.buffer = ""
		converted, err := d.convertLine(line)
		if err != nil {
			return outputs, err
		}
		outputs = append(outputs, converted...)
	}
	return outputs, nil
}

func (d *streamDecoder) convertLine(line string) ([][]byte, error) {
	data := strings.TrimSpace(line)
	if strings.HasPrefix(data, "data:") {
		data = strings.TrimSpace(strings.TrimPrefix(data, "data:"))
	}
	if data == "" || data == "[DONE]" {
		return nil, nil
	}
	var event map[string]any
	if err := json.Unmarshal([]byte(data), &event); err != nil {
		// OpenCode/CommandCode may split an event across chunks; a complete line
		// that is not JSON is a provider protocol error, not a fake text token.
		return nil, fmt.Errorf("decode %s stream event: %w", d.format, err)
	}
	switch d.format {
	case responseOpenAI:
		// CPA's chat-completions executor contract carries one JSON chunk per
		// stream payload; the HTTP handler adds the SSE `data:` framing for the
		// client. Strip upstream framing here so we do not double-wrap it.
		return [][]byte{[]byte(data)}, nil
	case responseCommand:
		return d.commandEvent(event), nil
	case responseAnthropic:
		return d.anthropicEvent(event), nil
	default:
		return nil, nil
	}
}

func (d *streamDecoder) commandEvent(event map[string]any) [][]byte {
	typeName, _ := event["type"].(string)
	switch typeName {
	case "text-delta":
		text := stringValue(event["text"])
		if text == "" {
			text = stringValue(event["delta"])
		}
		if text == "" {
			return nil
		}
		delta := map[string]any{"content": text}
		if d.state.ChunkIndex == 0 {
			delta["role"] = "assistant"
		}
		d.state.ChunkIndex++
		return d.chunk(delta, "")
	case "reasoning-delta":
		text := stringValue(event["text"])
		if text == "" {
			return nil
		}
		delta := map[string]any{"reasoning_content": text}
		if d.state.ChunkIndex == 0 {
			delta["role"] = "assistant"
		}
		d.state.ChunkIndex++
		return d.chunk(delta, "")
	case "tool-input-start":
		id := firstString(event, "id", "toolCallId")
		if id == "" {
			id = fmt.Sprintf("call_%d", d.state.ToolIndex)
		}
		idx := d.toolIndex(id)
		name := firstString(event, "toolName", "name")
		delta := map[string]any{"tool_calls": []any{map[string]any{
			"index": idx, "id": id, "type": "function", "function": map[string]any{"name": name, "arguments": ""},
		}}}
		if d.state.ChunkIndex == 0 {
			delta["role"] = "assistant"
		}
		d.state.ChunkIndex++
		return d.chunk(delta, "")
	case "tool-input-delta":
		id := firstString(event, "id", "toolCallId")
		idx, ok := d.state.ToolIndexByID[id]
		if !ok {
			return nil
		}
		delta := firstString(event, "delta", "inputTextDelta")
		return d.chunk(map[string]any{"tool_calls": []any{map[string]any{
			"index": idx, "function": map[string]any{"arguments": delta},
		}}}, "")
	case "tool-call":
		id := firstString(event, "toolCallId", "id")
		if id == "" {
			id = fmt.Sprintf("call_%d", d.state.ToolIndex)
		}
		if _, exists := d.state.ToolIndexByID[id]; exists {
			return nil
		}
		idx := d.toolIndex(id)
		input := event["input"]
		arguments := "{}"
		if inputString, ok := input.(string); ok {
			arguments = inputString
		} else if input != nil {
			encoded, err := json.Marshal(input)
			if err == nil && len(encoded) > 0 {
				arguments = string(encoded)
			}
		}
		delta := map[string]any{"tool_calls": []any{map[string]any{
			"index": idx, "id": id, "type": "function", "function": map[string]any{"name": firstString(event, "toolName", "name"), "arguments": arguments},
		}}}
		if d.state.ChunkIndex == 0 {
			delta["role"] = "assistant"
		}
		d.state.ChunkIndex++
		return d.chunk(delta, "")
	case "finish-step":
		d.state.FinishReason = normalizeFinishReason(firstString(event, "finishReason", "finish_reason"))
		if usage, ok := event["usage"].(map[string]any); ok {
			d.state.Usage = usage
		}
		return nil
	case "finish":
		if d.state.Finished {
			return nil
		}
		if d.state.FinishReason == "" {
			d.state.FinishReason = normalizeFinishReason(firstString(event, "finishReason", "finish_reason"))
		}
		if d.state.FinishReason == "" {
			d.state.FinishReason = "stop"
		}
		if usage, ok := event["totalUsage"].(map[string]any); ok {
			d.state.Usage = usage
		}
		d.state.Finished = true
		return d.chunk(map[string]any{}, d.state.FinishReason)
	case "error":
		// Preserve a provider-side error as a terminal OpenAI chunk. The host
		// stream itself still closes normally; this keeps the response protocol
		// valid while making the failure visible to the caller.
		message := event["error"]
		if message == nil {
			message = event["message"]
		}
		encoded, _ := json.Marshal(message)
		text := string(encoded)
		if text == "null" || text == "" {
			text = `"unknown"`
		}
		d.state.FinishReason = "stop"
		d.state.Finished = true
		outputs := d.chunk(map[string]any{"content": "\n\n[CommandCode error: " + strings.Trim(text, `"`) + "]"}, "")
		return append(outputs, d.chunk(map[string]any{}, d.state.FinishReason)...)
	default:
		return nil
	}
}

func (d *streamDecoder) anthropicEvent(event map[string]any) [][]byte {
	typeName, _ := event["type"].(string)
	switch typeName {
	case "message_start":
		d.state.SeenMessage = true
		if message, ok := event["message"].(map[string]any); ok {
			if id := stringValue(message["id"]); id != "" {
				d.state.ID = id
			}
			if model := stringValue(message["model"]); model != "" {
				d.state.Model = model
			}
			if usage, ok := message["usage"].(map[string]any); ok {
				d.state.Usage = usage
			}
		}
		return d.chunk(map[string]any{"role": "assistant"}, "")
	case "content_block_start":
		block, _ := event["content_block"].(map[string]any)
		if stringValue(block["type"]) != "tool_use" {
			return nil
		}
		id := stringValue(block["id"])
		if id == "" {
			id = fmt.Sprintf("call_%d", d.state.ToolIndex)
		}
		idx := d.toolIndex(id)
		name := stringValue(block["name"])
		return d.chunk(map[string]any{"tool_calls": []any{map[string]any{
			"index": idx, "id": id, "type": "function", "function": map[string]any{"name": name, "arguments": ""},
		}}}, "")
	case "content_block_delta":
		delta, _ := event["delta"].(map[string]any)
		switch stringValue(delta["type"]) {
		case "text_delta":
			return d.chunk(map[string]any{"content": stringValue(delta["text"])}, "")
		case "thinking_delta":
			return d.chunk(map[string]any{"reasoning_content": stringValue(delta["thinking"])}, "")
		case "input_json_delta":
			idx := d.state.CurrentToolIdx
			if index, ok := event["index"].(float64); ok {
				idx = int(index)
			}
			if idx < 0 {
				idx = d.toolIndex(fmt.Sprintf("call_%d", d.state.ToolIndex))
			}
			return d.chunk(map[string]any{"tool_calls": []any{map[string]any{
				"index": idx, "function": map[string]any{"arguments": stringValue(delta["partial_json"])},
			}}}, "")
		}
	case "message_delta":
		if usage, ok := event["usage"].(map[string]any); ok {
			d.state.Usage = usage
		}
		delta, _ := event["delta"].(map[string]any)
		if reason := normalizeFinishReason(stringValue(delta["stop_reason"])); reason != "" {
			d.state.FinishReason = reason
			d.state.Finished = true
			return d.chunk(map[string]any{}, reason)
		}
	case "message_stop":
		if d.state.Finished {
			return nil
		}
		reason := d.state.FinishReason
		if reason == "" {
			reason = "stop"
		}
		d.state.Finished = true
		return d.chunk(map[string]any{}, reason)
	}
	return nil
}

func (d *streamDecoder) toolIndex(id string) int {
	if idx, ok := d.state.ToolIndexByID[id]; ok {
		d.state.CurrentToolIdx = idx
		return idx
	}
	idx := d.state.ToolIndex
	d.state.ToolIndex++
	d.state.ToolIndexByID[id] = idx
	d.state.CurrentToolIdx = idx
	return idx
}

func (d *streamDecoder) chunk(delta map[string]any, finishReason string) [][]byte {
	chunk := map[string]any{
		"id": d.state.ID, "object": "chat.completion.chunk", "created": d.state.Created, "model": d.state.Model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}},
	}
	if finishReason != "" {
		chunk["choices"] = []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finishReason}}
	}
	if len(d.state.Usage) > 0 && finishReason != "" {
		chunk["usage"] = usageToOpenAI(d.state.Usage)
	}
	encoded, err := json.Marshal(chunk)
	if err != nil {
		return nil
	}
	return [][]byte{encoded}
}

func usageToOpenAI(usage map[string]any) map[string]any {
	input := firstNumber(usage, "input_tokens", "prompt_tokens", "inputTokens")
	output := firstNumber(usage, "output_tokens", "completion_tokens", "outputTokens")
	total := firstNumber(usage, "total_tokens", "totalTokens")
	if total == 0 {
		total = input + output
	}
	return map[string]any{"prompt_tokens": input, "completion_tokens": output, "total_tokens": total}
}

func normalizeNonStreaming(format responseFormat, body []byte, model string) ([]byte, http.Header, error) {
	switch format {
	case responseOpenAI:
		if looksLikeSSE(body) {
			decoder := newStreamDecoder(format, model)
			outputs, err := decoder.feed(body, true)
			if err != nil {
				return nil, nil, err
			}
			outputs = append(outputs, decoder.finish()...)
			return aggregateOpenAISSE(outputs, model)
		}
		return body, http.Header{"Content-Type": []string{"application/json"}}, nil
	case responseAnthropic:
		if looksLikeSSE(body) {
			decoder := newStreamDecoder(format, model)
			outputs, err := decoder.feed(body, true)
			if err != nil {
				return nil, nil, err
			}
			outputs = append(outputs, decoder.finish()...)
			return aggregateOpenAISSE(outputs, model)
		}
		return anthropicJSONToOpenAI(body, model)
	case responseCommand:
		decoder := newStreamDecoder(format, model)
		outputs, err := decoder.feed(ensureTrailingNewline(body), true)
		if err != nil {
			return nil, nil, err
		}
		outputs = append(outputs, decoder.finish()...)
		return aggregateOpenAISSE(outputs, model)
	default:
		return nil, nil, fmt.Errorf("unsupported response format %q", format)
	}
}

func looksLikeSSE(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return false
	}
	firstLine := trimmed
	if newline := bytes.IndexByte(firstLine, '\n'); newline >= 0 {
		firstLine = firstLine[:newline]
	}
	firstLine = bytes.TrimSpace(firstLine)
	return bytes.HasPrefix(firstLine, []byte("data:")) || bytes.HasPrefix(firstLine, []byte("event:")) || bytes.HasPrefix(firstLine, []byte(":"))
}

func ensureTrailingNewline(body []byte) []byte {
	if len(body) == 0 || body[len(body)-1] == '\n' {
		return body
	}
	return append(append([]byte(nil), body...), '\n')
}

func aggregateOpenAISSE(outputs [][]byte, model string) ([]byte, http.Header, error) {
	acc := chatAccumulator{ID: "chatcmpl-" + randomID(), Created: time.Now().Unix(), Model: model, ToolCalls: map[int]*toolCallAccumulator{}}
	for _, output := range outputs {
		consumeOpenAIOutput(&acc, output)
	}
	if acc.Content == "" && len(acc.ToolCalls) == 0 && acc.FinishReason == "" {
		return nil, nil, fmt.Errorf("upstream stream contained no OpenAI response events")
	}
	return acc.result(), http.Header{"Content-Type": []string{"application/json"}}, nil
}

func consumeOpenAIOutput(acc *chatAccumulator, output []byte) {
	if acc == nil {
		return
	}
	trimmed := bytes.TrimSpace(output)
	if len(trimmed) == 0 {
		return
	}
	firstLine := trimmed
	if newline := bytes.IndexByte(firstLine, '\n'); newline >= 0 {
		firstLine = firstLine[:newline]
	}
	firstLine = bytes.TrimSpace(firstLine)
	if !bytes.HasPrefix(firstLine, []byte("data:")) && !bytes.HasPrefix(firstLine, []byte("event:")) && !bytes.HasPrefix(firstLine, []byte(":")) {
		var chunk map[string]any
		if json.Unmarshal(trimmed, &chunk) == nil {
			acc.consume(chunk)
		}
		return
	}
	scanner := bufio.NewScanner(bytes.NewReader(trimmed))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" || payload == "" {
			continue
		}
		var chunk map[string]any
		if json.Unmarshal([]byte(payload), &chunk) == nil {
			acc.consume(chunk)
		}
	}
}

type chatAccumulator struct {
	ID           string
	Created      int64
	Model        string
	Content      string
	Reasoning    string
	FinishReason string
	Usage        map[string]any
	ToolCalls    map[int]*toolCallAccumulator
}

type toolCallAccumulator struct {
	ID, Name, Arguments string
}

func (a *chatAccumulator) consume(chunk map[string]any) {
	if id := stringValue(chunk["id"]); id != "" {
		a.ID = id
	}
	if model := stringValue(chunk["model"]); model != "" {
		a.Model = model
	}
	choices, _ := chunk["choices"].([]any)
	if len(choices) > 0 {
		choice, _ := choices[0].(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		a.Content += stringValue(delta["content"])
		a.Reasoning += stringValue(delta["reasoning_content"])
		if reason := stringValue(choice["finish_reason"]); reason != "" {
			a.FinishReason = reason
		}
		if calls, ok := delta["tool_calls"].([]any); ok {
			for _, raw := range calls {
				call, _ := raw.(map[string]any)
				index := int(firstNumber(call, "index"))
				acc := a.ToolCalls[index]
				if acc == nil {
					acc = &toolCallAccumulator{}
					a.ToolCalls[index] = acc
				}
				acc.ID += stringValue(call["id"])
				fn, _ := call["function"].(map[string]any)
				acc.Name += stringValue(fn["name"])
				acc.Arguments += stringValue(fn["arguments"])
			}
		}
	}
	if usage, ok := chunk["usage"].(map[string]any); ok {
		a.Usage = usage
	}
}

func (a *chatAccumulator) result() []byte {
	message := map[string]any{"role": "assistant", "content": a.Content}
	if a.Reasoning != "" {
		message["reasoning_content"] = a.Reasoning
	}
	if len(a.ToolCalls) > 0 {
		indices := make([]int, 0, len(a.ToolCalls))
		for idx := range a.ToolCalls {
			indices = append(indices, idx)
		}
		for i := 0; i < len(indices); i++ {
			for j := i + 1; j < len(indices); j++ {
				if indices[j] < indices[i] {
					indices[i], indices[j] = indices[j], indices[i]
				}
			}
		}
		calls := make([]any, 0, len(indices))
		for _, idx := range indices {
			call := a.ToolCalls[idx]
			calls = append(calls, map[string]any{"id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": call.Arguments}})
		}
		message["tool_calls"] = calls
	}
	if a.FinishReason == "" {
		if len(a.ToolCalls) > 0 {
			a.FinishReason = "tool_calls"
		} else {
			a.FinishReason = "stop"
		}
	}
	result := map[string]any{
		"id": a.ID, "object": "chat.completion", "created": a.Created, "model": a.Model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": a.FinishReason}},
	}
	if a.Usage != nil {
		result["usage"] = usageToOpenAI(a.Usage)
	}
	encoded, _ := json.Marshal(result)
	return encoded
}

func anthropicJSONToOpenAI(body []byte, model string) ([]byte, http.Header, error) {
	var response map[string]any
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, nil, fmt.Errorf("decode Anthropic response: %w", err)
	}
	acc := chatAccumulator{ID: stringValue(response["id"]), Created: time.Now().Unix(), Model: model, ToolCalls: map[int]*toolCallAccumulator{}}
	if value := stringValue(response["model"]); value != "" {
		acc.Model = value
	}
	content, _ := response["content"].([]any)
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		switch stringValue(block["type"]) {
		case "text":
			acc.Content += stringValue(block["text"])
		case "thinking":
			acc.Reasoning += stringValue(block["thinking"])
		case "tool_use":
			input, _ := json.Marshal(block["input"])
			acc.ToolCalls[len(acc.ToolCalls)] = &toolCallAccumulator{ID: stringValue(block["id"]), Name: stringValue(block["name"]), Arguments: string(input)}
		}
	}
	acc.FinishReason = normalizeFinishReason(stringValue(response["stop_reason"]))
	if usage, ok := response["usage"].(map[string]any); ok {
		acc.Usage = usage
	}
	return acc.result(), http.Header{"Content-Type": []string{"application/json"}}, nil
}

func normalizeFinishReason(reason string) string {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "end_turn", "stop", "completed", "":
		if strings.TrimSpace(reason) == "" {
			return ""
		}
		return "stop"
	case "tool_use", "function_call", "tool_calls":
		return "tool_calls"
	case "max_tokens", "length":
		return "length"
	default:
		return strings.ToLower(strings.TrimSpace(reason))
	}
}

func firstString(value map[string]any, keys ...string) string {
	for _, key := range keys {
		if value == nil {
			continue
		}
		if result := stringValue(value[key]); result != "" {
			return result
		}
	}
	return ""
}

func stringValue(value any) string {
	switch item := value.(type) {
	case string:
		return item
	case json.Number:
		return item.String()
	default:
		return ""
	}
}

func firstNumber(value map[string]any, keys ...string) int64 {
	for _, key := range keys {
		raw := value[key]
		switch item := raw.(type) {
		case float64:
			if item > 0 {
				return int64(item)
			}
		case float32:
			if item > 0 {
				return int64(item)
			}
		case int:
			if item > 0 {
				return int64(item)
			}
		case int8:
			if item > 0 {
				return int64(item)
			}
		case int16:
			if item > 0 {
				return int64(item)
			}
		case int32:
			if item > 0 {
				return int64(item)
			}
		case int64:
			if item > 0 {
				return item
			}
		case uint:
			if item > 0 {
				return int64(item)
			}
		case uint8:
			if item > 0 {
				return int64(item)
			}
		case uint16:
			if item > 0 {
				return int64(item)
			}
		case uint32:
			if item > 0 {
				return int64(item)
			}
		case uint64:
			if item > 0 {
				return int64(item)
			}
		case json.Number:
			if parsed, err := strconv.ParseInt(item.String(), 10, 64); err == nil && parsed > 0 {
				return parsed
			}
		}
	}
	return 0
}
