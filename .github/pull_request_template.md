## What and why

<!-- One or two sentences. Link the issue: "Fixes #123". Non-trivial changes should start from an issue or discussion. -->

## Type

The PR title must follow Conventional Commits, for example `fix: handle a missing lock file` or `docs: clarify --repo`.

- [ ] Bug fix
- [ ] New feature
- [ ] Refactor
- [ ] Documentation
- [ ] CI / tooling

## How it was tested

<!-- The commands you ran and what you saw. Paste real output, not a description of it. -->

## Checklist

- [ ] `make ci` passes locally (lint, tests with 80%+ coverage, build)
- [ ] New or changed behavior has tests that assert the result, not just that the code runs
- [ ] Docs and `--help` text are updated if behavior or flags changed
- [ ] No secrets, tokens, private hostnames or personal data in code, tests, fixtures or screenshots
- [ ] The metric name, label schema and CLI flag names are unchanged (or a maintainer approved the change in the linked issue)
- [ ] No new dependency (or a maintainer approved it in the linked issue)
- [ ] The change is focused: no unrelated edits, reformatting or renames

## AI assistance

Using AI coding tools is fine here. Being honest about it, and owning the result, is required.

- [ ] I did not use AI tools for this change
- [ ] I used AI tools, and I have **read every line**, can explain it, and ran it myself
- [ ] Every new import, package, flag and API in this PR exists and does what the code assumes (I checked, not the tool)
- [ ] I did not weaken or delete a test to make it pass
- [ ] The tests and any output shown here come from real runs

<!-- If AI wrote a significant part, say which tool and what you verified. -->

## Screenshots or output

<!-- Optional: CLI output or a Grafana screenshot. Redact anything private first. -->
