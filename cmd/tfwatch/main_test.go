package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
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
