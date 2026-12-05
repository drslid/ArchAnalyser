# Configuration

ArchAnalyser is configured in two places: **environment variables** (read at start, mostly for deployment) and the **Configuration** page of the web interface (for administrators, stored in the database).

## Environment variables

### The server

| Variable | Default | Purpose |
|---|---|---|
| `ARCHANALYSER_ADDR` | `:8080` | Listen address of `archanalyser serve` (also read by `healthcheck` to find the port) |
| `ARCHANALYSER_DATA` | `./data` (`/data` in the image) | Data directory: database, scan results, `secret.key` |
| `ARCHANALYSER_SECRET_KEY` | none | Master key, 32 bytes in base64 (`openssl rand -base64 32`). Without it, `data/secret.key` is created at first start (mode 0600) |
| `ARCHANALYSER_PUBLIC_URL` | none | Public address used in e-mails and links. Default of the *public URL* setting; also editable there. If empty at the first setup, the address used to open the page is saved |
| `ARCHANALYSER_TRUSTED_PROXIES` | `0` | Number of reverse proxies in front (ALB, CloudFront…) whose `X-Forwarded-For` and `X-Forwarded-Proto` headers are trusted |
| `ARCHANALYSER_SQLITE_JOURNAL` | `WAL` | `WAL`, or `DELETE` on network file systems such as EFS |
| `ARCHANALYSER_ALLOW_PROFILES` | `false` | `true` to allow named AWS profiles by default (local installations) |
| `ARCHANALYSER_ALLOW_SERVER_IDENTITY` | `false` | `true` to allow scanning with the server's own identity by default |

The last two only set the default of the matching settings; once an administrator saves the security settings, the saved values apply. The AWS SDK variables (`AWS_PROFILE`, `AWS_REGION`, credentials) apply as usual to the identity of the server.

### The MCP client

| Variable | Purpose |
|---|---|
| `ARCHANALYSER_URL` | Default for `archanalyser mcp --url` and, in the installer, the address people open |
| `ARCHANALYSER_API_KEY` | Personal API key used by `archanalyser mcp` |

### The installer

`install.sh` reads `ARCHANALYSER_PORT`, `ARCHANALYSER_BIND`, `ARCHANALYSER_URL`, `ARCHANALYSER_NAME`, `ARCHANALYSER_VOLUME`, `ARCHANALYSER_IMAGE`, `ARCHANALYSER_REPO` and `ARCHANALYSER_DOCKER_ARGS`. See [Installation](installation.md#docker-one-liner).

### Compose and CI

`compose.yaml` reads `ARCHANALYSER_VERSION` (image tag and build argument), `ARCHANALYSER_PUBLIC_URL`, `ARCHANALYSER_TRUSTED_PROXIES` and `ARCHANALYSER_SECRET_KEY`. The CI examples in `deploy/ci/` use `ARCHANALYSER_REF` (GitLab: the version to build), `ARCHANALYSER_REPO` (GitLab) and `ARCHANALYSER_REPOSITORY` / `ARCHANALYSER_TOKEN` (GitHub: where to fetch the sources).

## The Configuration page

Administrators open **Configuration**. It has these sections:

### General

- **Public URL**: the address people open, used in e-mails and links (`http://` or `https://`).
- **Organisation name**.
- **Default language** of the interface for new accounts.

### Security

| Setting | Default | Range |
|---|---|---|
| 2-step verification policy | `admins` (required for administrators) | off, administrators, everybody |
| Session duration | 12 hours | 1 to 720 hours |
| Minimum password length | 12 | 8 to 128 |
| Allow named profiles | `ARCHANALYSER_ALLOW_PROFILES` | on or off |
| Allow the server identity | `ARCHANALYSER_ALLOW_SERVER_IDENTITY` | on or off |

### AWS access

Connection methods allowed (profiles and server identity): see [Connect an AWS account](connect-aws.md).

### Scans

| Setting | Default | Range |
|---|---|---|
| Parallel scans (workers) | 2 | 1 to 16 |
| Scan retention | 180 days | 0 keeps everything |
| Default regions | `all` | `all` or a list |

### E-mail (SMTP)

Used for invitations, password recovery, scan notifications, scheduled-scan reports and exports sent by e-mail.

| Setting | Default |
|---|---|
| Enabled | off |
| Host, port | port 587 |
| Security | `starttls` (also `tls`, `none`) |
| User name, password | password stored encrypted |
| From address, from name | from name `ArchAnalyser` |

A **test e-mail** button checks the settings.

### Assistant

See [Assistant](assistant.md). Off by default.

### Share links

Enabled by default; maximum validity 30 days (1 to 365). See [Exports](exports.md#share-links).

### Audit log

Retention: 365 days by default (`0` keeps everything). See [Security](security.md#audit-log).

### System

Version, number of users, size of the database and of the scan results, the AWS identity of the server, the number of trusted proxies and assistant usage.

## Users

**Configuration → Users** (administrators; support can read) lists accounts in one table with a filter row (name, role, e-mail, status and 2-step verification, space), the spaces of each user, the last activity by channel (web, API, MCP) and actions on each line: edit, deactivate, sign-in link, sign out everywhere, reset 2-step verification, delete. 25 per page.
