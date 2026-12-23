# Design

This document covers the architectural decisions behind tfwatch: how backends are detected, why the metric format uses a single gauge, and how the label schema is structured.

## Architecture

tfwatch is a single-binary CLI tool. It reads Terraform configuration files, resolves dependencies, and publishes them as OpenTelemetry metrics.

```
┌─────────────┐     ┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│  .tf files   │────▶│   Parser    │────▶│  Collector   │────▶│ OTEL gRPC   │
│  .lock.hcl   │     │  (HCL v2)  │     │  (SDK Gauge) │     │  Endpoint   │
│  modules.json│     └─────────────┘     └──────────────┘     └─────────────┘
└─────────────┘
```

### Components

**Parser** (`parser.go`) — Reads Terraform files using the HashiCorp HCL v2 library. Responsible for:
- Scanning `*.tf` files for `terraform {}` blocks to detect the backend
- Reading `.terraform/modules/modules.json` for module versions
- Reading `.terraform.lock.hcl` for provider versions
- Running `terraform init` automatically if lock files are missing

**Collector** (`collector.go`) — Creates an OpenTelemetry `Int64Gauge` and records one data point per dependency with labels describing the source repo, backend, and version.

**Main** (`main.go`) — Wires the parser and collector together. Handles flag parsing, OTEL SDK initialization (with gRPC exporter), and the `--list` mode for local debugging.

## Backend Auto-Detection

tfwatch scans all `*.tf` files in the target directory for `terraform {}` blocks. It checks for two backend types in order:

1. **Terraform Cloud / Enterprise** — looks for a `cloud {}` block:
   ```hcl
   terraform {
     cloud {
       organization = "acme-corp"
       workspaces { name = "production" }
     }
   }
   ```
   Extracts `organization` and `workspaces.name`. Sets `backend_type = "workspace"`.

2. **S3** — looks for a `backend "s3" {}` block:
   ```hcl
   terraform {
     backend "s3" {
       bucket = "my-state"
       key    = "prod/vpc/terraform.tfstate"
     }
   }
   ```
   Extracts `bucket` and `key`. The key is normalized by replacing `/` with `_` to produce cleaner label values (e.g., `prod_vpc_terraform.tfstate`). Sets `backend_type = "s3"`.

If neither is found (local state, or a backend tfwatch does not model such as `gcs`), the repo is reported with `backend_type = "local"` and the directory name as the workspace, so its dependencies are still visible. If the user passes `--repo`, that value names the workspace; otherwise the directory name is used and a warning asks for `--repo`.

### Identity

By default a workspace is identified by its backend (`backend_org` + `backend_workspace`). tfwatch does not guess a repository from git remotes, which are unreliable in CI checkouts. Users who want an explicit repo/application name pass `--repo` (or `TFWATCH_REPO`), for example from a pipeline input. A recognised backend always wins for `backend_*` labels; `--repo` only adds the `repo` label there. Non-literal values (for example `bucket = var.bucket`) cannot be resolved statically and are reported as `unknown`. Both `*.tf` and `*.tf.json` files are read.

The first match wins — if a file has both `cloud {}` and `backend "s3" {}`, the cloud block takes precedence. This matches Terraform's own behavior where `cloud {}` overrides legacy backend blocks.

### Why auto-detect?

Requiring users to pass `--backend-type`, `--org`, `--workspace` flags would add friction and create opportunities for mismatch between flags and actual config. By reading the same `.tf` files that Terraform reads, tfwatch stays in sync automatically.

## Metric Format

### One gauge, many labels

tfwatch emits a single metric: `terraform_dependency_version` (Int64Gauge, value always `1`).

All version and context information is encoded in labels rather than in the metric value. This was a deliberate choice:

- **Semver is not a number.** Version strings like `5.1.2` don't work as gauge values — you can't average or sum them meaningfully. Encoding version as a label preserves the full string.
- **One metric simplifies querying.** Instead of separate metrics for modules vs providers (or per-backend), a single metric with `type`, `backend_type`, etc. lets you slice any way you want with label selectors.
- **Cardinality is bounded.** Each unique combination of (repo, dependency, version) is one time series. For a typical org with 50 repos and ~10 dependencies each, that's ~500 series — well within Prometheus limits.

### Why gauge and not counter?

A counter would require tracking "new versions" over time. tfwatch is a point-in-time scanner — it reports what's deployed right now. A gauge with value `1` means "this dependency exists at this version in this repo." When a version changes a new series appears; the old one remains until the collector's `metric_expiration` passes (see Staleness in [docs/metrics.md](docs/metrics.md)).

## Label Schema

| Label | Source | Purpose |
|-------|--------|---------|
| `backend_type` | Parsed from `.tf` / `.tf.json` | `workspace`, `s3`, or `local` (no recognised backend) |
| `backend_org` | `organization` or `bucket` | Group by org/account |
| `backend_workspace` | `workspaces.name` or `key` | Identify the specific deployment |
| `repo` | `--repo` / `$TFWATCH_REPO` | Optional repo or application identifier chosen by the user |
| `phase` | `--phase` flag | Separate plan-time from apply-time scans |
| `type` | Derived | `module` or `provider` |
| `dependency_name` | Module key or provider basename | Human-readable short name |
| `dependency_source` | Registry path | Full source for disambiguation |
| `dependency_version` | Lock file / modules.json | The resolved version string |
| `dependency_constraint` | `.tf` module block / lock file | The constraint as declared |
| `pin_status` | Derived | `exact`, `range`, `unpinned`, `local` — see [docs/metrics.md](docs/metrics.md) |
| `terraform_version` | `terraform version -json` | Track Terraform CLI drift |

### Unified org/workspace labels

Both `backend_org` and `backend_workspace` are used regardless of backend type. For Terraform Cloud, org = organization and workspace = workspace name. For S3, org = bucket and workspace = normalized key. This allows queries like `{backend_org="acme-corp"}` to work across backend types without knowing which backend a repo uses.

## Dependency Resolution

### Modules

Modules are read from `.terraform/modules/modules.json`, which Terraform generates during `init`. This file contains the resolved source and version for every module in the configuration, including nested ones (keys like `vpc.sg`). The root module entry (empty `Key`) is skipped.

modules.json does not record the *constraint* a module was called with. tfwatch reads it from the `module "x" {}` block in the calling module's own source (`Dir` of the parent entry), so inner modules get their real constraint too. Local-path submodules inherit their parent's version and pin status; git modules use their `ref=`.

### Providers

Providers are read from `.terraform.lock.hcl`, also generated during `init`. This file uses HCL syntax with `provider` blocks containing the registry source path and resolved version. The provider's short name is derived from the last segment of the source path (e.g., `registry.terraform.io/hashicorp/aws` → `aws`).

### Auto-init

If `.terraform.lock.hcl` is missing, tfwatch runs `terraform init` automatically. This ensures the tool works on fresh clones without requiring users to remember a setup step. In CI/CD pipelines, init typically runs before tfwatch anyway.
