package tfwatch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseModules(t *testing.T) {
	tests := []struct {
		name      string
		fixture   string // testdata filename, or "" for no setup
		wantCount int
		wantErr   bool
		checks    func(t *testing.T, modules []Module)
	}{
		{
			name:      "two modules",
			fixture:   "testdata/modules.json",
			wantCount: 2,
			checks: func(t *testing.T, modules []Module) {
				t.Helper()
				if modules[0].Name != "s3_bucket" {
					t.Errorf("expected name s3_bucket, got %s", modules[0].Name)
				}
				if modules[0].Source != "registry.terraform.io/terraform-aws-modules/s3-bucket/aws" {
					t.Errorf("unexpected source: %s", modules[0].Source)
				}
				if modules[0].Version != "5.10.0" {
					t.Errorf("expected version 5.10.0, got %s", modules[0].Version)
				}
				if modules[1].Name != "vpc" {
					t.Errorf("expected name vpc, got %s", modules[1].Name)
				}
				if modules[1].Version != "5.1.0" {
					t.Errorf("expected version 5.1.0, got %s", modules[1].Version)
				}
			},
		},
		{
			name:      "empty modules (root only)",
			fixture:   "testdata/modules_empty.json",
			wantCount: 0,
		},
		{
			name:    "invalid JSON",
			fixture: "testdata/modules_invalid.json",
			wantErr: true,
		},
		{
			name:      "missing file",
			fixture:   "", // no file created
			wantCount: 0,
			checks: func(t *testing.T, modules []Module) {
				t.Helper()
				if modules != nil {
					t.Fatalf("expected nil slice, got %v", modules)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			if tt.fixture != "" {
				modDir := filepath.Join(dir, ".terraform", "modules")
				if err := os.MkdirAll(modDir, 0o755); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(tt.fixture)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(modDir, "modules.json"), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			p := NewParser(dir)
			modules, err := p.ParseModules()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(modules) != tt.wantCount {
				t.Fatalf("expected %d modules, got %d", tt.wantCount, len(modules))
			}
			if tt.checks != nil {
				tt.checks(t, modules)
			}
		})
	}
}

func TestParseProviders(t *testing.T) {
	tests := []struct {
		name      string
		fixture   string // testdata filename for .terraform.lock.hcl, or "" for missing
		wantCount int
		wantErr   bool
		checks    func(t *testing.T, providers []Provider)
	}{
		{
			name:      "two providers",
			fixture:   "testdata/lock_two_providers.hcl",
			wantCount: 2,
			checks: func(t *testing.T, providers []Provider) {
				t.Helper()
				if providers[0].Name != "aws" {
					t.Errorf("expected name aws, got %s", providers[0].Name)
				}
				if providers[0].Source != "registry.terraform.io/hashicorp/aws" {
					t.Errorf("unexpected source: %s", providers[0].Source)
				}
				if providers[0].Version != "6.32.1" {
					t.Errorf("expected version 6.32.1, got %s", providers[0].Version)
				}
				if providers[1].Name != "random" {
					t.Errorf("expected name random, got %s", providers[1].Name)
				}
				if providers[1].Version != "3.6.0" {
					t.Errorf("expected version 3.6.0, got %s", providers[1].Version)
				}
			},
		},
		{
			name:      "no version attribute",
			fixture:   "testdata/lock_no_version.hcl",
			wantCount: 1,
			checks: func(t *testing.T, providers []Provider) {
				t.Helper()
				if providers[0].Version != "" {
					t.Errorf("expected empty version, got %s", providers[0].Version)
				}
			},
		},
		{
			name:    "invalid HCL",
			fixture: "testdata/lock_invalid.hcl",
			wantErr: true,
		},
		{
			name:      "empty lock file",
			fixture:   "", // will create empty file
			wantCount: 0,
		},
		{
			name:      "missing file",
			fixture:   "MISSING", // sentinel: don't create any file
			wantCount: 0,
			checks: func(t *testing.T, providers []Provider) {
				t.Helper()
				if providers != nil {
					t.Fatalf("expected nil slice, got %v", providers)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			switch {
			case tt.fixture == "MISSING":
				// don't create any file
			case tt.fixture == "":
				// empty lock file
				if err := os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(""), 0o644); err != nil {
					t.Fatal(err)
				}
			default:
				data, err := os.ReadFile(tt.fixture)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			p := NewParser(dir)
			providers, err := p.ParseProviders()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(providers) != tt.wantCount {
				t.Fatalf("expected %d providers, got %d", tt.wantCount, len(providers))
			}
			if tt.checks != nil {
				tt.checks(t, providers)
			}
		})
	}
}

func TestParseBackend(t *testing.T) {
	tests := []struct {
		name    string
		fixture string // testdata .tf file
		wantErr bool
		checks  func(t *testing.T, cfg *BackendConfig)
	}{
		{
			name:    "cloud backend",
			fixture: "testdata/backend_cloud.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Type != "workspace" {
					t.Errorf("expected type workspace, got %s", cfg.Type)
				}
				if cfg.Organization != "myorg" {
					t.Errorf("expected organization myorg, got %s", cfg.Organization)
				}
				if cfg.Workspace != "prod" {
					t.Errorf("expected workspace prod, got %s", cfg.Workspace)
				}
			},
		},
		{
			name:    "s3 backend",
			fixture: "testdata/backend_s3.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Type != "s3" {
					t.Errorf("expected type s3, got %s", cfg.Type)
				}
				if cfg.Bucket != "mybucket" {
					t.Errorf("expected bucket mybucket, got %s", cfg.Bucket)
				}
				if cfg.Key != "terraform.tfstate" {
					t.Errorf("expected key terraform.tfstate, got %s", cfg.Key)
				}
			},
		},
		{
			name:    "s3 key normalization (slashes to underscores)",
			fixture: "testdata/backend_s3_slashes.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Key != "path_to_terraform.tfstate" {
					t.Errorf("expected key path_to_terraform.tfstate, got %s", cfg.Key)
				}
			},
		},
		{
			name:    "cloud without workspaces block",
			fixture: "testdata/backend_cloud_no_ws.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Organization != "solo-org" {
					t.Errorf("expected org 'solo-org', got %q", cfg.Organization)
				}
				if cfg.Workspace != "" {
					t.Errorf("expected empty workspace, got %q", cfg.Workspace)
				}
			},
		},
		{
			name:    "unsupported backend (gcs)",
			fixture: "testdata/backend_gcs.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Type != "local" || cfg.Workspace == "" {
					t.Errorf("expected local fallback with directory-name workspace, got %+v", cfg)
				}
			},
		},
		{
			name:    "no backend block",
			fixture: "testdata/backend_none.tf",
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Type != "local" || cfg.Workspace == "" {
					t.Errorf("expected local fallback with directory-name workspace, got %+v", cfg)
				}
			},
		},
		{
			name:    "empty directory",
			fixture: "", // no tf file
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Type != "local" || cfg.Workspace == "" {
					t.Errorf("expected local fallback with directory-name workspace, got %+v", cfg)
				}
			},
		},
		{
			name:    "multiple tf files (backend in second)",
			fixture: "MULTI", // sentinel handled below
			checks: func(t *testing.T, cfg *BackendConfig) {
				t.Helper()
				if cfg.Organization != "multi-file-org" {
					t.Errorf("expected org 'multi-file-org', got %q", cfg.Organization)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			switch {
			case tt.fixture == "":
				// empty dir, no files
			case tt.fixture == "MULTI":
				os.WriteFile(filepath.Join(dir, "main.tf"), []byte(`resource "null_resource" "a" {}`), 0o644)
				os.WriteFile(filepath.Join(dir, "versions.tf"), []byte(`
terraform {
  cloud {
    organization = "multi-file-org"
    workspaces { name = "staging" }
  }
}
`), 0o644)
			default:
				data, err := os.ReadFile(tt.fixture)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "versions.tf"), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			p := NewParser(dir)
			cfg, err := p.ParseBackend()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.checks != nil {
				tt.checks(t, cfg)
			}
		})
	}
}

func TestNeedsInit(t *testing.T) {
	t.Run("lock file exists", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(""), 0o644)
		p := NewParser(dir)
		if p.needsInit() {
			t.Error("expected needsInit=false when lock file exists")
		}
	})

	t.Run("no lock file", func(t *testing.T) {
		p := NewParser(t.TempDir())
		if !p.needsInit() {
			t.Error("expected needsInit=true when lock file missing")
		}
	})
}

func TestEnsureInit_AlreadyInitialized(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(""), 0o644)
	p := NewParser(dir)
	if err := p.EnsureInit(); err != nil {
		t.Errorf("EnsureInit() should succeed when already initialized, got: %v", err)
	}
}

func TestParseBackend_NonLiteralValues(t *testing.T) {
	tests := []struct {
		name string
		hcl  string
		want BackendConfig
	}{
		{
			name: "s3 bucket from variable",
			hcl:  "terraform {\n backend \"s3\" {\n bucket = var.bucket\n key = \"a/b\"\n }\n}",
			want: BackendConfig{Type: "s3", Bucket: "unknown", Key: "a_b"},
		},
		{
			name: "s3 key from function",
			hcl:  "terraform {\n backend \"s3\" {\n bucket = \"b\"\n key = format(\"%s/x\", \"a\")\n }\n}",
			want: BackendConfig{Type: "s3", Bucket: "b", Key: "a_x"},
		},
		{
			name: "s3 non-string value",
			hcl:  "terraform {\n backend \"s3\" {\n bucket = 5\n key = null\n }\n}",
			want: BackendConfig{Type: "s3", Bucket: "unknown", Key: "unknown"},
		},
		{
			name: "cloud org and workspace from variables",
			hcl:  "terraform {\n cloud {\n organization = var.org\n workspaces {\n name = local.ws\n }\n }\n}",
			want: BackendConfig{Type: "workspace", Organization: "unknown", Workspace: "unknown"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(tt.hcl), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := NewParser(dir).ParseBackend()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.name == "s3 key from function" {
				// format() has no function table in a nil eval context, so it is
				// unresolved rather than evaluated.
				tt.want.Key = "unknown"
			}
			if *cfg != tt.want {
				t.Errorf("got %+v, want %+v", *cfg, tt.want)
			}
		})
	}
}

func TestModuleVersion(t *testing.T) {
	tests := []struct {
		name string
		e    moduleEntry
		want string
	}{
		{"registry", moduleEntry{Key: "vpc", Source: "registry.terraform.io/x/y/aws", Version: "1.2.3"}, "1.2.3"},
		{"local ./", moduleEntry{Key: "a", Source: "./modules/a"}, "local"},
		{"local ../", moduleEntry{Key: "a", Source: "../modules/a"}, "local"},
		{"git with tag", moduleEntry{Key: "a", Source: "git::https://github.com/o/r.git?ref=v1.4.0"}, "v1.4.0"},
		{"git ref then more params", moduleEntry{Key: "a", Source: "git::https://github.com/o/r.git?ref=abc123&depth=1"}, "abc123"},
		{"git without ref", moduleEntry{Key: "a", Source: "git::https://github.com/o/r.git"}, "unpinned"},
		{"github shorthand no ref", moduleEntry{Key: "a", Source: "github.com/o/r"}, "unpinned"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := moduleVersion(tt.e); got != tt.want {
				t.Errorf("moduleVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseProviders_Constraints(t *testing.T) {
	dir := t.TempDir()
	lock := `provider "registry.terraform.io/hashicorp/aws" {
  version     = "5.82.2"
  constraints = "~> 5.82"
}
`
	if err := os.WriteFile(filepath.Join(dir, ".terraform.lock.hcl"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	provs, err := NewParser(dir).ParseProviders()
	if err != nil || len(provs) != 1 {
		t.Fatalf("got %v, %v", provs, err)
	}
	if provs[0].Version != "5.82.2" || provs[0].Constraint != "~> 5.82" {
		t.Errorf("unexpected provider %+v", provs[0])
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Mirrors a real init: root declares registry module "vpc" (~> 5.0) and a
// local module "app"; vpc ships a local submodule "sg" and itself declares a
// registry module "db" without any version constraint.
func TestParseModules_PinStatusAndInheritance(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.tf"), `
module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.0"
}
module "app" { source = "./modules/app" }
module "pinned" {
  source  = "terraform-aws-modules/s3-bucket/aws"
  version = "4.1.0"
}
module "dyn" {
  source  = "terraform-aws-modules/iam/aws"
  version = var.iam_version
}
`)
	writeFile(t, filepath.Join(dir, ".terraform/modules/vpc/main.tf"), `
module "sg" { source = "./modules/sg" }
module "db" {
  source = "terraform-aws-modules/rds/aws"
}
`)
	mj := `{"Modules":[
	{"Key":"","Source":"","Dir":"."},
	{"Key":"vpc.sg","Source":"./modules/sg","Dir":".terraform/modules/vpc/modules/sg"},
	{"Key":"vpc","Source":"registry.terraform.io/terraform-aws-modules/vpc/aws","Version":"5.1.0","Dir":".terraform/modules/vpc"},
	{"Key":"vpc.db","Source":"registry.terraform.io/terraform-aws-modules/rds/aws","Version":"6.0.0","Dir":".terraform/modules/vpc.db"},
	{"Key":"app","Source":"./modules/app","Dir":"modules/app"},
	{"Key":"pinned","Source":"registry.terraform.io/terraform-aws-modules/s3-bucket/aws","Version":"4.1.0","Dir":".terraform/modules/pinned"},
	{"Key":"dyn","Source":"registry.terraform.io/terraform-aws-modules/iam/aws","Version":"6.0.0","Dir":".terraform/modules/dyn"}
]}`
	writeFile(t, filepath.Join(dir, ".terraform/modules/modules.json"), mj)

	mods, err := NewParser(dir).ParseModules()
	if err != nil {
		t.Fatal(err)
	}
	type want struct{ version, constraint, pin string }
	wants := map[string]want{
		"vpc":    {"5.1.0", "~> 5.0", PinRange},
		"vpc.sg": {"5.1.0", "~> 5.0", PinRange}, // local inside vpc: as pinned as vpc
		"vpc.db": {"6.0.0", "", PinUnpinned},    // inner module with no version constraint
		"app":    {"local", "", PinLocal},
		"pinned": {"4.1.0", "4.1.0", PinExact},
		"dyn":    {"6.0.0", unresolved, pinNotChecked},
	}
	if len(mods) != len(wants) {
		t.Fatalf("got %d modules, want %d: %+v", len(mods), len(wants), mods)
	}
	for _, m := range mods {
		w := wants[m.Name]
		if m.Version != w.version || m.Constraint != w.constraint || m.PinStatus != w.pin {
			t.Errorf("%s: got {%s %q %s}, want {%s %q %s}", m.Name, m.Version, m.Constraint, m.PinStatus, w.version, w.constraint, w.pin)
		}
	}
}

func TestParseModules_GitPinStatus(t *testing.T) {
	dir := t.TempDir()
	sha := "0123456789abcdef0123456789abcdef01234567"
	mj := `{"Modules":[
	{"Key":"","Source":"","Dir":"."},
	{"Key":"tag","Source":"git::https://github.com/o/r.git?ref=v1.4.0","Dir":"x"},
	{"Key":"sha","Source":"git::https://github.com/o/r.git?ref=` + sha + `","Dir":"x"},
	{"Key":"branch","Source":"git::https://github.com/o/r.git?ref=main","Dir":"x"},
	{"Key":"none","Source":"git::https://github.com/o/r.git","Dir":"x"},
	{"Key":"archive","Source":"https://example.com/mod.zip","Dir":"x"}
]}`
	writeFile(t, filepath.Join(dir, ".terraform/modules/modules.json"), mj)
	mods, err := NewParser(dir).ParseModules()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"tag": PinExact, "sha": PinExact, "branch": PinUnpinned, "none": PinUnpinned, "archive": PinUnpinned}
	for _, m := range mods {
		if m.PinStatus != want[m.Name] {
			t.Errorf("%s: pin %s, want %s", m.Name, m.PinStatus, want[m.Name])
		}
	}
}

func TestClassifyConstraint(t *testing.T) {
	tests := map[string]string{
		"":              PinUnpinned,
		"  ":            PinUnpinned,
		"5.1.2":         PinExact,
		"= 5.1.2":       PinExact,
		"=5.1.2":        PinExact,
		"1.0.0-beta.1":  PinExact,
		"~> 5.0":        PinRange,
		"~> 5.1.2":      PinRange,
		">= 1.0":        PinRange,
		">= 1.0, < 2.0": PinRange,
		"< 3":           PinRange,
		"!= 1.2.3":      PinRange,
		"5.1":           PinRange, // partial version is not a fixed release
		unresolved:      pinNotChecked,
	}
	for in, want := range tests {
		if got := classifyConstraint(in); got != want {
			t.Errorf("classifyConstraint(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParseProviders_PinStatus(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".terraform.lock.hcl"), `
provider "registry.terraform.io/hashicorp/aws" {
  version     = "5.82.2"
  constraints = "~> 5.82"
}
provider "registry.terraform.io/hashicorp/random" {
  version     = "3.6.0"
  constraints = "3.6.0"
}
provider "registry.terraform.io/hashicorp/null" {
  version = "3.2.4"
}
`)
	provs, err := NewParser(dir).ParseProviders()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"aws": PinRange, "random": PinExact, "null": PinUnpinned}
	for _, pr := range provs {
		if pr.PinStatus != want[pr.Name] {
			t.Errorf("%s: pin %s, want %s", pr.Name, pr.PinStatus, want[pr.Name])
		}
	}
}

func TestParseBackend_TFJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "backend.tf.json"), `{"terraform":{"backend":{"s3":{"bucket":"json-bucket","key":"a/b/c.tfstate"}}}}`)
	cfg, err := NewParser(dir).ParseBackend()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Type != "s3" || cfg.Bucket != "json-bucket" || cfg.Key != "a_b_c.tfstate" {
		t.Errorf("unexpected backend from tf.json: %+v", cfg)
	}
}

func TestModuleCalls_TFJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "mods.tf.json"), `{"module":{"vpc":{"source":"terraform-aws-modules/vpc/aws","version":"5.1.0"}}}`)
	calls := moduleCalls(dir)
	if calls["vpc"].Version != "5.1.0" || calls["vpc"].Source != "terraform-aws-modules/vpc/aws" {
		t.Errorf("unexpected calls: %+v", calls)
	}
}

func TestParseBackend_IdentityFallback(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.tf"), `resource "null_resource" "a" {}`)

	cfg, err := NewParser(dir).WithIdentity("payments-service").ParseBackend()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Type != "local" || cfg.Workspace != "payments-service" {
		t.Errorf("identity should name the workspace when there is no backend, got %+v", cfg)
	}
}

func TestParseBackend_BackendWinsOverIdentity(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.tf"), "terraform {\n backend \"s3\" {\n bucket = \"b\"\n key = \"k\"\n }\n}")

	cfg, err := NewParser(dir).WithIdentity("payments-service").ParseBackend()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Type != "s3" || cfg.Bucket != "b" || cfg.Key != "k" {
		t.Errorf("a real backend must take precedence over --repo, got %+v", cfg)
	}
}
