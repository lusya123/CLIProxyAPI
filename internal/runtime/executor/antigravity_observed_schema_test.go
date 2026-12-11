package executor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestAntigravityObservedGeminiToolSchemas(t *testing.T) {
	const schema = `{"type":"object","properties":{"action":{"type":"string","enum":["read","write"],"minLength":"1"},"steps":{"type":"array","minItems":"1","maxItems":"3","items":{"type":"string"}}},"required":["action"]}`
	for _, tc := range []struct {
		name                    string
		enabled, stream, filter bool
	}{
		{"legacy nonstream", false, false, false},
		{"legacy stream", false, true, false},
		{"native nonstream", true, false, false},
		{"native stream", true, true, false},
		{"final tool filter", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var captured []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured, _ = io.ReadAll(r.Body)
				result := `{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"OK"}]},"finishReason":"STOP"}]}}`
				if tc.stream {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte("data: " + result + "\n\n"))
				} else {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(result))
				}
			}))
			defer server.Close()
			enabled := "false"
			if tc.enabled {
				enabled = "true"
			}
			cfg, err := config.ParseConfigBytes([]byte("oauth:\n  providers:\n    antigravity:\n      preserve-gemini-tool-schemas: " + enabled + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.filter {
				cfg.Payload.Filter = []config.PayloadFilterRule{{Models: []config.PayloadModelRule{{Name: "gemini-4-hydrogen-high", Protocol: "antigravity"}}, Params: []string{"tools"}}}
			}
			auth := testAntigravityAuth(server.URL)
			auth.Metadata["project_id"] = "test-project"
			executor := NewAntigravityExecutor(cfg.CloneForRuntime())
			req := cliproxyexecutor.Request{Model: "gemini-4-hydrogen-high", Payload: []byte(`{"contents":[{"role":"user","parts":[{"text":"OK"}]}],"tools":[{"functionDeclarations":[{"name":"example","description":"Example tool","parameters":` + schema + `}]}]}`)}
			opts := cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini, Stream: tc.stream}
			if tc.stream {
				result, err := executor.ExecuteStream(context.Background(), auth, req, opts)
				if err != nil {
					t.Fatal(err)
				}
				for chunk := range result.Chunks {
					if chunk.Err != nil {
						t.Fatal(chunk.Err)
					}
				}
			} else {
				if _, err := executor.Execute(context.Background(), auth, req, opts); err != nil {
					t.Fatal(err)
				}
			}
			if tc.filter {
				if ojson.GetBytes(captured, "request.tools").Exists() {
					t.Fatal("tools restored after final payload filter")
				}
				return
			}
			got := ojson.GetBytes(captured, "request.tools.0.functionDeclarations.0.parameters")
			if tc.enabled {
				var actual, expected any
				if err := json.Unmarshal([]byte(got.Raw), &actual); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(schema), &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(actual, expected) {
					t.Fatalf("upstream-compatible tool schema content was rewritten: %s", got.Raw)
				}
			} else if got.Get("properties.action.enum").Exists() || got.Get("properties.action.minLength").Exists() {
				t.Fatal("legacy schema cleanup changed")
			}
		})
	}
}
