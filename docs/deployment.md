# Deployment Guide

## Local Observability Stack

tfwatch ships with a Docker Compose stack that includes an OTEL Collector, Prometheus, and Grafana with a pre-built dashboard.

### Start the stack

```bash
docker compose -f deploy/docker-compose.yml up -d
```

This provisions:
- **OTEL Collector** on `localhost:4317` — receives metrics from tfwatch
- **Prometheus** on `localhost:9090` — stores and queries metrics
- **Grafana** on `localhost:3000` — pre-loaded dashboard for browsing dependencies

### Run tfwatch

```bash
# Scan current directory
tfwatch

# Scan a specific repo
tfwatch --dir ./infra/prod

# Tag metrics with the pipeline phase
tfwatch --dir ./infra/prod --phase apply
```

### Stop the stack

```bash
docker compose -f deploy/docker-compose.yml down
```

## Sending to any OTLP backend

tfwatch emits standard OTLP metrics, so it is not tied to Prometheus or Grafana: anything that accepts OTLP works (an OpenTelemetry Collector, Grafana Cloud, Datadog, New Relic, Honeycomb, ...). Prometheus is just what the local demo stack uses.

Two transports are supported: `--otel-protocol grpc` (default) and `--otel-protocol http` (OTLP/HTTP protobuf, which is often easier through proxies and locked-down CI).

tfwatch honors the standard OpenTelemetry environment variables, so backends that need authentication work without any tfwatch-specific flags:

| Variable | Purpose |
|----------|---------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` / `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Endpoint (used when `--otel-endpoint` is not given). An `https://` URL turns TLS on |
| `OTEL_EXPORTER_OTLP_PROTOCOL` / `OTEL_EXPORTER_OTLP_METRICS_PROTOCOL` | `grpc` or `http/protobuf` (used when `--otel-protocol` is not given) |
| `OTEL_EXPORTER_OTLP_HEADERS` | Auth headers, e.g. `Authorization=Bearer <token>` or `api-key=<key>` |
| `OTEL_EXPORTER_OTLP_CERTIFICATE` | Custom CA bundle |
| `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_EXPORTER_OTLP_COMPRESSION` | Timeout (ms) and compression |

Flags win over environment variables. Keep tokens in your CI secret store and pass them through the environment, never on the command line.

```bash
# Generic hosted OTLP/HTTP backend (check your provider's docs for the exact endpoint and header names)
export OTEL_EXPORTER_OTLP_ENDPOINT="https://otlp.example.com"
export OTEL_EXPORTER_OTLP_PROTOCOL="http/protobuf"
export OTEL_EXPORTER_OTLP_HEADERS="Authorization=Bearer ${OTLP_TOKEN}"
tfwatch --dir ./infra --phase apply
```

tfwatch warns when it is about to send without TLS to a non-local endpoint. Inventory data (repo, bucket and state-key names) is sensitive; prefer TLS.

If the endpoint is unreachable tfwatch exits non-zero after the export timeout instead of reporting success. Decide in your pipeline whether that should fail the job (for example `continue-on-error: true` on the tfwatch step).

## CI/CD Integration

tfwatch is a single binary with no runtime dependencies, making it easy to run in CI pipelines.

### GitHub Actions

```yaml
name: tfwatch
on:
  push:
    branches: [main]

jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Install tfwatch
        run: go install github.com/yashn3yx/tfwatch/cmd/tfwatch@latest

      - name: Terraform apply
        run: terraform -chdir=infra apply -auto-approve

      # Runs only if apply succeeded, in the same job so init artifacts are present.
      - name: Publish dependency inventory
        env:
          OTEL_EXPORTER_OTLP_ENDPOINT: ${{ secrets.OTEL_ENDPOINT }}
          OTEL_EXPORTER_OTLP_HEADERS: ${{ secrets.OTEL_HEADERS }}
        run: tfwatch --dir ./infra --phase apply
```

### When to run it

Run tfwatch **immediately after `terraform apply`, in the same job and working directory**. tfwatch reads the files Terraform itself used for that run (`.terraform.lock.hcl`, `.terraform/modules/modules.json` and the `.tf` sources), so running it right after a successful apply reflects the versions Terraform resolved for that run, with no chance for the files to change in between. Running it before apply is also supported (`--phase plan`), which is useful for catching a loose pin before it ships.

tfwatch does not read Terraform state, so it cannot prove an apply succeeded. Gate the step on the apply result (the default in most CI systems, where a failed apply stops the job) so only successful applies are recorded.

### Tips

- Use `--phase plan` for PR builds and `--phase apply` for post-apply steps, so queries can separate "proposed" from "applied".
- Make sure `terraform init` has run in the same directory first (a normal apply job already does). If the lock file is missing, tfwatch runs `terraform init -input=false -backend=false` itself.
- For multiple Terraform root modules in one repo, run tfwatch once per directory.

## Environment Variables / Flags Reference

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | `.` | Path to Terraform configuration directory |
| `--phase` | `plan` | Terraform phase: `plan` or `apply` |
| `--otel-endpoint` | `localhost:4317` | OTLP endpoint. When unset, `OTEL_EXPORTER_OTLP_[METRICS_]ENDPOINT` is used if present |
| `--otel-protocol` | `grpc` | `grpc` or `http` (OTLP/HTTP protobuf), or `OTEL_EXPORTER_OTLP_[METRICS_]PROTOCOL` |
| `--otel-insecure` | `true` | Use insecure gRPC connection (disable TLS). A warning is printed when this is used with a non-local endpoint |
| `--repo` | `$TFWATCH_REPO` | Repo or application identifier for the `repo` label. Optional: the backend already identifies the workspace. Set it when there is no cloud/s3 backend, where it also names the workspace |
| `--list` | `false` | Print dependencies to stdout without publishing metrics |
| `--version` | | Print tfwatch version and exit |
