# Using tfwatch with security and risk tooling

tfwatch publishes metrics to an OpenTelemetry backend. That is deliberately the only interface: whatever your backend can query, alert on or export, you can use for risk and impact analysis. This page shows common patterns. The examples are illustrative; adapt names and thresholds to your setup.

## What you get to work with

One gauge, `terraform_dependency_version`, with the version, declared constraint, pin status, workspace, phase and Terraform version as labels. See [metrics.md](metrics.md).

## Alert on loose or unpinned dependencies

A Prometheus alerting rule (the same idea works in any backend with alerting):

```yaml
groups:
  - name: tfwatch
    rules:
      - alert: UnpinnedTerraformModule
        expr: terraform_dependency_version{type="module", pin_status="unpinned", phase="apply"}
        for: 1h
        labels:
          severity: warning
        annotations:
          summary: "Unpinned module {{ $labels.dependency_name }} in {{ $labels.backend_workspace }}"
```

Because tfwatch pushes once per run, add an expiry to your collector so old series do not alert forever; see [Staleness](metrics.md#staleness).

## Impact analysis: where is this version?

When a module or provider version is in question, one query scopes it:

```promql
count by (backend_workspace) (
  terraform_dependency_version{type="provider", dependency_name="aws", dependency_version="5.82.2"}
)
```

Coverage is the limit: a workspace only appears if tfwatch runs after its applies.

## Feed the data to other tools

tfwatch does not write JSON, CSV or an SBOM itself. If your tool cannot read your metrics backend, export from the backend. With Prometheus, for example:

```bash
curl -s 'http://prometheus:9090/api/v1/query' \
  --data-urlencode 'query=terraform_dependency_version{pin_status=~"range|unpinned"}' \
| jq -r '.data.result[].metric
         | [.backend_workspace, .type, .dependency_name, .dependency_version, .dependency_constraint, .pin_status]
         | @csv'
```

The CSV can be loaded into a spreadsheet, a CMDB, a risk register or a security tool's import. Other backends have their own query APIs.

If you would like a native JSON or CycloneDX output, or a ready-made integration with a specific tool, please say so in [Discussions](https://github.com/yashn3yx/tfwatch/discussions).

## What it does not do

It does not match versions against vulnerability data, verify signatures or hashes, or read Terraform state. See [How tfwatch compares](comparison.md).
