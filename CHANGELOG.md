# Changelog

## 2.0.0 (2026-12-05)

- Security: wrong two-step verification codes now count against the account, like wrong passwords (five of them lock it for 15 minutes), signing in again no longer gives new guesses, and a code that was accepted once cannot be used again. The GitHub Actions of the image workflow are pinned to commits, and the download of a stored scan is size-capped.
- IaC tab in the explorer: for the resources of a scope that can carry tags, the tool their tags point to (CloudFormation with the stack name, CDK, Terraform / OpenTofu / Terragrunt, Pulumi, Serverless / SAM / SST, other), with the share per source, program and environment and a CSV export. A resource without marker is listed as "No IaC marker", never as hand-made (Terraform without default tags leaves no trace), and a resource whose tags were not read is "unknown". AWS-created resources (default VPC, service-linked roles, service log groups…) are left out. API: `GET /api/scans/{id}/iac`; MCP tool `archanalyser_get_iac`.
- Resilience tab in the explorer: for databases, load balancers, ECS services, Auto Scaling groups, instances, VPC functions, EFS and ElastiCache, whether the component survives the loss of a zone (redundant, single point of failure, or not enough data) with its zones, backup retention days, Multi-AZ and replicas, a summary per program and environment, the flows that go through a single point of failure and a CSV export. RTO and RPO are not shown: an AWS account does not hold them. API: `GET /api/scans/{id}/resilience`; MCP tool `archanalyser_get_resilience`.
- Architecture tab in the explorer, C4 views generated from the scan: level 1 (system context: the Internet users who reach the scope, the other programs and AWS accounts it talks to, the AWS-managed services it uses) and level 2 (containers: entry points, compute, data stores, messaging, identity and secrets, with their technology, the resources behind each box and the relations between them, with ports and counts). Siblings of a family are merged above eight resources of a type. Components (level 3) are not drawn: AWS metadata does not describe the code inside a container. Diagram, list (the default on phones), Mermaid copy and `.mmd` download; `GET /api/scans/{id}/c4` (`format=mermaid`) and the MCP tool `archanalyser_get_c4`.
- Architecture decisions (ADR) in the Architecture tab: decisions written by people, with status, date, context, decision, consequences, the record that supersedes them and the resources they concern (picked by search). They belong to the project, so every scan shows them, and the resource panel lists the decisions linked to the resource. Architects and administrators of the space write (audited), readers read; Markdown export (MADR) of all the records; `/api/projects/{id}/adrs`, `/api/adrs/{id}` and the MCP tool `archanalyser_list_decisions`.
- The explorer tab bar scrolls on narrow screens, with the selected tab kept in view.
- Scans now mark the main route table of each VPC, so it is not counted as a resource an IaC tool could own.
- Accounts map tab on the space page: every AWS account of the space with its projects, resources, findings and regions, and the links between accounts (traffic, access, event and configuration relations with example resources), drawn as a diagram or listed (list by default on phones), with CSV export. It is built from the latest scan of each project: a scan sees a single account, so an account that no project scans appears as outside the space, known only from the scanned side. API: `GET /api/spaces/{id}/accounts-map`; MCP tool `archanalyser_get_accounts_map`.

## 1.3.0 (2026-12-05)

- Install in one line with Docker (`install.sh`): the script starts the container, waits until it answers and prints a setup code. The first administrator is created by entering that code in the interface, and two-step verification follows at once, whatever the policy. `archanalyser admin setup-code` replaces `admin setup-link`; the image has a health check (`archanalyser healthcheck`).
- MCP: `archanalyser_get_costs` returns the last cost report of a project, without calling Cost Explorer.
- New visual identity, light and uncluttered in the Google style: white surfaces, Google blue, red, yellow and green used only for meaning, Google Sans type, a top bar with a search field and a plain navigation drawer.
- Security: the assistant refuses link-local and instance metadata addresses (169.254.169.254 and the like), so a misconfigured assistant URL cannot read the server's cloud credentials.
- Architecture dossier: from the export menu, a Word document or an HTML page (printable as PDF) per scope, usually a program, with the context, the diagram as drawn, the flows, the security (flow matrix, IAM roles) and the findings, in the language of the interface. API: `POST /api/scans/{id}/dossier`.
- Compliance tab in the explorer: controls of CIS AWS Foundations 3.0.0, ISO 27001:2022 and DORA that the scan can check, for a scope, as failed, passed or not applicable, with the findings as evidence and a CSV export. Controls that need other evidence (IAM, logs, processes) are not listed, so a framework is never reported as fully met. API: `GET /api/scans/{id}/compliance`; MCP tool `archanalyser_get_compliance`.

- Configuration menu: every AWS connection in one page, with its space, status, the identity and refused permissions of the last test, and the projects that use it; creation guided from the space to the role setup, then tested automatically. Users, settings and the audit log join it for administrators.
- AWS Organizations: from a connection to the management account, list the member accounts, deploy the read-only role in all of them with the CloudFormation StackSet given (new accounts included), and connect the chosen accounts in one click, with a project each; the new connections are tested at once.
- Clearer AWS error messages (request IDs and HTTP status removed with the newer SDK error format).
- Explorer: a drag anywhere inside a container (Region, VPC, entry points) moves the view, the title of a container still moves the container; large diagrams stay fluid (only the path of the selected block is animated, animations pause while the view moves, zooming no longer rebuilds the blocks); container titles follow the language of the interface.
- Explorer: a container fits its blocks after a move, smaller as well as larger; in a filtered view (program, VPC, keywords…) the columns start at the same height, as in the whole-account view, and the links between them step in the gaps.
- Recommendations: tick the resources and tag keys to keep before exporting the CSV file or the AWS CLI script. The script goes on past a resource it cannot tag (deleted since the scan, permission missing), lists the failures at the end, stops at once if the CLI is signed in to another account, and can be pasted in AWS CloudShell. API: `POST /api/scans/{id}/recommendations/tags`.
- Environments of other AWS accounts: a tag key whose values are environment words is read as the environment whatever its name (`Lifecycle: prod`), and an account whose resources almost never name an environment takes the one in its alias or project name (`acme-prod`, an Organizations account name); the review page shows the key and the guess.
- Scheduled scans: every day or every week at a chosen time and time zone, with an e-mail to the chosen members of the space listing what changed since the previous scan (or nothing when nothing changed, if asked). Changes to schedules appear in the audit log.
- Flow matrix: for a scope, who may open a connection to which resource (the Internet, address ranges, prefix lists, the members of other security groups), on which ports, and the rule that allows it. In the explorer tables, the Excel export, the API and the MCP server. Every table now downloads as CSV.
- Network path: from the details panel of a resource, check whether it can connect to another one on a port, step by step (security groups, network ACLs both ways, routes, VPC peering, transit gateway), with the rule that decides at each step. Also in the API (`GET /api/scans/{id}/path`) and the MCP server.
- Costs, opt-in per AWS connection: on the project page, the monthly cost of the last three months by program and AWS service, read from Cost Explorer only on demand and at most once a day per project (0.01 USD per request). The role template now grants `ce:GetCostAndUsage`. API: `GET` and `POST /api/projects/{id}/costs`.
- Administration like SmartIQ: menu in groups (Mapping, Resources, Supervision, Administration); users in one table with a filter row, spaces per user and last activity by channel (web, API, MCP), actions on each line; readers and architects see only the spaces they are assigned to.
- Audit log: filters by user and role, action and target, the name and role of each author, 50 entries per page.
- Configuration page for the whole solution, by section (general, security, AWS access, scans, e-mail, assistant, share links, audit log, system).
- My profile: profile, preferences, security and API keys tabs; up to 10 API keys per user, created with a validity of 30 to 365 days.
- What's new: release notes on their own page with an unread dot in the menu, apart from the help.

## 1.2.0 (2026-11-26)

- Diagrams organised like an architect draws them: columns external networks | entry points (DNS names aligned, then CloudFront and APIs) | Regions with their VPCs as containers, at every level of detail; load balancers lead each VPC; one link from the Internet to the entry points; resources of other AWS accounts in their own containers; isolated references to resources that were not collected are left out.
- "Services and network" level: target groups, security groups and the IAM roles the services run with, as small blocks next to them, with the ports open on each group.
- Scopes: several VPCs at once, and keywords (every block containing one of the words, with its whole flows and direct links), also from the search box.
- Clicking a block highlights its whole path, from the Internet to the data it reaches; ports are always shown on network links.
- Details panel: open ports (who may connect, through which security group), flows step by step, relations grouped by kind, long names wrapped.
- Route 53 wildcard names are shown as `*.domain`.

## 1.1.0 (2026-11-25)

- Diagrams read from left to right: only traffic and events set the direction, so entry points (DNS names, CloudFront, APIs, public load balancers) are always on the left; a "By type" layout puts each kind of component in its own column band; resources without links are packed in a block apart.
- Navigation: the side menu stays visible and folds into icons (folded by default in the explorer); new pages "Projects" (all projects, filters) and "API and MCP" (keys, REST and MCP snippets).
- Classification for any AWS account: naming conventions per space (environment words and order, or no environment in names; tag keys; words to ignore; program renames and merges; rules by name), an environment for a whole account, and a review page after the scan with a live preview, suggested environment words and unclassified resources grouped by name. Saved conventions apply to existing scans everywhere (explorer, exports, comparisons, assistant, API).
- Recommendations tab in the explorer: tag coverage and the tags to add to each resource (program, environment) as a CSV file or an AWS CLI script to run yourself, naming inconsistencies, and findings grouped by check with what to do. Also in the API (`/api/scans/{id}/recommendations`), the MCP server and the assistant.
- Scans read the tags of every service through the Resource Groups Tagging API (`tag:GetResources`, part of SecurityAudit).

## 1.0.0 (2026-11-25)

- Container image: static binary on a distroless base, non-root user, read-only root file system; `compose.yaml` for one machine.
- AWS CloudFormation template: one ECS Fargate task behind an HTTPS load balancer, data on encrypted EFS with backups, least-privilege task role, optional Bedrock access and Secrets Manager master key.
- CI examples for GitLab and GitHub: scheduled scans with an OIDC role, reports kept as artifacts.

## 0.5.0 (2026-11-25)

- Compare: what changed since an earlier scan (resources added, removed or changed, new and resolved findings), and how two environments of a program differ (for example INT and PROD).
- Assistant: questions about a scan and document writing (architecture description, review), with Amazon Bedrock, the Anthropic API, an OpenAI-compatible API or Ollama. It looks the facts up with read-only tools; token usage is shown to administrators.
- MCP server for AI assistants on `/mcp` (streamable HTTP) and `archanalyser mcp` (stdio), with personal API keys.
- API reference in OpenAPI 3.1 on `/api/openapi.json`.
- Extended help and these release notes.

## 0.4.0 (2026-11-25)

- Exports of a scope: Excel workbook, HTML document (print it as PDF), draw.io diagram, PNG image, Markdown with a Mermaid diagram, JSON data.
- Read-only share links with an expiry date, and e-mails with the documents attached.
- Command line: `scan --formats json,html,xlsx,md,doc`.

## 0.3.0 (2026-11-25)

- Architecture explorer: scopes (program and environment, entry point, VPC, tag, whole account), three levels of detail, focus on a resource, search, saved layouts and notes.
- Resource details, tables (services and roles, load balancer rules, target groups, security group rules, IAM roles, flows, findings, missing permissions) and the security group matrix.

## 0.2.0 (2026-11-24)

- Web application: accounts with 2-Step Verification, roles, spaces, projects, AWS connections, background scans, settings, audit log, 9 languages.

## 0.1.0 (2026-11-24)

- Read-only scan engine and command line: inventory, relations, flows, findings and an HTML report.
