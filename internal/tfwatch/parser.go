package tfwatch

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/zclconf/go-cty/cty"
)

// BackendConfig describes the detected Terraform backend (cloud or s3).
type BackendConfig struct {
	Type         string // "workspace" or "s3"
	Organization string // cloud backend: tf_org
	Workspace    string // cloud backend: workspace name
	Bucket       string // s3 backend: bucket name
	Key          string // s3 backend: normalized key (slashes → underscores)
}

// Parser reads Terraform configuration and generated files from a directory.
type Parser struct {
	directory string
	identity  string // user-supplied identifier, used when no backend is found
}

// WithIdentity sets a user-supplied identifier (e.g. repo or application name).
// It is used as the workspace identity when no cloud or s3 backend is found,
// instead of guessing from the directory name.
func (p *Parser) WithIdentity(id string) *Parser {
	p.identity = id
	return p
}

// NewParser returns a Parser rooted at the given directory.
func NewParser(directory string) *Parser {
	return &Parser{directory: directory}
}

// modulesJSON matches the structure of .terraform/modules/modules.json
type modulesJSON struct {
	Modules []moduleEntry `json:"Modules"`
}

type moduleEntry struct {
	Key     string `json:"Key"`
	Source  string `json:"Source"`
	Version string `json:"Version"`
	Dir     string `json:"Dir"`
}

// unresolved is the label value used when a configuration value is not a
// literal string (for example a variable or local reference).
const unresolved = "unknown"

// stringAttr evaluates an attribute expression without a variable context and
// returns its string value. ok is false when the expression is not a literal
// string (variable reference, function call, null, non-string type, ...).
func stringAttr(attrs hcl.Attributes, name string) (value string, present, ok bool) {
	attr, found := attrs[name]
	if !found {
		return "", false, false
	}
	val, diags := attr.Expr.Value(nil)
	if diags.HasErrors() || val.IsNull() || !val.IsKnown() || val.Type() != cty.String {
		return "", true, false
	}
	return val.AsString(), true, true
}

// literalOrUnresolved returns the literal string for name, unresolved when the
// attribute exists but cannot be evaluated statically, and "" when absent.
func literalOrUnresolved(attrs hcl.Attributes, name string) string {
	v, present, ok := stringAttr(attrs, name)
	switch {
	case ok:
		return v
	case present:
		return unresolved
	default:
		return ""
	}
}

// needsInit checks whether terraform init has been run by looking for generated files.
func (p *Parser) needsInit() bool {
	lockFile := filepath.Join(p.directory, ".terraform.lock.hcl")
	if _, err := os.Stat(lockFile); os.IsNotExist(err) {
		return true
	}
	return false
}

// runInit runs terraform init in the configured directory.
func (p *Parser) runInit() error {
	fmt.Printf("Running terraform init in %s...\n", p.directory)
	cmd := exec.Command("terraform", "init", "-input=false", "-backend=false")
	cmd.Dir = p.directory
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// EnsureInit runs terraform init if generated files are missing.
func (p *Parser) EnsureInit() error {
	if !p.needsInit() {
		return nil
	}
	return p.runInit()
}

// ParseModules reads .terraform/modules/modules.json (created by terraform init)
// and returns all non-root module entries. Returns empty slice if the file doesn't exist.
func (p *Parser) ParseModules() ([]Module, error) {
	path := filepath.Join(p.directory, ".terraform", "modules", "modules.json")

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("Warning: %s not found", path)
			return nil, nil
		}
		return nil, err
	}

	var mj modulesJSON
	if err := json.Unmarshal(data, &mj); err != nil {
		return nil, err
	}

	resolved := p.resolveModules(mj.Modules)

	var modules []Module
	for _, entry := range mj.Modules {
		// Skip root entry
		if entry.Key == "" {
			continue
		}
		r := resolved[entry.Key]
		modules = append(modules, Module{
			Name:       entry.Key,
			Source:     redactSource(entry.Source),
			Version:    r.Version,
			Constraint: r.Constraint,
			PinStatus:  r.PinStatus,
		})
	}

	return modules, nil
}

// ParseProviders reads .terraform.lock.hcl (created by terraform init)
// and extracts provider source + version using the HCL parser.
// Returns empty slice if the file doesn't exist.
func (p *Parser) ParseProviders() ([]Provider, error) {
	path := filepath.Join(p.directory, ".terraform.lock.hcl")

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("Warning: %s not found", path)
			return nil, nil
		}
		return nil, err
	}

	parser := hclparse.NewParser()
	f, diag := parser.ParseHCL(data, path)
	if diag.HasErrors() {
		return nil, diag
	}

	content, _, diag := f.Body.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "provider", LabelNames: []string{"source"}},
		},
	})
	if diag.HasErrors() {
		return nil, diag
	}

	var providers []Provider
	for _, block := range content.Blocks {
		if len(block.Labels) == 0 {
			continue
		}

		source := block.Labels[0]

		attrs, diag := block.Body.JustAttributes()
		if diag.HasErrors() {
			return nil, fmt.Errorf("provider %q: %w", source, diag)
		}
		version, _, _ := stringAttr(attrs, "version")
		constraints, _, _ := stringAttr(attrs, "constraints")

		// Derive short name from source path
		parts := filepath.Base(source)

		providers = append(providers, Provider{
			Name:       parts,
			Source:     source,
			Version:    version,
			Constraint: constraints,
			PinStatus:  classifyConstraint(constraints),
		})
	}

	return providers, nil
}

// ParseBackend scans *.tf files in the directory for terraform {} blocks
// and auto-detects the backend type (cloud or s3).
func (p *Parser) ParseBackend() (*BackendConfig, error) {
	files, _ := loadFiles(hclparse.NewParser(), p.directory)
	for _, f := range files {
		content, _, diag := f.Body.PartialContent(&hcl.BodySchema{
			Blocks: []hcl.BlockHeaderSchema{
				{Type: "terraform"},
			},
		})
		if diag.HasErrors() || len(content.Blocks) == 0 {
			continue
		}

		for _, tfBlock := range content.Blocks {
			if cfg := p.parseCloudBlock(tfBlock); cfg != nil {
				return cfg, nil
			}
			if cfg := p.parseS3Backend(tfBlock); cfg != nil {
				return cfg, nil
			}
		}
	}

	// No cloud or s3 backend: local state, or a backend type tfwatch does not
	// model (gcs, azurerm, ...). Report it instead of refusing. The user-supplied
	// identity names the workspace; without one the directory name is a weak
	// stand-in, so say so.
	if p.identity != "" {
		return &BackendConfig{Type: "local", Workspace: p.identity}, nil
	}
	name := filepath.Base(p.directory)
	if abs, err := filepath.Abs(p.directory); err == nil {
		name = filepath.Base(abs)
	}
	log.Printf("Warning: no cloud or s3 backend found in %s; using directory name %q as the workspace. Pass --repo (or set TFWATCH_REPO) to give it a stable identity", p.directory, name)
	return &BackendConfig{Type: "local", Workspace: name}, nil
}

func (p *Parser) parseCloudBlock(tfBlock *hcl.Block) *BackendConfig {
	content, _, diag := tfBlock.Body.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "cloud"},
		},
	})
	if diag.HasErrors() || len(content.Blocks) == 0 {
		return nil
	}

	cloudBlock := content.Blocks[0]
	attrs, _ := cloudBlock.Body.JustAttributes()

	org := literalOrUnresolved(attrs, "organization")

	// Parse workspaces {} nested block
	var workspace string
	wsContent, _, _ := cloudBlock.Body.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "workspaces"},
		},
	})
	if wsContent != nil && len(wsContent.Blocks) > 0 {
		wsAttrs, _ := wsContent.Blocks[0].Body.JustAttributes()
		workspace = literalOrUnresolved(wsAttrs, "name")
	}

	return &BackendConfig{
		Type:         "workspace",
		Organization: org,
		Workspace:    workspace,
	}
}

func (p *Parser) parseS3Backend(tfBlock *hcl.Block) *BackendConfig {
	content, _, diag := tfBlock.Body.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "backend", LabelNames: []string{"type"}},
		},
	})
	if diag.HasErrors() || len(content.Blocks) == 0 {
		return nil
	}

	for _, block := range content.Blocks {
		if len(block.Labels) == 0 || block.Labels[0] != "s3" {
			continue
		}

		attrs, _ := block.Body.JustAttributes()

		bucket := literalOrUnresolved(attrs, "bucket")
		key := strings.ReplaceAll(literalOrUnresolved(attrs, "key"), "/", "_")

		return &BackendConfig{
			Type:   "s3",
			Bucket: bucket,
			Key:    key,
		}
	}

	return nil
}

// moduleVersion returns the resolved version for a module entry. Registry
// modules carry a version in modules.json; local and git modules do not, so
// they get a descriptive value instead of an empty label.
func moduleVersion(e moduleEntry) string {
	if e.Version != "" {
		return e.Version
	}
	src := e.Source
	switch {
	case strings.HasPrefix(src, "./"), strings.HasPrefix(src, "../"), e.Source == "":
		return "local"
	case gitRef(src) != "":
		return gitRef(src)
	default:
		return "unpinned"
	}
}
