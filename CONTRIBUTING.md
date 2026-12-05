# Contributing

Thank you for helping. Keep changes small, focused and tested.

## Workflow

1. Create a branch from `main`.
2. Make the smallest coherent change.
3. Add or update tests for changed behaviour.
4. Run the checks below.
5. Open a pull request that explains the behaviour, the risk and how you verified it.

```bash
go vet ./... && go test ./...
cd web && npm ci && npm run build
```

More in the [development guide](docs/development.md).

## Rules

- ArchAnalyser stays **read-only**: no change makes a call that creates, modifies or deletes anything in an AWS account, and no change reads data (objects, items, messages, secret or variable values).
- Do not commit secrets, scan results (`scan.json`, `archanalyser-report/`), the `data/` directory or generated build output.
- New interface texts need all supported languages (English, French, Italian, German, Spanish, Portuguese, Russian, Arabic, Chinese); check Arabic in right-to-left layout.
- Do not claim more than the scan can see, especially in compliance and resilience views.
- Documentation lives in [docs/](docs/) and is published to GitHub Pages: update it with the behaviour it describes.

## Reporting problems

Open an issue with the version (`archanalyser version`), what you did and what you expected. Remove account numbers, IP addresses and keys first. For vulnerabilities, follow [SECURITY.md](SECURITY.md).
