# Metrics Reference

## Metric Format

tfwatch emits a single gauge metric: **`terraform_dependency_version`**

The metric value is always `1`. All version and context information lives in labels, which makes it easy to query and filter in any OTEL-compatible backend.

## Labels

| Label | Description | Example |
|-------|-------------|---------|
| `backend_type` | Backend kind | `workspace`, `s3` |
| `backend_org` | Organization or bucket | `acme-corp`, `my-tf-state` |
| `backend_workspace` | Workspace or key (normalized) | `production`, `prod_vpc_tfstate` |
| `repo` | Repo/application identifier you pass with `--repo` or `$TFWATCH_REPO`; empty if not set | `payments-service` |
| `phase` | Pipeline phase | `plan`, `apply` |
| `type` | Dependency kind | `module`, `provider` |
| `dependency_name` | Name | `vpc`, `aws` |
| `dependency_source` | Registry source | `terraform-aws-modules/vpc/aws` |
| `dependency_version` | Semver version | `5.1.2` |
| `dependency_constraint` | Version constraint as declared (modules: from the `.tf` that calls them, including inner modules; providers: merged constraint from the lock file). Git modules: the ref. Empty if none | `~> 5.0` |
| `pin_status` | How tightly the dependency is pinned (see below) | `exact`, `range`, `unpinned`, `local` |
| `terraform_version` | Terraform CLI version | `1.9.8` |

### `pin_status`

| Value | Meaning |
|-------|---------|
| `exact` | One fixed version (`5.1.2`, `= 5.1.2`; a bare `5.1` means `5.1.0` in Terraform), a git commit SHA, or a git version tag. A tag is reported as exact but can be moved by anyone with push access; only a full commit SHA is immutable |
| `range` | An operator or several clauses (`~> 5.0`, `>= 1.0, < 2.0`) — more than one version is acceptable |
| `unpinned` | No constraint at all, a git branch or missing `ref=`, or an archive URL |
| `local` | A local-path module at the root of the repo (versioned with the repo itself) |
| `unknown` | Could not be determined: the declaring `.tf` file failed to parse or was not found, or the constraint is not a literal (a variable). tfwatch never reports `unpinned` for something it could not read |

A local-path module that lives *inside* another module is as pinned as its parent, so it reports the parent's version, constraint and `pin_status`. For providers, the locked `dependency_version` is always exact; `pin_status` describes what the configuration would *accept*. The lock file merges every module's requirement and clauses are ANDed, so a root pin of `5.2.0` next to a loose `>= 1.0` in an inner module is `exact`: only 5.2.0 can resolve.

`dependency_source` has credentials removed (URL userinfo, and values of `token`, `sshkey`, `password`-style query parameters) before it is published.

`dependency_version` is a resolved value: the registry version, the git ref, `local`, or `unpinned`.

### Staleness

tfwatch is a one-shot push, so a series lives until the collector expires it. After a dependency changes version, the old series stays visible until `metric_expiration` (default 168h in `deploy/otel-collector-config.yaml`; 24h in the dev stack) passes. Set it to a little more than your longest gap between runs per workspace. To avoid double-counting during that window, filter on `phase` and prefer short expirations.

### Cardinality

Each dependency in each workspace is one series (the labels, including the version and constraint, make up its identity). A rough size:

```
series ≈ workspaces × dependencies per workspace × phases published
```

For example, 100 workspaces with 40 dependencies each, publishing only the `apply` phase, is about 4,000 series. Publishing both `plan` and `apply` doubles it. Every version change adds a new series for that dependency until your backend expires the old one, so a short expiry keeps the count close to the live number. Publish only `--phase apply` unless you need plan data.

## Network and security behaviour

- tfwatch **reads files** (`.terraform.lock.hcl`, `.terraform/modules/modules.json`, `*.tf`, `*.tf.json`). It does not read Terraform state and never writes to your configuration or infrastructure.
- With a lock file present, the only network traffic is the OTLP export to the endpoint you configure. It calls `terraform version -json` to fill the `terraform_version` label (`unknown` if Terraform is not installed).
- If the lock file is missing, it runs `terraform init -input=false -backend=false`, which downloads providers and modules but does not touch your backend or state. Run `terraform init` yourself first if you want to control that.
- Credentials in module source URLs (URL user info, and values of token, password or key style query parameters) are removed before publishing. OTLP credentials come from the standard `OTEL_EXPORTER_OTLP_*` variables.

## Use Cases

### Find everything that is not exactly pinned

```promql
terraform_dependency_version{pin_status=~"range|unpinned"}
```

### Unpinned modules, including inner ones, by repo

```promql
count by (repo, dependency_name, dependency_source) (terraform_dependency_version{type="module", pin_status="unpinned"})
```

### Which repos use a given module or provider, at any depth?

```promql
terraform_dependency_version{dependency_source=~".*terraform-aws-modules/vpc/aws.*"}
```


### Find repos using a vulnerable module version

```promql
terraform_dependency_version{type="module", dependency_name="vpc", dependency_version="5.0.0"}
```

### Find repos on a deprecated provider version

```promql
terraform_dependency_version{type="provider", dependency_name="aws", dependency_version!~"6.*"}
```

### Which workspaces use a specific module?

```promql
terraform_dependency_version{type="module", dependency_name="eks"}
```

### Audit all dependencies in production

```promql
terraform_dependency_version{phase="apply", backend_workspace=~".*prod.*"}
```

### Count repos by backend type

```promql
count by (backend_type) (
  count by (backend_type, backend_org, backend_workspace) (terraform_dependency_version)
)
```

### List all unique provider versions in use

```promql
count by (dependency_name, dependency_version) (
  terraform_dependency_version{type="provider"}
)
```

> All of these queries also work as Grafana dashboard filters — use the built-in filter bar to search without writing PromQL.
