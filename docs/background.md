# Background and references

Context for why dependency visibility matters for Terraform, with primary sources first.

## Terraform's own documentation

- [Dependency lock file](https://developer.hashicorp.com/terraform/language/files/dependency-lock). It records the provider versions and checksums Terraform selected. It currently tracks only providers: HashiCorp's docs say Terraform does not remember version selections for remote modules, so an unconstrained or loosely constrained module can resolve to a newer version on the next `init`. The lock file belongs to the configuration as a whole, so providers required by child modules are recorded in the same file; it is the modules themselves that are not. This is why tfwatch reports a pin status for modules separately from providers.
- [`terraform init`](https://developer.hashicorp.com/terraform/cli/commands/init) (see the section on setting a dependency lockfile mode, which controls whether `init` may change the lock file).
- [Module blocks and version constraints](https://developer.hashicorp.com/terraform/language/block/module).
- [Provider requirements](https://developer.hashicorp.com/terraform/language/providers/requirements).
- [Explorer](https://developer.hashicorp.com/terraform/cloud-docs/workspaces/explorer) and its [API](https://developer.hashicorp.com/terraform/cloud-docs/api-docs/explorer) in HCP Terraform and Terraform Enterprise. See [How tfwatch compares](comparison.md).

## The December 2026 HashiCorp CI incident

HashiCorp published bulletin HCSEC-2026-64 in early December 2026 about unauthorized activity in its CI systems. Accounts differ on details and the investigation was still developing when this page was written, so read HashiCorp's own bulletin first and treat third-party write-ups as analysis.

- HashiCorp security announcements: [HashiCorp security forum](https://discuss.hashicorp.com/c/security/52) (look for HCSEC-2026-64).
- Third-party analysis, with differing emphasis:
  - [Aikido: stolen HashiCorp release keys, users at risk](https://aikido.dev/blog/stolen-hashicorp-release-keys-users-at-risk)
  - [Semgrep: exposure, rotation and the limits of downstream verification](https://semgrep.dev/blog/2026/hashicorp-stolen-signing-keys/)
  - [Cloud Security Alliance: release credentials and signature trust](https://labs.cloudsecurityalliance.org/research/csa-research-note-hashicorp-ci-bot-signing-key-theft-2026121/)
  - [Cloud Security Alliance: HCP Terraform breach and state credentials](https://labs.cloudsecurityalliance.org/research/csa-research-note-hcp-terraform-breach-state-credentials-202/)
  - [Rescana: pin Terraform providers now](https://www.rescana.com/post/hashicorp-ci-breach-puts-release-signing-keys-at-risk-pin-terraform-providers-now)

As reported, HashiCorp said it found no evidence that the signing key itself was compromised; other analysts note that credentials to a signing service can matter even if the key is not exposed. tfwatch takes no position on that. It helps with the question every incident like this raises: which of our workspaces run the affected versions?

## Related projects and standards

- [OpenTelemetry Protocol (OTLP) specification](https://opentelemetry.io/docs/specs/otlp/), the wire format tfwatch uses.
- [SLSA](https://slsa.dev), a framework for supply-chain integrity levels.
- [OpenSSF Scorecard](https://scorecard.dev), automated checks for open-source project security practices.
- [tflint](https://github.com/terraform-linters/tflint), a Terraform linter with rules about pinned sources and provider requirements.
