<p align="center">
  <img src="docs/assets/logo.svg" alt="ArchAnalyser" width="560">
</p>

<p align="center">
  <strong>Map and review your AWS architecture, read-only.</strong>
  <br>
  Self-hosted in one container: it inventories what the granted permissions allow, redraws the architecture and flags what to fix. It never reads your data.
</p>

<p align="center">
  <a href="https://github.com/drslid/ArchAnalyser/actions/workflows/image.yml"><img src="https://github.com/drslid/ArchAnalyser/actions/workflows/image.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/status-active-1967d2" alt="Status: active">
  <img src="https://img.shields.io/badge/Docker-ready-2496ed?logo=docker&logoColor=white" alt="Docker">
  <img src="https://img.shields.io/badge/platform-amd64%20%7C%20arm64-5f6368" alt="amd64 and arm64">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-188038" alt="MIT License"></a>
</p>

> [!IMPORTANT]
> ArchAnalyser only reads metadata, but its results (account numbers, IP addresses, network rules) describe your infrastructure. Keep the server private: by default it listens on `127.0.0.1` only, and anything wider belongs behind a TLS reverse proxy.

## Quick install

You need a machine with [Docker](https://docs.docker.com/engine/install/) and `curl`. Run this single command:

```bash
curl -fsSL https://raw.githubusercontent.com/drslid/ArchAnalyser/main/install.sh | sh
```

The installer:

1. checks that Docker answers;
2. pulls the published image `ghcr.io/drslid/archanalyser:latest` (amd64 and arm64), or builds it from the sources when it cannot;
3. starts one container with a named data volume, a read-only root file system, no Linux capabilities and `no-new-privileges`;
4. waits until ArchAnalyser answers its health check;
5. prints the address and a one-time **setup code**, valid 24 hours.

At completion you see:

```text
ArchAnalyser is running: http://localhost:8080

  Setup code: XXXX-XXXX-XXXX   (valid 24 hours)

Open the address, enter the code, create the administrator account,
then scan the QR code with an authenticator app (mandatory for administrators).
```

Open the address, enter the code, create the administrator account, then enrol an authenticator app. Run the same command again to update: the container is replaced and the data stays in the volume. A new code: `docker exec archanalyser archanalyser admin setup-code`.

Settings come from the environment, for example `curl … | ARCHANALYSER_PORT=9000 sh`: `ARCHANALYSER_PORT` (8080), `ARCHANALYSER_BIND` (127.0.0.1), `ARCHANALYSER_URL` (the address people open), `ARCHANALYSER_NAME`, `ARCHANALYSER_VOLUME`, `ARCHANALYSER_IMAGE`, `ARCHANALYSER_DOCKER_ARGS`. See the [installation guide](https://drslid.github.io/ArchAnalyser/installation.html).

### Docker Compose

```bash
git clone https://github.com/drslid/ArchAnalyser.git && cd ArchAnalyser
docker compose up -d
docker compose exec archanalyser archanalyser admin setup-code
```

### Command line only

The scan engine works without the web application, from a terminal or a CI pipeline:

```bash
go build -o archanalyser ./cmd/archanalyser

# Local profile, every enabled region: report.html and scan.json in ./archanalyser-report
./archanalyser scan --profile my-profile

# Through a dedicated read-only role
./archanalyser scan --role-arn arn:aws:iam::123456789012:role/ArchAnalyserReadOnly --external-id <id>

# Excel workbook, Markdown (Mermaid) and HTML document of one program
./archanalyser scan --profile my-profile --formats json,xlsx,md,doc --program shop --env PROD --title "Shop"
```

The output folder contains account numbers, IP addresses and network rules: keep it private.

## Screenshots

The screenshots show a demo instance with invented data (the fictional company Acme Cloud); no real account was scanned.

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/02-dashboard.webp"><img src="docs/assets/screenshots/02-dashboard.webp" alt="The home page: latest scans, findings by severity and favourite projects" width="100%"></a>
      <br><sub><b>Home.</b> The latest scans and the findings by severity.</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/04-explorer-diagram.webp"><img src="docs/assets/screenshots/04-explorer-diagram.webp" alt="The explorer drawing a program with a service selected and its details panel" width="100%"></a>
      <br><sub><b>Explorer.</b> A program drawn as an AWS diagram, with the details of the selected service.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/09-compliance.webp"><img src="docs/assets/screenshots/09-compliance.webp" alt="The compliance tab with CIS controls failed and passed" width="100%"></a>
      <br><sub><b>Compliance.</b> CIS, ISO 27001 and DORA controls a scan can check, with the findings as evidence.</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/12-architecture-c4.webp"><img src="docs/assets/screenshots/12-architecture-c4.webp" alt="A C4 containers diagram generated from a scan" width="100%"></a>
      <br><sub><b>Architecture.</b> C4 container view generated from the scan.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/14-accounts-map.webp"><img src="docs/assets/screenshots/14-accounts-map.webp" alt="The accounts map with three AWS accounts and the links between them" width="100%"></a>
      <br><sub><b>Accounts map.</b> The AWS accounts of a space and the links between them.</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/assets/screenshots/17-dark.webp"><img src="docs/assets/screenshots/17-dark.webp" alt="The explorer diagram in the dark theme" width="100%"></a>
      <br><sub><b>Dark theme.</b> The explorer in the dark theme.</sub>
    </td>
  </tr>
</table>

More screens (network path, flow matrix, recommendations, IaC, resilience, decisions, compare, exports, mobile) are in the [tour of the interface](https://drslid.github.io/ArchAnalyser/tour.html).

## What it does

- **Scans read-only.** Inventories compute, network, load balancers, DNS, CloudFront, data stores, security groups, IAM roles and more, in every region you choose, and rebuilds typed links and end-to-end flows (DNS name → CloudFront → load balancer → listener rule → target group → service → database, bucket, secrets).
- **Draws the architecture.** An interactive explorer with official AWS icons: scopes (account, program and environment, entry point, VPC, tag, keywords), three levels of detail, two layouts, a details panel and a step-by-step **network path** check.
- **Finds what to fix.** Ports open to the Internet, entry points without WAF, public databases and buckets, expiring certificates, unhealthy target groups, orphan resources; a **flow matrix** of who may connect to what; **recommendations** for tags and naming; **compliance** controls of CIS AWS Foundations 3.0.0, ISO 27001:2022 and DORA that a scan can check.
- **Says what it could not see.** Missing permissions are listed one by one, with the IAM action, what it would show and the minimal policy to request.
- **Exports.** Excel, HTML document (print as PDF), architecture dossier (Word or HTML), draw.io, PNG, Markdown with Mermaid, Confluence paste, read-only share links, e-mail.
- **Tracks change.** Compares scans and environments; scheduled scans e-mail what changed; optional monthly costs by program and service.
- **Works for teams.** Spaces, projects, roles, mandatory two-step verification for administrators, an audit log, AWS Organizations import, nine interface languages.
- **Plugs into your tools.** A REST API (OpenAPI 3.1), an MCP server for AI tools and an optional assistant (Amazon Bedrock, Anthropic, OpenAI-compatible, Ollama), off by default.

## Permissions and read-only

Give ArchAnalyser a role with the AWS managed policies **SecurityAudit** and **ViewOnlyAccess**. Do not use `ReadOnlyAccess`: it can read data.

```bash
./archanalyser permissions --format cloudformation   # template of the read-only role
./archanalyser permissions --format policy           # every IAM action the scanner may call
```

Only metadata is read. ArchAnalyser never reads S3 objects, table items or queue messages, never reads secret or parameter values, keeps only the names of environment variables and hides header values in load balancer rules. If some permissions are refused, the scan still completes and says what is missing. Details: [Connect an AWS account](https://drslid.github.io/ArchAnalyser/connect-aws.html) and [Security](https://drslid.github.io/ArchAnalyser/security.html).

## Documentation

The full documentation is published at **[drslid.github.io/ArchAnalyser](https://drslid.github.io/ArchAnalyser/)** and lives in [`docs/`](docs/).

| Page | What it covers |
|---|---|
| [Overview](https://drslid.github.io/ArchAnalyser/index.html) | What ArchAnalyser is and a five-minute start |
| [Tour](https://drslid.github.io/ArchAnalyser/tour.html) | The interface in screenshots |
| [Installation](https://drslid.github.io/ArchAnalyser/installation.html) | Docker, Compose, binary, AWS ECS Fargate, TLS, updates, backup |
| [First sign-in](https://drslid.github.io/ArchAnalyser/first-sign-in.html) | Setup code, administrator, two-step verification, first project |
| [Connect an AWS account](https://drslid.github.io/ArchAnalyser/connect-aws.html) | Role with External ID, keys, profile, Organizations, permissions |
| [Using the explorer](https://drslid.github.io/ArchAnalyser/using-the-explorer.html) | Scopes, tables, compliance, recommendations and more |
| [Exports](https://drslid.github.io/ArchAnalyser/exports.html) | Excel, documents, draw.io, Mermaid, share links, e-mail |
| [Scheduled scans and costs](https://drslid.github.io/ArchAnalyser/scheduled-scans-and-costs.html) | Recurring scans and Cost Explorer reports |
| [Classification](https://drslid.github.io/ArchAnalyser/classification.html) | Programs and environments conventions |
| [Assistant](https://drslid.github.io/ArchAnalyser/assistant.html) | Providers and what is sent |
| [API and MCP](https://drslid.github.io/ArchAnalyser/api-and-mcp.html) | API keys, REST, MCP tools |
| [Configuration](https://drslid.github.io/ArchAnalyser/configuration.html) | Environment variables and settings |
| [Security](https://drslid.github.io/ArchAnalyser/security.html) | Guarantees, stored data, roles, audit |
| [Troubleshooting](https://drslid.github.io/ArchAnalyser/troubleshooting.html) | Common problems |
| [Development](https://drslid.github.io/ArchAnalyser/development.html) | Build, test, code layout |

Release notes: [CHANGELOG.md](CHANGELOG.md).

## Development

```bash
go vet ./... && go test ./...                       # backend checks
cd web && npm ci && npm run build && cd ..          # type check and build of the web interface (embedded in the binary)
go build -o archanalyser ./cmd/archanalyser         # the single binary
docker build --build-arg VERSION=dev -t archanalyser:dev .   # container image
```

Run the interface with hot reload against a running server: `cd web && API_PROXY=http://localhost:8080 npm run dev`. Build the documentation site: `cd website && npm ci && npm run build`. See the [development guide](docs/development.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## Security

- Scans use metadata permissions only; every API call is read-only.
- Stored secrets (access keys, SMTP and assistant credentials, authenticator seeds) are encrypted with AES-256-GCM; passwords are hashed with bcrypt.
- Two-step verification is mandatory for administrators by default; sensitive actions are written to an audit log.
- The container runs as a non-root user on a distroless image with a read-only root file system.

Report a vulnerability privately through [GitHub security advisories](https://github.com/drslid/ArchAnalyser/security/advisories/new); see [SECURITY.md](SECURITY.md).

## License

ArchAnalyser is available under the [MIT License](LICENSE).
