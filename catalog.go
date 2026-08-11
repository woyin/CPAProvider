package main

import (
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v7/sdk/pluginapi"
)

type modelDefinition struct {
	ID            string
	Name          string
	Provider      string
	ContextLength int64
	Tools         bool
	Vision        bool
	Files         bool
	Messages      bool
}

type providerDefinition struct {
	ID     string
	Name   string
	Models []modelDefinition
}

// This catalog is pinned to the 9router 15223724 model list. The v1 transport
// supports text plus tools only; image/file entries remain deliberately false
// until each adapter has an explicit, lossless content translator. The
// 200,000-token context floor follows 9router's safe default and prevents
// silent truncation when the upstream catalog is uncertain.
func providerCatalog() []providerDefinition {
	return []providerDefinition{
		{
			ID: providerClinePass, Name: "ClinePass", Models: []modelDefinition{
				{ID: "cline-pass/glm-5.2", Name: "GLM-5.2 (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/kimi-k2.7-code", Name: "Kimi K2.7 Code (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/kimi-k2.6", Name: "Kimi K2.6 (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/deepseek-v4-pro", Name: "DeepSeek V4 Pro (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/deepseek-v4-flash", Name: "DeepSeek V4 Flash (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/mimo-v2.5", Name: "MiMo-V2.5 (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/mimo-v2.5-pro", Name: "MiMo-V2.5-Pro (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/minimax-m3", Name: "MiniMax M3 (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/qwen3.7-max", Name: "Qwen3.7 Max (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "cline-pass/qwen3.7-plus", Name: "Qwen3.7 Plus (ClinePass)", Provider: providerClinePass, ContextLength: 200000, Tools: true, Messages: true},
			},
		},
		{
			ID: providerCommand, Name: "Command Code", Models: []modelDefinition{
				{ID: "commandcode/deepseek/deepseek-v4-pro", Name: "DeepSeek V4 Pro", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/deepseek/deepseek-v4-flash", Name: "DeepSeek V4 Flash", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/moonshotai/Kimi-K2.6", Name: "Kimi K2.6", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/moonshotai/Kimi-K2.5", Name: "Kimi K2.5", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/zai-org/GLM-5.1", Name: "GLM 5.1", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/zai-org/GLM-5", Name: "GLM 5", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/MiniMaxAI/MiniMax-M2.7", Name: "MiniMax M2.7", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/MiniMaxAI/MiniMax-M2.5", Name: "MiniMax M2.5", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/Qwen/Qwen3.6-Max-Preview", Name: "Qwen 3.6 Max Preview", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/Qwen/Qwen3.6-Plus", Name: "Qwen 3.6 Plus", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "commandcode/stepfun/Step-3.5-Flash", Name: "Step 3.5 Flash", Provider: providerCommand, ContextLength: 200000, Tools: true, Messages: true},
			},
		},
		{
			ID: providerOpenCode, Name: "OpenCode Go", Models: []modelDefinition{
				{ID: "opencode-go/glm-5.2", Name: "GLM 5.2", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/glm-5.1", Name: "GLM 5.1", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/kimi-k2.7-code", Name: "Kimi K2.7 Code", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/kimi-k2.6", Name: "Kimi K2.6", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/deepseek-v4-pro", Name: "DeepSeek V4 Pro", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/deepseek-v4-flash", Name: "DeepSeek V4 Flash", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/mimo-v2.5", Name: "MiMo V2.5", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/mimo-v2.5-pro", Name: "MiMo V2.5 Pro", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/minimax-m3", Name: "MiniMax M3", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/minimax-m2.7", Name: "MiniMax M2.7", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/minimax-m2.5", Name: "MiniMax M2.5", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/qwen3.7-max", Name: "Qwen 3.7 Max", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/qwen3.7-plus", Name: "Qwen 3.7 Plus", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
				{ID: "opencode-go/qwen3.6-plus", Name: "Qwen 3.6 Plus", Provider: providerOpenCode, ContextLength: 200000, Tools: true, Messages: true},
			},
		},
	}
}

func catalogHasModel(provider, model string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	model = strings.TrimSpace(model)
	for _, group := range providerCatalog() {
		if group.ID != provider {
			continue
		}
		for _, item := range group.Models {
			if item.ID == provider+"/"+model || item.ID == model {
				return true
			}
		}
	}
	return false
}

func modelByID(id string) (modelDefinition, bool) {
	for _, group := range providerCatalog() {
		for _, model := range group.Models {
			if model.ID == id {
				return model, true
			}
		}
	}
	return modelDefinition{}, false
}

func modelsForRegistration(cfg pluginConfig) []pluginapi.ModelInfo {
	out := make([]pluginapi.ModelInfo, 0)
	for _, model := range allCatalogModels(cfg) {
		out = append(out, pluginapi.ModelInfo{
			ID:                         model.ID,
			Object:                     "model",
			OwnedBy:                    model.Provider,
			DisplayName:                model.Name,
			SupportedGenerationMethods: []string{"chat"},
			ContextLength:              model.ContextLength,
			MaxCompletionTokens:        defaultMaxTokens,
			SupportedParameters:        []string{"tools", "temperature", "top_p", "max_tokens", "stream"},
			SupportedInputModalities:   modalities(model),
			UserDefined:                true,
		})
	}
	return out
}

func modalities(model modelDefinition) []string {
	mods := []string{"text"}
	if model.Vision {
		mods = append(mods, "image")
	}
	if model.Files {
		mods = append(mods, "file")
	}
	return mods
}
