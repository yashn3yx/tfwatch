# How tfwatch compares

tfwatch answers one question: **which Terraform module and provider versions do we run, across every repo and workspace, and how tightly is each pinned?** Other tools answer neighbouring questions, and most teams will use several. This page says where each one fits, and where tfwatch is not the right choice.

Statements about other products come from their public documentation as of December 2026. Check the linked pages for current behaviour.

## HCP Terraform and Terraform Enterprise: Explorer

If your workspaces run in HCP Terraform or Terraform Enterprise, start with [Explorer](https://developer.hashicorp.com/terraform/cloud-docs/workspaces/explorer). It is built in and needs no extra tooling.

What its documentation describes:

- Views for workspaces, modules, providers and Terraform versions.
- For modules and providers, each row has a name, source, version, and the workspaces using it.
- An [API](https://developer.hashicorp.com/terraform/cloud-docs/api-docs/explorer), including a CSV export endpoint.
- It shows current state: the docs say HCP Terraform and Terraform Enterprise do not save query results or query history.

Where tfwatch differs:

| | Explorer | tfwatch |
|---|---|---|
| Where it applies | Workspaces in an HCP Terraform or Terraform Enterprise organization | Anything that runs Terraform and produces the usual files: S3 or local backends, any CI runner, as well as HCP |
| History | Current state only, per the docs | Whatever your metrics backend retains, so you can ask what ran last month |
| Fields | Name, source, version, workspaces | Also the declared constraint and a pin status (exact, range, unpinned, local, unknown), backend, phase and Terraform version |
| Alerting and integrations | Not described on the Explorer pages | Whatever your observability and security stack already does with metrics |
| Setup | Built in | A CLI step after apply and an OTLP backend you run |

Use both if you are on HCP Terraform: Explorer for a quick look inside HashiCorp's UI, tfwatch when you want the same inventory next to your other telemetry, across everything that runs Terraform, or with history.

## Renovate and Dependabot

They open pull requests to update dependencies, one repository at a time. tfwatch does not update anything. It reports what is deployed, across repositories, so you can see which ones the update PRs have not reached. Use both.

## tflint

[tflint](https://github.com/terraform-linters/tflint) lints a repository before it runs. Its Terraform ruleset includes rules in this area, for example [`terraform_module_pinned_source`](https://github.com/terraform-linters/tflint-ruleset-terraform/blob/main/docs/rules/terraform_module_pinned_source.md) and [`terraform_required_providers`](https://github.com/terraform-linters/tflint-ruleset-terraform/blob/main/docs/rules/terraform_required_providers.md). If you want a per-repository pin rule in CI today, use tflint. tfwatch reads the resolved result after `terraform init` (including nested modules), and reports it as fleet-wide metrics. A check mode that fails a pipeline is under discussion; see the [roadmap](https://yashn3yx.github.io/tfwatch/roadmap.html).

## Policy engines (OPA, Sentinel) and scanners (Checkov, Trivy)

Policy engines evaluate rules against a plan. Scanners look for misconfigurations and known vulnerabilities. They find problems; tfwatch inventories what you run. They are complementary, and an inventory is what lets you scope a finding from a scanner ("which workspaces run this version?").

## SBOM and dependency-tracking tools

SBOM tools model components and match them against vulnerability data. tfwatch does not produce an SBOM and has no vulnerability database. If you need a CycloneDX or SPDX export, that is a reasonable request: open an issue.

## When tfwatch is not the right tool

- You only need a one-off look inside HCP Terraform: use Explorer.
- You need vulnerability matching today: use an SBOM or scanning tool, and use tfwatch to scope the results.
- You need to detect a tampered provider binary: tfwatch does not verify signatures or hashes.
- You need a per-repository pin rule in CI right now: use tflint.
