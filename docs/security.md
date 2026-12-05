# Security

ArchAnalyser is a tool that reads the structure of your AWS accounts. This page states what it does and does not do with them, and what it protects.

## Read-only guarantee

- **Only metadata is read.** Resource names, network settings, security group rules, names of environment variables and references to secrets. Never S3 objects, table items, queue messages, secret or parameter values, or the values of environment variables. Header values in load balancer rules are hidden.
- **The recommended access** is a role with the AWS managed policies **SecurityAudit** and **ViewOnlyAccess**, plus the few read actions listed by `archanalyser permissions`. `ReadOnlyAccess` is not needed and should not be used, because it can read data.
- **A role, not keys.** The recommended connection assumes a role protected by an **External ID**; no key is stored.
- **Nothing is changed.** The scanner only makes read calls. The tag script produced by the recommendations is never run by ArchAnalyser: you review it and run it with your own identity. Every MCP tool is read-only, and so are the assistant's tools.
- **Refused permissions are visible.** A scan completes with what it is allowed to see and lists what is missing.

`archanalyser permissions --format policy` prints every IAM action the scanner may call, so you can review it before granting anything.

## What is stored

Everything is in the data directory (`/data` in the container):

| What | Where | Protection |
|---|---|---|
| Users, spaces, projects, connections, settings, audit log | `archanalyser.db` (SQLite) | Passwords hashed with **bcrypt** (cost 12); tokens stored as SHA-256 hashes |
| Scan results | `scans/*.json.gz` | They contain account numbers, IP addresses and network rules: protect the volume like the accounts themselves |
| Master key | `secret.key` (mode 0600) or `ARCHANALYSER_SECRET_KEY` | Back it up with the data |

**Encrypted at rest** with the master key, using **AES-256-GCM**: AWS access keys of connections, the SMTP password, the assistant API key and authenticator (TOTP) seeds.

**Not kept in clear:** the value of an API key (shown once; only a hash is kept) and setup codes, invitation and sign-in links (hashes, with an expiry). The External ID of a role connection is stored with the connection: it is a shared secret that the role's trust policy requires, not an AWS credential.

## Sign-in

- Local accounts with a password (12 characters minimum by default, 8 to 128 configurable) and **2-step verification** with an authenticator app (time-based codes).
- 2-step verification is **required for administrators by default**; it can be required for everybody or turned off in **Configuration → Security**. The first administrator always sets it up.
- Sessions use `HttpOnly` cookies, `SameSite=Lax`, and `Secure` over HTTPS. Their duration is configurable (12 hours by default). Writes made with a session need an anti-CSRF token.
- Repeated failures are limited: sign-in attempts are rate limited per address, wrong passwords lock the account for 15 minutes, and a pending 2-step session is closed after 5 wrong codes.
- A password change closes the person's other sessions. Administrators and support can sign a person out everywhere, and reset their 2-step verification.
- Unknown accounts cost the same time as wrong passwords, so sign-in does not reveal which e-mails exist.
- The setup code is random (60 bits), valid 24 hours, and works only while no account exists.

## Roles

| Role | Can |
|---|---|
| Administrator | Everything, including users and settings |
| Architect | Create spaces, connections and projects, run scans and exports |
| Reader | View the projects of their spaces and download reports |
| Support | Help users (sign-in links, 2-step verification reset) and read the audit log; read-only elsewhere |

Readers and architects see only the spaces they are assigned to; administrators and support see all of them. API keys and MCP act with the rights of their owner.

## Audit log

Every sensitive action is written to the **audit log**: sign-ins and failures, user changes, spaces, connections, projects, scans, settings, exports, share links, organization imports and schedules. Administrators and support open it from **Supervision → Audit log**: filter by text, target, action, user and role, and dates; 50 entries per page; **CSV export**. Retention is 365 days by default (**Configuration → Audit log**).

## Browser protections

The web application sends a strict **Content Security Policy** (`default-src 'self'`, scripts from the application only, no framing, no objects), plus `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, a restrictive `Permissions-Policy` and `Cross-Origin-Opener-Policy: same-origin`. Over HTTPS it sends `Strict-Transport-Security`. API responses are not cached.

Documents are served with their own restrictions: the exported HTML document and share links allow no script and no external resource, and the scan report runs in a sandbox with no access to the application's cookies or API.

Other limits: request bodies are size-limited, and heavy actions (scans, tests, exports, e-mails, assistant calls, share-link views) are rate limited.

## Network exposure

The installer and `compose.yaml` bind the port to `127.0.0.1`. For other users, put a TLS reverse proxy in front and set `ARCHANALYSER_TRUSTED_PROXIES`: see [Installation](installation.md#tls-and-reverse-proxy). The container runs as user 65532 on a distroless image with no shell, a read-only root file system, no Linux capabilities and `no-new-privileges`.

The assistant refuses link-local and instance metadata addresses, so it cannot be used to read the server's cloud credentials.

## Reporting a vulnerability

Do not open a public issue. Use GitHub's private reporting on [drslid/ArchAnalyser](https://github.com/drslid/ArchAnalyser/security/advisories/new). Only the latest release is supported. See [SECURITY.md](https://github.com/drslid/ArchAnalyser/blob/main/SECURITY.md).
