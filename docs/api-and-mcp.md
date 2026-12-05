# API and MCP

ArchAnalyser has a REST API for scripts and CI, and an MCP server for AI tools. Both use **personal API keys** and act with the rights of the key's owner.

## API keys

Create keys in **My profile → API keys**:

- up to **10 keys** per user;
- valid **30 to 365 days**;
- shown **once**, at creation: copy it then (keys start with `aak_`);
- revocable at any time.

A key can only do what its owner can do: a reader's key reads, an architect's key can also start scans, and so on.

## REST API

The API is described in **OpenAPI 3.1** at `/api/openapi.json` (public, no key needed). Scripts authenticate with the key:

```bash
curl -H "Authorization: Bearer $ARCHANALYSER_API_KEY" https://archanalyser.example.com/api/projects
```

Typical calls:

| Call | Purpose |
|---|---|
| `GET /api/projects` | Projects you can read |
| `GET /api/projects/{id}` | A project and its scans, newest first |
| `POST /api/projects/{id}/scans` | Start a scan in the background |
| `GET /api/scans/{id}` | State and progress of a scan |
| `GET /api/scans/{id}/outline` | Programs, environments, entry points, counts |
| `GET /api/scans/{id}/view` | Diagram of a scope |
| `GET /api/scans/{id}/tables/{name}` | A table of a scope |
| `GET /api/scans/{id}/export/{format}` | Download `xlsx`, `md`, `html`, `json` or `docx` |
| `GET /api/scans/{id}/compliance` | Compliance controls of a scope |
| `GET /api/scans/{id}/iac` | Infrastructure-as-code coverage of a scope (`format=csv` available) |
| `GET /api/scans/{id}/resilience` | Redundancy of the components of a scope (`format=csv` available) |
| `GET /api/scans/{id}/diff` | What changed since an earlier scan |

Browser sessions use a cookie and the `X-CSRF-Token` header for writes; keys do not need that.

## MCP server

The MCP server lets AI tools (VS Code, Claude, Cursor…) list projects, read outlines, diagrams, tables and findings, search resources and compare scans or environments. **Every MCP tool is read-only.**

### Streamable HTTP on `/mcp`

For clients that can send headers. In VS Code, `.vscode/mcp.json`:

```json
{
  "servers": {
    "archanalyser": {
      "type": "http",
      "url": "https://archanalyser.example.com/mcp",
      "headers": { "Authorization": "Bearer ${input:archanalyser-key}" }
    }
  },
  "inputs": [{ "id": "archanalyser-key", "type": "promptString", "description": "ArchAnalyser API key", "password": true }]
}
```

The endpoint is stateless and accepts API keys only (a browser session is refused).

### Standard input and output

For desktop applications, `archanalyser mcp` runs the MCP server on stdio and calls a remote instance, with the key in `ARCHANALYSER_API_KEY`:

```bash
ARCHANALYSER_API_KEY=aak_… archanalyser mcp --url https://archanalyser.example.com
```

`--url` defaults to `$ARCHANALYSER_URL`. The key is only sent over HTTPS (or plain HTTP to this machine).

### Tools

Start with `archanalyser_list_projects`, then `archanalyser_get_project` for its scans, then `archanalyser_get_outline` on a scan.

| Tool | Returns |
|---|---|
| `archanalyser_whoami` | The account of the API key: name, role, language |
| `archanalyser_list_projects` | Projects you can read, with space, tags, default scope and last scan |
| `archanalyser_get_project` | A project, its AWS connection (no secret) and its scans, newest first |
| `archanalyser_get_costs` | Last cost report of a project, without calling Cost Explorer |
| `archanalyser_get_outline` | Programs and environments, entry points, VPCs, tags, resource counts and findings of a scan |
| `archanalyser_search` | Resources of a scan by name, identifier or type (20 best matches) |
| `archanalyser_get_resource` | Properties, tags, relations, findings, flows and AWS console link of one resource |
| `archanalyser_get_diagram` | The diagram of a scope: nodes in their containers and typed links |
| `archanalyser_get_table` | A table of a scope (services, load balancer rules, target groups, security group rules, flow matrix, IAM roles, flows, resources, findings, missing permissions) |
| `archanalyser_get_network_path` | Whether a resource may open a connection to another on a port, step by step |
| `archanalyser_get_security_matrix` | Inbound security group matrix of a scope |
| `archanalyser_get_recommendations` | Tag coverage, tags to add, naming inconsistencies, findings by check |
| `archanalyser_get_compliance` | CIS AWS Foundations 3.0.0, ISO 27001:2022 and DORA controls the scan can check, with the findings as evidence |
| `archanalyser_get_iac` | Infrastructure-as-code coverage of a scope: the tool each taggable resource's tags point to, or none, or unknown. No marker is not proof of a hand-made resource |
| `archanalyser_get_resilience` | Single points of failure and recovery posture per component (zones, verdict, backup retention, Multi-AZ, replicas) and the flows through a single point of failure. RTO and RPO are not read |
| `archanalyser_get_markdown` | Markdown summary of a scope: key figures, Mermaid diagram, main tables |
| `archanalyser_compare_scans` | What changed between an older and a newer scan |
| `archanalyser_compare_environments` | Differences between two environments of a program in one scan |
