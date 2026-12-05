# Development

ArchAnalyser is a Go backend with a React web interface embedded in a single binary.

## Requirements

- Go (the version in `go.mod`);
- Node.js 24 and npm, for the web interface and the documentation site;
- Docker, for the image.

## Build and test

```bash
go vet ./... && go test ./...                       # backend checks
cd web && npm ci && npm run build && cd ..          # type check and build of the interface, embedded in the binary
go build -o archanalyser ./cmd/archanalyser         # the single binary
```

`npm run build` runs the TypeScript check and the Vite build into `web/dist`, which the Go build embeds (`//go:embed all:dist`). Without a build, the binary has no interface to serve: the placeholder `web/dist/.gitkeep` only keeps the embed valid.

Run the interface with hot reload against a running server:

```bash
./archanalyser serve --addr :8080 --data ./data
cd web && API_PROXY=http://localhost:8080 npm run dev
```

The `data/` directory holds a database, scan results and a master key: it is git-ignored, and so are `archanalyser-report/` and `*.scan.json`.

## Container image

```bash
docker build --build-arg VERSION=dev -t archanalyser:dev .
```

The multi-stage `Dockerfile` builds the interface (Node 24), compiles a static binary (`CGO_ENABLED=0`, version injected with `-X main.version`), and copies it to a distroless non-root image with a health check. The GitHub workflow `image.yml` runs the tests, then publishes `ghcr.io/<owner>/archanalyser` for `linux/amd64` and `linux/arm64` (`latest` on `main`, the version on `v*` tags).

## Documentation site

The pages in `docs/` are plain Markdown. `website/build.mjs` renders them to a static site with a sidebar, for GitHub Pages:

```bash
cd website && npm ci && npm run build      # writes ../site/ (git-ignored)
```

`SITE_BASE` sets the base path (default `/ArchAnalyser/`; use `/` to serve from a root). The workflow `.github/workflows/pages.yml` builds and deploys it when `docs/**` or `website/**` change on `main`. To add a page, create `docs/name.md` starting with an H1 and add it to the navigation list at the top of `website/build.mjs`. Use `.md` links between pages: the build turns them into `.html`.

## Code layout

- `cmd/archanalyser`: command-line entry point (`serve`, `scan`, `permissions`, `admin`, `mcp`, `healthcheck`, `version`).
- `internal/awsx`: AWS credentials, role assumption and recording of every API call.
- `internal/catalog`: IAM actions used, their explanations, managed-policy coverage, role template.
- `internal/collect`: one collector per AWS service family.
- `internal/analyze`: reference resolution, network reachability, programs and environments, flows, checks, compliance, recommendations.
- `internal/engine`: a complete scan, shared by the command line and the server.
- `internal/view`: diagrams of a scan (scopes, levels, contracted paths, containers), outline, resource details, search.
- `internal/tables`: tables and security group matrix, shared by the explorer and the exports.
- `internal/export`: Excel workbook, Markdown with Mermaid, HTML document, architecture dossier.
- `internal/diff`: comparison of two scans, or of two environments of a program.
- `internal/ai`: assistant providers (Bedrock, Anthropic, OpenAI-compatible, Ollama) and the tool-calling loop.
- `internal/report`: JSON and HTML output.
- `internal/server`: HTTP API, sign-in, roles, settings, audit, assistant, OpenAPI description, MCP server.
- `internal/store`: SQLite database and migrations.
- `internal/scanner`: background scans, connection tests, scan files.
- `internal/secret`, `internal/totp`, `internal/mailer`, `internal/i18n`: encryption, 2-step verification, e-mail, server texts.
- `web/`: React interface (Vite, Tailwind, React Flow, ELK), embedded in the binary. AWS icons: see `web/src/icons/aws/README.md`.
- `deploy/`: AWS CloudFormation template (ECS Fargate, ALB, EFS) and CI examples; `Dockerfile` and `compose.yaml` at the root.
- `docs/` and `website/`: this documentation and its site generator.

## Conventions

- Keep the scanner **read-only** and metadata-only: see [Security](security.md).
- Interface texts exist in all nine languages (English, French, Italian, German, Spanish, Portuguese, Russian, Arabic, Chinese).
- Do not commit secrets, scan results or the data directory.
- Before a pull request, run the checks above and read [CONTRIBUTING.md](https://github.com/drslid/ArchAnalyser/blob/main/CONTRIBUTING.md).
