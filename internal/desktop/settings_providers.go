package desktop

import (
	"slices"
	"strings"

	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// agentProvider is one provider the configuration can choose: the
// endpoint it speaks to, the environment variable that holds its key,
// and the models it is known by.
//
// The provider name itself is only a label the configuration carries for
// diagnostics — every provider is reached through the same
// OpenAI-compatible adapter — so what a provider really brings the user
// is the endpoint, the key and the model to ask for.
type agentProvider struct {
	// value is what the configuration holds; name is what the page
	// shows for it.
	value string
	name  string
	// baseURL is the OpenAI-compatible endpoint, apiKeyEnv the
	// environment variable that holds the key, model the model the
	// provider answers by when the user has not chosen one.
	baseURL   string
	apiKeyEnv string
	model     string
	// models are the ones the provider is known by, offered below the
	// model field.
	models []string
	// local says that the endpoint runs on this machine: it has no key
	// to keep, but the adapter still wants the variable to be set.
	local bool
}

// agentProviders are the providers the configuration page offers. The
// endpoints and the key variables are the ones the services use; the
// models are the ones they are known by.
var agentProviders = []agentProvider{
	{
		value:     "deepseek",
		name:      "DeepSeek",
		baseURL:   "https://api.deepseek.com/v1",
		apiKeyEnv: "DEEPSEEK_API_KEY",
		model:     "deepseek-chat",
		models:    []string{"deepseek-chat", "deepseek-reasoner"},
	},
	{
		value:     "openai",
		name:      "OpenAI",
		baseURL:   "https://api.openai.com/v1",
		apiKeyEnv: "OPENAI_API_KEY",
		model:     "gpt-4o-mini",
		models:    []string{"gpt-4o", "gpt-4o-mini"},
	},
	{
		value:     "openrouter",
		name:      "OpenRouter",
		baseURL:   "https://openrouter.ai/api/v1",
		apiKeyEnv: "OPENROUTER_API_KEY",
		models:    []string{"deepseek/deepseek-chat", "openai/gpt-4o-mini"},
	},
	{
		value:     "ollama",
		name:      "Ollama（本地）",
		baseURL:   "http://localhost:11434/v1",
		apiKeyEnv: "OLLAMA_API_KEY",
		models:    []string{"qwen2.5:14b", "llama3.1:8b"},
		local:     true,
	},
	{
		value:     "vllm",
		name:      "vLLM（本地）",
		baseURL:   "http://localhost:8000/v1",
		apiKeyEnv: "VLLM_API_KEY",
		local:     true,
	},
}

// agentProviderOf returns the provider of that name.
func agentProviderOf(value string) (agentProvider, bool) {
	value = strings.TrimSpace(value)
	for _, p := range agentProviders {
		if p.value == value {
			return p, true
		}
	}
	return agentProvider{}, false
}

// agentProviderName says what the provider of a value is called: the
// name it is known by, or the value itself when it is one the page does
// not know, so that a custom provider still shows as it is.
func agentProviderName(value string) string {
	if p, ok := agentProviderOf(value); ok {
		return p.name
	}
	return value
}

// baseURLSuggestions are the endpoints the page knows.
func baseURLSuggestions() []string {
	out := make([]string, 0, len(agentProviders))
	for _, p := range agentProviders {
		out = append(out, p.baseURL)
	}
	return out
}

// keyEnvSuggestions are the environment variables that hold the keys of
// the providers.
func keyEnvSuggestions() []string {
	out := make([]string, 0, len(agentProviders))
	for _, p := range agentProviders {
		out = append(out, p.apiKeyEnv)
	}
	return out
}

// timeoutSuggestions are the durations a request waits for, commonly.
var timeoutSuggestions = []string{"30s", "60s", "2m", "5m", "10m"}

// maxTokenSuggestions are the limits of one answer, commonly.
var maxTokenSuggestions = []string{"1024", "2048", "4096", "8192", "16384", "32768"}

// hostSuggestions are the built-in market servers, with the port they
// listen on.
func hostSuggestions() []string {
	hosts := tdx.GetAllHosts()
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, tdx.FormatHost(h))
	}
	return out
}

// providerChoices are the providers the page offers: the known ones and
// the one the configuration holds, when it is not among them, so that a
// custom provider stays on the page and can be kept.
func (f *settingsForm) providerChoices() []string {
	out := make([]string, 0, len(agentProviders)+1)
	for _, p := range agentProviders {
		out = append(out, p.value)
	}
	if cur := strings.TrimSpace(f.provider.Peek()); cur != "" && !slices.Contains(out, cur) {
		out = append(out, cur)
	}
	return out
}

// modelSuggestions are the models of the provider chosen, or those of
// all of them when the provider is one the page does not know.
func (f *settingsForm) modelSuggestions() []string {
	if p, ok := agentProviderOf(f.provider.Peek()); ok && len(p.models) > 0 {
		return p.models
	}
	out := make([]string, 0, len(agentProviders)*2)
	for _, p := range agentProviders {
		out = append(out, p.models...)
	}
	return out
}

// applyProvider fills the fields of the model access with what the
// provider brings: its endpoint, the environment variable that holds
// its key, and the model it answers by.
//
// A field that does not hold what the provider it was chosen for filled
// is the user's own, and is kept: choosing another service replaces
// what the service filled, not what the user wrote.
func (f *settingsForm) applyProvider(value, previous string) {
	p, ok := agentProviderOf(value)
	if !ok {
		return
	}
	prev, hadPrev := agentProviderOf(previous)
	f.baseURL.Set(presetValue(f.baseURL.Peek(), hadPrev, prev.baseURL, p.baseURL))
	f.apiKeyEnv.Set(presetValue(f.apiKeyEnv.Peek(), hadPrev, prev.apiKeyEnv, p.apiKeyEnv))
	f.model.Set(presetValue(f.model.Peek(), hadPrev, prev.model, p.model))
}

// presetValue is what a field holds after a provider is chosen: the new
// provider's value, unless the field holds one of its own.
func presetValue(current string, hadPrev bool, prevValue, newValue string) string {
	if newValue == "" {
		return current
	}
	if current == "" || (hadPrev && current == prevValue) {
		return newValue
	}
	return current
}
