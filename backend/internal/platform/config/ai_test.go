package config

import "testing"

func TestAnAIModelIsOnlyCalledThroughAnApprovedProviderWithAKey(t *testing.T) {
	const model = "anthropic/claude-haiku-5.5"
	for _, example := range []struct {
		name      string
		key       string
		providers []string
		model     string
		mayCall   bool
	}{
		{"nothing approved", "key", nil, model, false},
		{"only blanks listed", "key", trimmed([]string{" ", ""}), model, false},
		{"another provider", "key", []string{"google"}, model, false},
		{"no key", "", []string{"anthropic"}, model, false},
		{"no model", "key", []string{""}, "", false},
		{"approved with spaces", "key", trimmed([]string{" anthropic "}), model, true},
		{"a model without a provider", "key", []string{"local-model"}, "local-model", true},
	} {
		cfg := Config{AIAPIKey: example.key, AIApprovedProviders: example.providers}
		if got := cfg.MayCallAI(example.model); got != example.mayCall {
			t.Errorf("%s: got %v", example.name, got)
		}
	}
}
