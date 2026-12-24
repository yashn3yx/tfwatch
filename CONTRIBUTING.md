# Contributing to tfwatch

Thanks for your interest in contributing!

## Getting started

```bash
git clone https://github.com/yashn3yx/tfwatch.git
cd tfwatch
make build
make test
```

## Development workflow

1. Fork the repo and create a branch from `main`
2. Make your changes
3. Run `make lint` to check for lint errors
4. Run `make test` to verify all tests pass
5. Run `make build` to verify the binary compiles
6. Submit a pull request

## Running locally

Start the observability stack:

```bash
make docker-up
```

Publish example repos:

```bash
make publish-examples
```

View metrics at [http://localhost:3000](http://localhost:3000) (Grafana) or [http://localhost:9090](http://localhost:9090) (Prometheus).

## Project structure

```
.
├── main.go             # CLI entrypoint and flag parsing
├── parser.go           # Terraform config parser (backend, modules, providers)
├── collector.go        # OTEL metric collection and publishing
├── doc.go              # Package-level godoc
├── *_test.go           # Tests (table-driven, ~82% coverage)
├── testdata/           # Static test fixtures (HCL, JSON)
├── .golangci.yml       # Linter configuration
├── deploy/             # Docker Compose observability stack
├── examples/           # Sample Terraform repos for testing
└── DESIGN.md           # Architecture and design decisions
```

## Code style

- Run `make lint` before submitting — this runs `golangci-lint` (covers `gofmt`, `go vet`, `staticcheck`, and more)
- Install golangci-lint: `brew install golangci-lint` or see [golangci-lint.run](https://golangci-lint.run/welcome/install/)
- Keep changes focused — one feature or fix per PR
- Add tests for new functionality

## Using AI coding tools

AI tools are welcome here, and so are contributors who use them well. The rule is simple: **you are the author of what you submit.** The tool is not.

Before you open a pull request:

1. **Read every line** and be able to explain it. If you can't, don't submit it.
2. **Run it.** Run `make ci` and the command your change affects, and paste the real output in the PR. Output a tool described to you does not count.
3. **Verify what it invented.** AI tools confidently reference packages, functions, flags and options that do not exist (and attackers register those names). Check every new import, dependency, CLI flag and API against its real documentation. New dependencies need maintainer approval in an issue first.
4. **Keep it small and on topic.** One concern per PR. No drive-by reformatting, renames or "improvements" you were not asked for.
5. **Never weaken a test to get green.** Fix the code, or explain in the PR why the test was wrong.
6. **Start from an issue** for anything beyond a small fix, so we agree on the approach before you write code.
7. **Tick the "AI assistance" box in the PR template** and say what you verified.

Point your tool at [`prompts/CONTEXT.md`](prompts/CONTEXT.md) (architecture and conventions) and [`prompts/GUARDRAILS.md`](prompts/GUARDRAILS.md) (hard boundaries: the stable metric and label names, no state access, no new dependencies, no secrets).

Pull requests that look like unreviewed tool output (large unrelated diffs, invented APIs, no tests, no linked issue, no real run output) may be closed without a detailed review. That is not personal; maintainer time is the scarce resource.

## Reporting issues

Open an issue on GitHub with:
- What you expected to happen
- What actually happened
- Steps to reproduce
- tfwatch version (`tfwatch --version`)
