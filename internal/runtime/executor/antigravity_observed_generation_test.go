package executor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

// Official Hub 2.39.0 and agy 1.5.29 both sent maxOutputTokens on Hydrogen
// requests. A compatibility opt-in must preserve the caller's requested limit
// while leaving legacy defaults and final payload rules intact.
func TestAntigravityObservedGeminiOutputLimit(t *testing.T) {
	for _, tc := range []struct {
		name, options, payload string
		want                   int64
	}{
		{"legacy default", "      preserve-gemini-max-output-tokens: false\n", `{"request":{"contents":[{"role":"user","parts":[{"text":"OK"}]}],"generationConfig":{"maxOutputTokens":4096}}}`, 0},
		{"preserve canonical", "      preserve-gemini-max-output-tokens: true\n", `{"request":{"contents":[{"role":"user","parts":[{"text":"OK"}]}],"generationConfig":{"maxOutputTokens":4096}}}`, 4096},
		{"preserve aliases", "      preserve-gemini-max-output-tokens: true\n", `{"request":{"contents":[{"role":"user","parts":[{"text":"OK"}]}],"generation_config":{"max_output_tokens":4096}}}`, 4096},
		{"do not invent a limit", "      preserve-gemini-max-output-tokens: true\n", `{"request":{"contents":[{"role":"user","parts":[{"text":"OK"}]}]}}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.ParseConfigBytes([]byte("oauth:\n  providers:\n    antigravity:\n" + tc.options))
			if err != nil {
				t.Fatal(err)
			}
			executor := NewAntigravityExecutor(cfg.CloneForRuntime())
			auth := testAntigravityAuth("https://example.com")
			auth.Metadata["project_id"] = "test-project"
			_, body, err := executor.buildRequestDoc(context.Background(), auth, "token", "gemini-4-hydrogen-high", ojson.NewDocString(tc.payload), true, "", "https://example.com")
			if err != nil {
				t.Fatal(err)
			}
			got := ojson.GetBytes(body, "request.generationConfig.maxOutputTokens")
			if tc.want == 0 {
				if got.Exists() {
					t.Fatalf("unexpected output limit: %s", got.Raw)
				}
			} else if got.Int() != tc.want {
				t.Fatalf("output limit=%s, want %d", got.Raw, tc.want)
			}
			for _, path := range []string{"request.generation_config", "request.generationConfig.max_output_tokens"} {
				if ojson.GetBytes(body, path).Exists() {
					t.Fatalf("noncanonical generation alias retained: %s", path)
				}
			}
		})
	}
}

func TestAntigravityPreservedOutputLimitRespectsFinalPayloadRules(t *testing.T) {
	for _, filter := range []bool{false, true} {
		cfg, err := config.ParseConfigBytes([]byte("oauth:\n  providers:\n    antigravity:\n      preserve-gemini-max-output-tokens: true\n"))
		if err != nil {
			t.Fatal(err)
		}
		if filter {
			cfg.Payload.Filter = []config.PayloadFilterRule{{Models: []config.PayloadModelRule{{Name: "gemini-4-hydrogen-high", Protocol: "antigravity"}}, Params: []string{"generationConfig.maxOutputTokens"}}}
		} else {
			cfg.Payload.Override = []config.PayloadRule{{Models: []config.PayloadModelRule{{Name: "gemini-4-hydrogen-high", Protocol: "antigravity"}}, Params: map[string]any{"generationConfig.maxOutputTokens": 77}}}
		}

		var body []byte
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"OK"}]},"finishReason":"STOP"}]}}`))
		}))
		defer server.Close()
		executor := NewAntigravityExecutor(cfg.CloneForRuntime())
		auth := testAntigravityAuth(server.URL)
		auth.Metadata["project_id"] = "test-project"
		_, err = executor.Execute(context.Background(), auth, cliproxyexecutor.Request{
			Model:   "gemini-4-hydrogen-high",
			Payload: []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"OK"}]}],"generationConfig":{"maxOutputTokens":4096}}}`),
		}, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatAntigravity})
		if err != nil {
			t.Fatal(err)
		}
		got := ojson.GetBytes(body, "request.generationConfig.maxOutputTokens")
		if filter && got.Exists() {
			t.Fatal("output limit restored after final filter")
		}
		if !filter && got.Int() != 77 {
			t.Fatalf("final override lost: %s", got.Raw)
		}
	}
}
