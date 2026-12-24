<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="website/assets/images/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="website/assets/images/logo.svg">
    <img src="website/assets/images/logo.svg" alt="tfwatch" width="360">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/yashn3yx/tfwatch/actions/workflows/ci.yml"><img src="https://github.com/yashn3yx/tfwatch/workflows/CI/badge.svg" alt="CI"></a>
  <a href="https://github.com/yashn3yx/tfwatch/actions/workflows/release.yml"><img src="https://github.com/yashn3yx/tfwatch/workflows/Release/badge.svg" alt="Release"></a>
  <a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="License: MIT"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white" alt="Go"></a>
  <a href="https://www.terraform.io/"><img src="https://img.shields.io/badge/Terraform-1.0+-844FBA?logo=terraform" alt="Terraform"></a>
  <a href="https://opentelemetry.io/"><img src="https://img.shields.io/badge/OpenTelemetry-metrics-3C5AFF?logo=opentelemetry&logoColor=white" alt="OpenTelemetry"></a>
  <a href="https://goreportcard.com/report/github.com/yashn3yx/tfwatch"><img src="https://goreportcard.com/badge/github.com/yashn3yx/tfwatch" alt="Go Report Card"></a>
  <a href="https://pkg.go.dev/github.com/yashn3yx/tfwatch"><img src="https://pkg.go.dev/badge/github.com/yashn3yx/tfwatch.svg" alt="Go Reference"></a>
</p>

<p align="center">
  <a href="https://yashn3yx.github.io/tfwatch/"><strong>Website</strong></a> &bull;
  <a href="#quick-start"><strong>Quick Start</strong></a> &bull;
  <a href="#dashboard"><strong>Dashboard</strong></a> &bull;
  <a href="#documentation"><strong>Docs</strong></a> &bull;
  <a href="https://yashn3yx.github.io/tfwatch/roadmap.html"><strong>Roadmap</strong></a> &bull;
  <a href="CONTRIBUTING.md"><strong>Contributing</strong></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="website/assets/images/architecture-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="website/assets/images/architecture-light.svg">
    <img src="website/assets/images/architecture-light.svg" alt="tfwatch architecture — Terraform repos → tfwatch → OpenTelemetry → Observability Platforms" width="100%">
  </picture>
</p>

<p align="center">
  <img src="website/assets/images/demo.gif" alt="Terminal recording: tfwatch --list on a sample Terraform project, with the two unpinned modules highlighted" width="900">
</p>

---

A single-binary, zero-config tool that records every Terraform module and provider version, and how tightly each is pinned, as OpenTelemetry metrics. Run it right after `terraform apply` and ship the result to any OTLP backend.

## Why tfwatch?

A critical vulnerability is found in `terraform-aws-modules/vpc/aws` v5.0.0. Which of your 50+ repos still use it? A provider releases a breaking change. Who's affected?

Without tfwatch, you're grepping through repos one by one. With tfwatch, you query:

```promql
# Which repos still use the vulnerable vpc module version?
terraform_dependency_version{type="module", dependency_name="vpc", dependency_version="5.0.0"}
```

One query. Instant answers. Across every repo, every workspace, every environment.

## Features

- **Pin status** — Every dependency is classified `exact`, `range`, `unpinned`, `local` or `unknown`, with the constraint as declared. Loose pins stand out.
- **Inner modules included** — Nested modules are followed and each constraint is read from the module that calls it. Values that can't be resolved report `unknown` instead of a guess.
- **Module & provider tracking** — Every version, source and constraint across all repos and workspaces.
- **Any OTLP backend** — gRPC or HTTP, with the standard `OTEL_EXPORTER_OTLP_*` variables for endpoints, headers and certificates. Prometheus and Grafana are the demo stack, not a requirement.
- **Backend auto-detection** — Reads your `.tf` files to detect Terraform Cloud or S3 backends. With neither, pass `--repo` to name the workspace.
- **Pre-built dashboard** — A Grafana dashboard with a pin-status donut and a "Not Exactly Pinned" table, provisioned by Docker Compose.
- **Safe by design** — Credentials in module sources are redacted before publishing. tfwatch reads files, not state, and never changes your infrastructure.
- **CI/CD ready** — One static binary. Run it after `terraform apply` with `--phase apply`.

## How It Works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="website/assets/images/flow-dark.svg">
    <img src="website/assets/images/flow.svg" alt="tfwatch flow: scan, detect, parse, publish" width="800">
  </picture>
</p>

```
tfwatch 0.4.1 — Terraform Dependency Tracker

Directory:         ./infra/prod
Phase:             apply
Backend Type:      s3
S3 Bucket:         acme-terraform-state
S3 Key:            prod_vpc_terraform_tfstate
Repo:              -
Terraform Version: 1.9.8
OTEL Endpoint:     localhost:4317

Found 3 module(s)
Found 2 provider(s)

  module: vpc v5.1.2  [exact 5.1.2]
  module: eks v20.5.0  [range >= 20.0]
  module: rds v6.10.0  [exact 6.10.0]
  provider: aws v5.82.2  [range >= 5.0]
  provider: kubernetes v2.35.1  [exact 2.35.1]

Done. Metrics published to localhost:4317
```

## Dashboard

tfwatch ships with a Grafana dashboard, auto-provisioned when you start the local stack. It includes:

- **Stats row** — Total repos, dependencies, unique providers, unique modules
- **Pin Status** — Donut of exact / range / unpinned / local / unknown, and a **Not Exactly Pinned** table listing every range or unpinned dependency with its constraint
- **Backend Types** — Donut chart showing workspace, S3 and local distribution
- **All Dependencies** — Searchable table with every module and provider across all repos
- **Provider Versions** — Focused table for comparing provider versions across repos
- **Module Versions** — Focused table for comparing module versions across repos
- **Filter bar** — Filter by Terraform version, backend type, org, workspace, phase, and dependency type

![Dashboard](website/assets/images/dashboard-pin-status.jpg)

## Quick Start

### 1. Install

```bash
go install github.com/yashn3yx/tfwatch/cmd/tfwatch@latest
```

Or download a pre-built binary for macOS or Linux from [GitHub Releases](https://github.com/yashn3yx/tfwatch/releases) (checksums included), or build from source:

```bash
git clone https://github.com/yashn3yx/tfwatch.git
cd tfwatch
make build
```

### 2. Start the local observability stack

```bash
docker compose -f deploy/docker-compose.yml up -d
```

This starts an OTEL Collector, Prometheus, and Grafana with the dashboard pre-loaded.

### 3. Run tfwatch

```bash
# Run in the current directory
tfwatch

# Or point to a specific repo
tfwatch --dir ./infra/prod
```

### 4. View in Grafana

Open [http://localhost:3000](http://localhost:3000) — the dashboard is automatically available.

## CLI Reference

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `.` (current directory) | Path to Terraform configuration directory |
| `--phase` | `plan` | Terraform phase: `plan` or `apply` |
| `--otel-endpoint` | `localhost:4317` | OTLP endpoint. When unset, `OTEL_EXPORTER_OTLP_[METRICS_]ENDPOINT` is used if present |
| `--otel-protocol` | `grpc` | `grpc` or `http` (OTLP/HTTP protobuf), or `OTEL_EXPORTER_OTLP_[METRICS_]PROTOCOL`. Auth headers and CA certs via the standard `OTEL_EXPORTER_OTLP_*` variables |
| `--otel-insecure` | `true` | Use insecure gRPC connection (disable TLS). A warning is printed when this is used with a non-local endpoint |
| `--repo` | `$TFWATCH_REPO` | Repo or application identifier for the `repo` label. Optional: the backend already identifies the workspace. Set it when there is no cloud/s3 backend, where it also names the workspace |
| `--list` | `false` | Print dependencies to stdout without publishing metrics |
| `--version` | | Print tfwatch version and exit |

## Backends Supported

| Backend | Detected From | Labels |
|---------|--------------|--------|
| **Terraform Cloud / Enterprise** | `cloud {}` block | `backend_org` = organization, `backend_workspace` = workspace name |
| **S3** | `backend "s3" {}` block | `backend_org` = bucket, `backend_workspace` = key (normalized) |
| **Local** (neither above) | no cloud/s3 block | `backend_type` = `local`, `backend_workspace` = the `--repo` value (or the directory name, with a warning) |

## Documentation

| Guide | Description |
|-------|-------------|
| [Deployment](docs/deployment.md) | Local stack setup, cloud provider endpoints, CI/CD integration |
| [Testing](docs/testing.md) | Using example repos, generating sample data, verifying in Grafana |
| [Metrics](docs/metrics.md) | Metric format, all labels, PromQL use cases |
| [How it compares](docs/comparison.md) | HCP Terraform Explorer, Renovate, tflint, scanners and SBOM tools: where each fits |
| [Security and risk tooling](docs/integrations.md) | Alerting, impact analysis and exporting the data to other tools |
| [Background and references](docs/background.md) | Terraform docs, the HashiCorp incident sources and related standards |
| [Architecture](DESIGN.md) | Backend detection, metric format decisions, label schema |
| [Roadmap](https://yashn3yx.github.io/tfwatch/roadmap.html) | What's planned and what's being explored |
| [Security](SECURITY.md) | How to report a vulnerability privately |

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, testing, PR guidelines and the rules for contributions made with AI tools. Questions and ideas are welcome in [Discussions](https://github.com/yashn3yx/tfwatch/discussions).

## License

[MIT](https://opensource.org/licenses/MIT)
