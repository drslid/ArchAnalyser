# Security policy

## Supported versions

Only the latest release receives security fixes. Update with the [installer](README.md#quick-install) or by pulling the newest image.

## Reporting a vulnerability

Do not open a public issue for a suspected vulnerability.

Report it privately through GitHub: **Security → Report a vulnerability** on [drslid/ArchAnalyser](https://github.com/drslid/ArchAnalyser/security/advisories/new). Include:

- the affected version or commit;
- the affected component (web interface, API, MCP server, scan engine, installer, deployment template);
- the prerequisites and the impact;
- reproducible steps or a minimal proof of concept.

Allow time to reproduce and assess the report before publishing details. There is no paid bug bounty.

## Sensitive data

Never put these in an issue, a discussion, a screenshot or a log excerpt:

- `secret.key`, `ARCHANALYSER_SECRET_KEY` or the contents of the `/data` volume;
- API keys (`aak_…`), setup codes, sign-in links, passwords, authenticator secrets;
- AWS access keys, External IDs, account numbers, IP addresses, scan results (`scan.json`, `report.html`).

## What ArchAnalyser protects

The security model is described in [docs/security.md](docs/security.md): read-only scanning, what is stored and encrypted, roles, two-step verification, the audit log and the browser protections.
