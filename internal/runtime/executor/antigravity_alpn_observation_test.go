package executor

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func observedALPNConfig(t *testing.T, enabled bool) *config.Config {
	t.Helper()
	value := "false"
	if enabled {
		value = "true"
	}
	cfg, err := config.ParseConfigBytes([]byte("oauth:\n  providers:\n    antigravity:\n      advertise-http11-alpn: " + value + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.CloneForRuntime()
}

func TestAntigravityObservedAppHTTP11ALPN(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "app_opt_in"}[enabled], func(t *testing.T) {
			protos := make(chan []string, 1)
			requestProtocols := make(chan string, 1)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestProtocols <- r.Proto
				w.WriteHeader(http.StatusNoContent)
			}))
			srv.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
				protos <- slices.Clone(h.SupportedProtos)
				return nil, nil
			}}
			srv.StartTLS()
			defer srv.Close()
			base := srv.Client().Transport.(*http.Transport)
			tr := cloneTransportWithHTTP11(base, observedALPNConfig(t, enabled))
			defer tr.CloseIdleConnections()
			if tr.TLSClientConfig.InsecureSkipVerify {
				t.Fatal("ALPN configuration disabled certificate validation")
			}
			resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			var want []string
			if enabled {
				want = []string{"http/1.1"}
			}
			if got := <-protos; !slices.Equal(got, want) {
				t.Fatalf("wire ALPN = %v, want %v", got, want)
			}
			if got := <-requestProtocols; got != "HTTP/1.1" {
				t.Fatalf("HTTP protocol = %q", got)
			}
			if !slices.Equal(base.TLSClientConfig.NextProtos, []string(nil)) {
				t.Fatal("caller transport mutated")
			}
		})
	}
}

func TestAntigravityALPNConfigChangeSeparatesCachedTransports(t *testing.T) {
	auth := &coreauth.Auth{ID: t.Name()}
	base := http.DefaultTransport.(*http.Transport).Clone()
	off, on := observedALPNConfig(t, false), observedALPNConfig(t, true)
	for _, proxy := range []bool{false, true} {
		get := func(cfg *config.Config) *http.Transport {
			if proxy {
				return antigravityProxiedHTTP11Transport(auth, "http://127.0.0.1:18888", cfg)
			}
			return antigravityHTTP11Transport(auth, base, cfg)
		}
		first := get(off)
		second := get(on)
		if first == second {
			t.Fatalf("proxy=%v: changed ALPN setting reused the old transport", proxy)
		}
		if again := get(on); again != second {
			t.Fatalf("proxy=%v: identical settings lost connection reuse", proxy)
		}
		if reverted := get(off); reverted != first {
			t.Fatalf("proxy=%v: reverting ALPN setting did not restore default transport", proxy)
		}
	}
}
