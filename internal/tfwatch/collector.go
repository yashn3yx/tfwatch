package tfwatch

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// CollectorConfig holds the configuration needed by the Collector.
type CollectorConfig struct {
	Directory    string
	Phase        string
	OTELEndpoint string
	Repo         string // user-supplied repo/application identifier (--repo); optional when the backend identifies the workspace
}

// Collector publishes Terraform dependency metrics via OpenTelemetry.
type Collector struct {
	config    CollectorConfig
	gauge     metric.Int64Gauge
	tfVersion string
	repo      string
}

// Module represents a Terraform module dependency.
type Module struct {
	Name       string
	Source     string
	Version    string // resolved version (or git ref / "local" / "unpinned")
	Constraint string // constraint as declared, e.g. "~> 5.0"; "" if none
	PinStatus  string // exact, range, unpinned or local
}

// Provider represents a Terraform provider dependency.
type Provider struct {
	Name       string
	Source     string
	Version    string // locked version from .terraform.lock.hcl
	Constraint string // merged constraint from the lock file; "" if none
	PinStatus  string // exact, range or unpinned
}

// NewCollector creates a Collector with an OTEL gauge metric.
func NewCollector(cfg CollectorConfig) *Collector {
	meter := otel.Meter("tfwatch")

	gauge, err := meter.Int64Gauge(
		"terraform_dependency_version",
		metric.WithDescription("Terraform module and provider dependencies (version in labels)"),
	)
	if err != nil {
		log.Fatalf("Failed to create gauge: %v", err)
	}

	tfVer := getTerraformVersion()

	return &Collector{
		config:    cfg,
		gauge:     gauge,
		tfVersion: tfVer,
		repo:      cfg.Repo,
	}
}

// Collect parses dependencies and publishes them as OTEL metrics.
func (c *Collector) Collect(ctx context.Context) error {
	parser := NewParser(c.config.Directory).WithIdentity(c.config.Repo)

	backend, err := parser.ParseBackend()
	if err != nil {
		return fmt.Errorf("failed to detect backend: %w", err)
	}

	fmt.Printf("\nDirectory:         %s\n", c.config.Directory)
	fmt.Printf("Phase:             %s\n", c.config.Phase)
	fmt.Printf("Backend Type:      %s\n", backend.Type)
	switch backend.Type {
	case "workspace":
		fmt.Printf("Organization:      %s\n", backend.Organization)
		fmt.Printf("Workspace:         %s\n", backend.Workspace)
	case "s3":
		fmt.Printf("S3 Bucket:         %s\n", backend.Bucket)
		fmt.Printf("S3 Key:            %s\n", backend.Key)
	}
	fmt.Printf("Repo:              %s\n", orDash(c.repo))
	fmt.Printf("Terraform Version: %s\n", c.tfVersion)
	fmt.Printf("OTEL Endpoint:     %s\n", c.config.OTELEndpoint)
	fmt.Println()

	if err := parser.EnsureInit(); err != nil {
		return fmt.Errorf("terraform init failed: %w", err)
	}

	modules, err := parser.ParseModules()
	if err != nil {
		return fmt.Errorf("failed to parse modules: %w", err)
	}
	fmt.Printf("Found %d module(s)\n", len(modules))

	providers, err := parser.ParseProviders()
	if err != nil {
		return fmt.Errorf("failed to parse providers: %w", err)
	}
	fmt.Printf("Found %d provider(s)\n\n", len(providers))

	for _, mod := range modules {
		c.publishDependencyMetric(ctx, "module", dep{mod.Name, mod.Source, mod.Version, mod.Constraint, mod.PinStatus}, backend)
	}

	for _, prov := range providers {
		c.publishDependencyMetric(ctx, "provider", dep{prov.Name, prov.Source, prov.Version, prov.Constraint, prov.PinStatus}, backend)
	}

	return nil
}

func backendAttrs(backend *BackendConfig) []attribute.KeyValue {
	var org, ws string
	switch backend.Type {
	case "workspace":
		org = backend.Organization
		ws = backend.Workspace
	case "s3":
		org = backend.Bucket
		ws = backend.Key
	case "local":
		ws = backend.Workspace
	}
	return []attribute.KeyValue{
		attribute.String("backend_type", backend.Type),
		attribute.String("backend_org", org),
		attribute.String("backend_workspace", ws),
	}
}

// dep is the dependency-specific part of a metric data point.
type dep struct {
	name, source, version, constraint, pinStatus string
}

// displayVersion prefixes plain versions with "v" for the console, without
// doubling it for git refs that already have one (v1.2.3) or non-versions
// such as "local" and "unpinned".
func displayVersion(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

func (c *Collector) publishDependencyMetric(ctx context.Context, depType string, d dep, backend *BackendConfig) {
	attrs := backendAttrs(backend)
	attrs = append(attrs,
		attribute.String("repo", c.repo),
		attribute.String("phase", c.config.Phase),
		attribute.String("type", depType),
		attribute.String("dependency_name", d.name),
		attribute.String("dependency_source", d.source),
		attribute.String("dependency_version", d.version),
		attribute.String("dependency_constraint", d.constraint),
		attribute.String("pin_status", d.pinStatus),
		attribute.String("terraform_version", c.tfVersion),
	)

	c.gauge.Record(ctx, 1, metric.WithAttributes(attrs...))
	fmt.Printf("  %s: %s %s  [%s %s]\n", depType, d.name, displayVersion(d.version), d.pinStatus, d.constraint)
}

// ListDependencies parses and prints modules and providers for the given directory.
func ListDependencies(directory string) error {
	parser := NewParser(directory)

	backend, err := parser.ParseBackend()
	if err != nil {
		return fmt.Errorf("failed to detect backend: %w", err)
	}

	fmt.Printf("\nBackend Type:      %s\n", backend.Type)
	switch backend.Type {
	case "workspace":
		fmt.Printf("Organization:      %s\n", backend.Organization)
		fmt.Printf("Workspace:         %s\n", backend.Workspace)
	case "s3":
		fmt.Printf("S3 Bucket:         %s\n", backend.Bucket)
		fmt.Printf("S3 Key:            %s\n", backend.Key)
	}

	if err := parser.EnsureInit(); err != nil {
		return fmt.Errorf("terraform init failed: %w", err)
	}

	modules, err := parser.ParseModules()
	if err != nil {
		return fmt.Errorf("failed to parse modules: %w", err)
	}

	providers, err := parser.ParseProviders()
	if err != nil {
		return fmt.Errorf("failed to parse providers: %w", err)
	}

	if len(modules) > 0 {
		fmt.Println("\nModules:")
		for _, m := range modules {
			fmt.Printf("  %-30s %s @ %s  [%s %s]\n", m.Name, m.Source, m.Version, m.PinStatus, m.Constraint)
		}
	}

	if len(providers) > 0 {
		fmt.Println("\nProviders:")
		for _, p := range providers {
			fmt.Printf("  %-30s %s @ %s  [%s %s]\n", p.Name, p.Source, p.Version, p.PinStatus, p.Constraint)
		}
	}

	if len(modules) == 0 && len(providers) == 0 {
		fmt.Println("\nNo modules or providers found.")
	}

	return nil
}

func getTerraformVersion() string {
	cmd := exec.Command("terraform", "version", "-json")
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}

	var result struct {
		TerraformVersion string `json:"terraform_version"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return "unknown"
	}

	return result.TerraformVersion
}
