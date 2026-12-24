package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
)

func captureStdout(fn func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	fn()

	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	io.Copy(&buf, r)
	return buf.String()
}

func TestParseFlagsFrom(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantExit int // expected exit code; -1 means continue
		checks   func(t *testing.T, cfg Config)
	}{
		{
			name:     "defaults",
			args:     []string{},
			wantExit: -1,
			checks: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.Directory != "." {
					t.Errorf("expected dir '.', got %q", cfg.Directory)
				}
				if cfg.Phase != "plan" {
					t.Errorf("expected phase 'plan', got %q", cfg.Phase)
				}
				if cfg.OTELEndpoint != "localhost:4317" {
					t.Errorf("expected endpoint 'localhost:4317', got %q", cfg.OTELEndpoint)
				}
				if !cfg.OTELInsecure {
					t.Error("expected otel-insecure=true")
				}
				if cfg.ListOnly {
					t.Error("expected list=false")
				}
			},
		},
		{
			name: "all flags",
			args: []string{
				"--dir", "/tmp/infra",
				"--phase", "apply",
				"--otel-endpoint", "otel.example.com:4317",
				"--otel-insecure=false",
				"--list",
			},
			wantExit: -1,
			checks: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.Directory != "/tmp/infra" {
					t.Errorf("expected dir '/tmp/infra', got %q", cfg.Directory)
				}
				if cfg.Phase != "apply" {
					t.Errorf("expected phase 'apply', got %q", cfg.Phase)
				}
				if cfg.OTELEndpoint != "otel.example.com:4317" {
					t.Errorf("expected endpoint 'otel.example.com:4317', got %q", cfg.OTELEndpoint)
				}
				if cfg.OTELInsecure {
					t.Error("expected otel-insecure=false")
				}
				if !cfg.ListOnly {
					t.Error("expected list=true")
				}
			},
		},
		{
			name:     "version flag",
			args:     []string{"--version"},
			wantExit: 0,
		},
		{
			name:     "invalid phase",
			args:     []string{"--phase", "destroy"},
			wantExit: 1,
		},
		{
			name:     "unknown flag",
			args:     []string{"--unknown-flag"},
			wantExit: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg Config
			var exit int

			captureStdout(func() {
				cfg, exit = parseFlagsFrom(tt.args)
			})

			if exit != tt.wantExit {
				t.Fatalf("expected exit %d, got %d", tt.wantExit, exit)
			}
			if tt.checks != nil {
				tt.checks(t, cfg)
			}
		})
	}
}

func TestPrintBanner(t *testing.T) {
	output := captureStdout(func() {
		printBanner()
	})
	expected := fmt.Sprintf("tfwatch %s — Terraform Dependency Tracker\n", version)
	if output != expected {
		t.Errorf("expected %q, got %q", expected, output)
	}
}

func TestInitOTEL(t *testing.T) {
	tests := []struct {
		name     string
		insecure bool
	}{
		{"insecure", true},
		{"TLS", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{
				OTELEndpoint: "localhost:4317",
				OTELInsecure: tt.insecure,
			}

			ctx := context.Background()
			shutdown, err := initOTEL(ctx, cfg)
			if err != nil {
				t.Fatalf("initOTEL() error: %v", err)
			}
			if shutdown == nil {
				t.Fatal("expected non-nil shutdown function")
			}
			// Nothing is recorded, so shutdown has nothing to export; the short
			// deadline keeps this from waiting on (or reaching) a real collector.
			sctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
			defer cancel()
			_ = shutdown(sctx)
		})
	}
}

func TestIsLocalEndpoint(t *testing.T) {
	tests := map[string]bool{
		"localhost:4317":      true,
		"127.0.0.1:4317":      true,
		"[::1]:4317":          true,
		"localhost":           true,
		"otel.example.com:43": false,
		"10.0.0.5:4317":       false,
	}
	for in, want := range tests {
		if got := isLocalEndpoint(in); got != want {
			t.Errorf("isLocalEndpoint(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRun_UnreachableEndpointFails(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "300") // ms; default is 10s
	dir := t.TempDir()
	// Pre-created lock file: no terraform init, and a local backend fallback.
	if err := os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"),
		[]byte("provider \"registry.terraform.io/hashicorp/null\" {\n  version = \"3.2.4\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Directory: dir, Phase: "plan", OTELEndpoint: "127.0.0.1:1", OTELInsecure: true}
	var err error
	captureStdout(func() { err = run(cfg) })
	if err == nil {
		t.Fatal("run() must fail when metrics cannot be delivered")
	}
}

func TestRun_ListOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	var err error
	captureStdout(func() { err = run(Config{Directory: dir, ListOnly: true}) })
	if err != nil {
		t.Fatalf("list mode: %v", err)
	}
}

func clearOTLPEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL",
	} {
		t.Setenv(k, "")
	}
}

func TestOTLPSettings(t *testing.T) {
	tests := []struct {
		name         string
		env          map[string]string
		args         []string
		wantEndpoint string
		wantEnv      bool
		wantProto    string
		wantExit     int
	}{
		{name: "defaults", wantEndpoint: "localhost:4317", wantProto: "grpc", wantExit: -1},
		{name: "env endpoint used when flag unset", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://otlp.example.com:4318"},
			wantEndpoint: "https://otlp.example.com:4318", wantEnv: true, wantProto: "grpc", wantExit: -1},
		{name: "metrics-specific env wins over generic", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "https://generic", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "https://metrics"},
			wantEndpoint: "https://metrics", wantEnv: true, wantProto: "grpc", wantExit: -1},
		{name: "flag wins over env", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://env"},
			args: []string{"--otel-endpoint", "flag:4317"}, wantEndpoint: "flag:4317", wantProto: "grpc", wantExit: -1},
		{name: "protocol from env http/protobuf", env: map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"},
			wantEndpoint: "localhost:4317", wantProto: "http", wantExit: -1},
		{name: "protocol flag wins over env", env: map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"},
			args: []string{"--otel-protocol", "http"}, wantEndpoint: "localhost:4317", wantProto: "http", wantExit: -1},
		{name: "unsupported protocol", args: []string{"--otel-protocol", "carrier-pigeon"}, wantExit: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearOTLPEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			var cfg Config
			var exit int
			captureStdout(func() { cfg, exit = parseFlagsFrom(tt.args) })
			if exit != tt.wantExit {
				t.Fatalf("exit = %d, want %d", exit, tt.wantExit)
			}
			if exit >= 0 {
				return
			}
			if cfg.OTELEndpoint != tt.wantEndpoint || cfg.UseEnvEndpoint != tt.wantEnv || cfg.OTELProtocol != tt.wantProto {
				t.Errorf("got endpoint=%q env=%v proto=%q; want %q %v %q",
					cfg.OTELEndpoint, cfg.UseEnvEndpoint, cfg.OTELProtocol, tt.wantEndpoint, tt.wantEnv, tt.wantProto)
			}
		})
	}
}

func TestPlaintext(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"flag endpoint, default insecure", Config{OTELEndpoint: "h:4317", OTELInsecure: true}, true},
		{"flag endpoint, TLS requested", Config{OTELEndpoint: "h:4317", OTELInsecure: false}, false},
		{"env https endpoint follows scheme", Config{OTELEndpoint: "https://h", UseEnvEndpoint: true, OTELInsecure: true}, false},
		{"env http endpoint follows scheme", Config{OTELEndpoint: "http://h", UseEnvEndpoint: true, OTELInsecure: true}, true},
		{"env https but --otel-insecure explicitly true", Config{OTELEndpoint: "https://h", UseEnvEndpoint: true, InsecureSet: true, OTELInsecure: true}, true},
	}
	for _, tt := range tests {
		if got := plaintext(tt.cfg); got != tt.want {
			t.Errorf("%s: plaintext = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsLocalEndpoint_URLs(t *testing.T) {
	for in, want := range map[string]bool{
		"http://localhost:4318":      true,
		"https://localhost/v1":       true,
		"https://otlp.example.com":   false,
		"http://127.0.0.1:4318/path": true,
	} {
		if got := isLocalEndpoint(in); got != want {
			t.Errorf("isLocalEndpoint(%q) = %v, want %v", in, got, want)
		}
	}
}

// The HTTP exporter must deliver what tfwatch records, including auth headers
// supplied through the standard OTEL_EXPORTER_OTLP_HEADERS variable.
func TestHTTPExporterSendsMetricsAndEnvHeaders(t *testing.T) {
	clearOTLPEnv(t)
	var gotAuth, gotPath atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		gotPath.Store(r.URL.Path)
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Bearer test-token")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")

	cfg, exit := parseFlagsFrom(nil)
	if exit >= 0 {
		t.Fatalf("exit %d", exit)
	}
	ctx := context.Background()
	shutdown, err := initOTEL(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Record one data point through the global meter provider, then flush.
	g, err := otel.Meter("test").Int64Gauge("tfwatch_test_gauge")
	if err != nil {
		t.Fatal(err)
	}
	g.Record(ctx, 1)
	if err := shutdown(ctx); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	if a, _ := gotAuth.Load().(string); a != "Bearer test-token" {
		t.Errorf("Authorization header = %q, want it taken from OTEL_EXPORTER_OTLP_HEADERS", a)
	}
	if p, _ := gotPath.Load().(string); p != "/v1/metrics" {
		t.Errorf("request path = %q, want /v1/metrics", p)
	}
}

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name string
		ldfl string
		bi   *debug.BuildInfo
		ok   bool
		want string
	}{
		{"ldflags wins", "0.4.0", &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, true, "0.4.0"},
		{"go install uses module version", "dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.4.0"}}, true, "0.4.0"},
		{"local build is devel", "dev", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev"},
		{"no build info", "dev", nil, false, "dev"},
		{"empty ldflags falls back", "", &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}, true, "1.2.3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.ldfl, tc.bi, tc.ok); got != tc.want {
				t.Fatalf("resolveVersion(%q) = %q, want %q", tc.ldfl, got, tc.want)
			}
		})
	}
}
