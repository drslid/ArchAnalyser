package server

import (
	"net/http"
	"regexp"
	"strings"
)

// apiOp documents one endpoint of the API.
type apiOp struct {
	method, path, tag, summary string
	query                      []string // query parameters
	body                       bool     // JSON request body
}

var scopeParams = []string{"kind", "program", "env", "entry", "vpc", "tagKey", "tagValue", "keywords"}

func with(extra ...string) []string { return append(append([]string{}, scopeParams...), extra...) }

var apiOps = []apiOp{
	{"GET", "/api/meta", "General", "Version, languages and whether the first setup is required (public).", nil, false},
	{"GET", "/api/health", "General", "Liveness probe (public).", nil, false},
	{"GET", "/api/openapi.json", "General", "This description (public).", nil, false},
	{"GET", "/api/changelog", "General", "Release notes in Markdown.", nil, false},
	{"POST", "/api/auth/login", "Sign-in", "Sign in with e-mail and password; may ask for the 2-Step Verification code.", nil, true},
	{"POST", "/api/auth/mfa", "Sign-in", "Second step of the sign-in (TOTP code).", nil, true},
	{"GET", "/api/auth/me", "Sign-in", "Current account, sign-in stage, CSRF token and enabled features.", nil, false},
	{"POST", "/api/auth/logout", "Sign-in", "Sign out.", nil, false},
	{"PUT", "/api/me", "Account", "Update your name, language, theme and notifications.", nil, true},
	{"GET", "/api/me/keys", "Account", "Your personal API keys (values are never listed).", nil, false},
	{"POST", "/api/me/keys", "Account", "Create a personal API key (the value is returned once).", nil, true},
	{"DELETE", "/api/me/keys/{id}", "Account", "Revoke an API key.", nil, false},
	{"GET", "/api/dashboard", "Spaces and projects", "Favourite and recent projects, recent scans.", nil, false},
	{"GET", "/api/spaces", "Spaces and projects", "Spaces you can read.", nil, false},
	{"POST", "/api/spaces", "Spaces and projects", "Create a space (architects and administrators).", nil, true},
	{"GET", "/api/spaces/{id}", "Spaces and projects", "A space and its projects.", nil, false},
	{"PUT", "/api/spaces/{id}", "Spaces and projects", "Rename or describe a space.", nil, true},
	{"DELETE", "/api/spaces/{id}", "Spaces and projects", "Delete a space and everything in it.", nil, false},
	{"GET", "/api/spaces/{id}/members", "Spaces and projects", "Members of a space.", nil, false},
	{"POST", "/api/spaces/{id}/members", "Spaces and projects", "Add a member.", nil, true},
	{"DELETE", "/api/spaces/{id}/members/{uid}", "Spaces and projects", "Remove a member.", nil, false},
	{"GET", "/api/spaces/{id}/conventions", "Classification", "Naming conventions of a space (environments, tag keys, ignored words, renames, rules) and the built-in defaults.", nil, false},
	{"PUT", "/api/spaces/{id}/conventions", "Classification", "Save the naming conventions of a space; {} restores the built-in ones.", nil, true},
	{"GET", "/api/spaces/{id}/accounts-map", "Spaces and projects", "Every AWS account of a space and the links between them, from the latest finished scan of each project: accounts (projects, resources, findings, regions, in the space or only referenced) and links with a count per category (traffic, access, event, config) and example relations; format=json or csv. Never calls AWS.", []string{"format"}, false},
	{"GET", "/api/spaces/{id}/connections", "AWS connections", "AWS connections of a space (secrets are never returned).", nil, false},
	{"POST", "/api/spaces/{id}/connections", "AWS connections", "Create a connection: role with external ID, access keys, profile or server identity.", nil, true},
	{"GET", "/api/connections", "AWS connections", "Every connection of the spaces you can read, with its space, the projects that use it and the last test.", nil, false},
	{"PUT", "/api/connections/{id}", "AWS connections", "Update a connection.", nil, true},
	{"DELETE", "/api/connections/{id}", "AWS connections", "Delete a connection.", nil, false},
	{"POST", "/api/connections/{id}/test", "AWS connections", "Check the credentials (sts:GetCallerIdentity) and the read-only permissions.", nil, false},
	{"GET", "/api/connections/{id}/setup", "AWS connections", "CloudFormation template and trust policy of the read-only role.", nil, false},
	{"GET", "/api/connections/{id}/organization", "AWS connections", "AWS Organizations: member accounts seen from the management account (or a delegated administrator), with the StackSet that deploys the read-only role in all of them.", nil, false},
	{"POST", "/api/connections/{id}/organization/import", "AWS connections", "Create a role connection, and optionally a project, for each chosen member account ({accounts, regions, projects}).", nil, true},
	{"POST", "/api/spaces/{id}/projects", "Spaces and projects", "Create a project in a space.", nil, true},
	{"GET", "/api/projects", "Spaces and projects", "Projects you can read.", nil, false},
	{"GET", "/api/projects/{id}", "Spaces and projects", "A project, its connection and its scans, newest first.", nil, false},
	{"PUT", "/api/projects/{id}", "Spaces and projects", "Update a project, including its default scope and the environment of its whole account (env).", nil, true},
	{"DELETE", "/api/projects/{id}", "Spaces and projects", "Delete a project and its scans.", nil, false},
	{"PUT", "/api/projects/{id}/favorite", "Spaces and projects", "Add or remove a favourite.", nil, true},
	{"POST", "/api/projects/{id}/scans", "Scans", "Start a scan in the background.", nil, false},
	{"GET", "/api/projects/{id}/schedule", "Scans", "Automatic scans of the project (null when none) and whether e-mail is configured.", nil, false},
	{"PUT", "/api/projects/{id}/schedule", "Scans", "Scan every day or every week ({freq: daily|weekly, weekday 0-6, hour 0-23, tz, recipients: user IDs, onlyChanges}); recipients get what changed.", nil, true},
	{"DELETE", "/api/projects/{id}/schedule", "Scans", "Stop the automatic scans.", nil, false},
	{"GET", "/api/projects/{id}/costs", "Spaces and projects", "Last cost report of the project (null when none) and whether costs are enabled on its AWS connection. Never calls AWS.", nil, false},
	{"POST", "/api/projects/{id}/costs", "Spaces and projects", "Read the monthly cost of the last three months by program and AWS service from Cost Explorer (0.01 USD per request), at most once a day; needs costs enabled on the connection and ce:GetCostAndUsage.", nil, false},
	{"GET", "/api/scans/{id}", "Scans", "State and progress of a scan.", nil, false},
	{"DELETE", "/api/scans/{id}", "Scans", "Cancel a running scan or delete a finished one.", nil, false},
	{"GET", "/api/scans/{id}/scan.json", "Scans", "Full scan document (graph, flows, findings, calls).", []string{"download"}, false},
	{"GET", "/api/scans/{id}/report.html", "Scans", "Interactive HTML report of the whole scan.", []string{"download", "lang"}, false},
	{"GET", "/api/scans/{id}/outline", "Explorer", "Programs and environments, entry points, VPCs, tags, counts.", nil, false},
	{"GET", "/api/scans/{id}/view", "Explorer", "Diagram of a scope: nodes, containers and links (level 1 to 3, or focus on a resource).", with("level", "focus", "depth"), false},
	{"GET", "/api/scans/{id}/node", "Explorer", "Details of one resource.", []string{"node"}, false},
	{"GET", "/api/scans/{id}/path", "Explorer", "Network path between two resources on a port, step by step (security groups, network ACLs both ways, routes, peering, transit gateway).", []string{"from", "to", "port", "protocol"}, false},
	{"GET", "/api/scans/{id}/tables/{name}", "Explorer", "A table: services, lb-rules, target-groups, sg-rules, flow-matrix, iam-roles, flows, resources, findings, permissions. format=csv downloads it.", with("lang", "format"), false},
	{"GET", "/api/scans/{id}/sg-matrix", "Explorer", "Inbound security group matrix of a scope.", scopeParams, false},
	{"GET", "/api/scans/{id}/search", "Explorer", "Find resources by name, identifier or type.", []string{"q"}, false},
	{"GET", "/api/scans/{id}/diff", "Compare", "Changes since an older scan (with=scan ID).", with("with"), false},
	{"GET", "/api/scans/{id}/envdiff", "Compare", "Differences between two environments of a program.", []string{"program", "a", "b"}, false},
	{"GET", "/api/scans/{id}/review", "Classification", "How a scan is classified: programs, environments, words that look like environments, unclassified resources, tag keys.", nil, false},
	{"POST", "/api/scans/{id}/review", "Classification", "Preview the classification with unsaved conventions and account environment (nothing is stored).", nil, true},
	{"GET", "/api/scans/{id}/recommendations", "Explorer", "Recommendations for a scope: tag coverage and tags to add (format=json, csv, or sh for AWS CLI commands to run yourself), naming inconsistencies, findings by check.", with("format"), false},
	{"GET", "/api/scans/{id}/compliance", "Explorer", "Controls of CIS AWS Foundations 3.0.0, ISO 27001:2022 and DORA that the scan can check, for a scope: failed, passed or not applicable, with the findings as evidence (format=json or csv).", with("format"), false},
	{"GET", "/api/scans/{id}/iac", "Explorer", "Infrastructure-as-code coverage of a scope: for each resource that can carry tags, the tool its tags point to (CloudFormation, CDK, Terraform, Pulumi, Serverless/SAM, other), none, or unknown when the tags were not read; summary per source, program and environment (format=json or csv). No marker is not proof that a resource was made by hand.", with("format"), false},
	{"GET", "/api/scans/{id}/resilience", "Explorer", "Redundancy of the components of a scope (databases, load balancers, ECS services, Auto Scaling groups, instances, VPC functions, EFS, ElastiCache): redundant, single point of failure or not enough data, with availability zones, backup retention days, Multi-AZ and replicas, a summary per program and environment and the flows that go through a single point of failure (format=json or csv). RTO and RPO are not read.", with("format"), false},
	{"POST", "/api/scans/{id}/recommendations/tags", "Explorer", "Chosen tags to add in a scope, as a CSV file or an AWS CLI script that goes on past the resources it cannot tag and lists them at the end. Body: format (csv or sh), ids and keys (all when left out).", with(), true},
	{"GET", "/api/projects/{id}/layout", "Explorer", "Saved layout (positions and notes) of a view.", []string{"key"}, false},
	{"PUT", "/api/projects/{id}/layout", "Explorer", "Save the layout of a view.", []string{"key"}, true},
	{"GET", "/api/scans/{id}/c4", "Explorer", "C4 views of a scope derived from the scan: level 1 (system context: Internet users, other programs and AWS accounts, AWS-managed services) or 2 (containers by role, with technology, underlying resources and collapsed relations). Level 3 cannot be derived from AWS metadata. format=json (default) or mermaid (C4Context or C4Container text).", with("level", "format"), false},
	{"GET", "/api/projects/{id}/adrs", "Decisions", "Architecture decision records of a project, by number; resource=<ID> keeps the records linked to a resource. Readers of the space read.", []string{"resource"}, false},
	{"POST", "/api/projects/{id}/adrs", "Decisions", "Create a record (architects and administrators of the space): {title (200), status: proposed|accepted|rejected|deprecated|superseded, decidedOn: YYYY-MM-DD, context, decision, consequences (20000 each), supersededBy: ID of another record when superseded, resourceIds: up to 50 IDs of 2048 characters}.", nil, true},
	{"GET", "/api/projects/{id}/adrs.md", "Decisions", "Every record of the project as one MADR-style Markdown file.", nil, false},
	{"PUT", "/api/adrs/{id}", "Decisions", "Replace the content of a record (same body as the creation).", nil, true},
	{"DELETE", "/api/adrs/{id}", "Decisions", "Delete a record; its number is never given again.", nil, false},
	{"GET", "/api/scans/{id}/export/{format}", "Exports", "Download xlsx, md (with Mermaid), html (document) or json of a scope.", with("level", "lang"), false},
	{"POST", "/api/scans/{id}/document", "Exports", "HTML document with the diagram drawn by the client (PNG, base64).", nil, true},
	{"POST", "/api/scans/{id}/dossier", "Exports", "Architecture dossier of a scope ({format: docx|html, scope, lang, diagram}): context, diagram, flows, security and findings.", nil, true},
	{"POST", "/api/scans/{id}/send", "Exports", "E-mail documents of a scope to up to 10 recipients.", nil, true},
	{"GET", "/api/projects/{id}/shares", "Exports", "Share links of a project.", nil, false},
	{"POST", "/api/projects/{id}/shares", "Exports", "Create a read-only share link (the URL is returned once).", nil, true},
	{"DELETE", "/api/shares/{id}", "Exports", "Revoke a share link.", nil, false},
	{"POST", "/api/scans/{id}/chat", "Assistant", "Ask the assistant about a scan (it calls read-only tools).", nil, true},
	{"GET", "/api/admin/users", "Administration", "Accounts.", nil, false},
	{"POST", "/api/admin/users", "Administration", "Invite an account.", nil, true},
	{"PUT", "/api/admin/users/{id}", "Administration", "Change a role, a name or disable an account.", nil, true},
	{"DELETE", "/api/admin/users/{id}", "Administration", "Delete an account.", nil, false},
	{"POST", "/api/admin/users/{id}/reset-mfa", "Administration", "Reset the 2-Step Verification of an account.", nil, false},
	{"POST", "/api/admin/users/{id}/revoke-sessions", "Administration", "Sign an account out of every session.", nil, false},
	{"POST", "/api/admin/users/{id}/link", "Administration", "New invitation or password reset link for an account.", nil, false},
	{"GET", "/api/users/lookup", "Spaces and projects", "Find accounts to add as members (architects and administrators).", []string{"q"}, false},
	{"GET", "/api/admin/settings", "Administration", "Settings (secrets masked).", nil, false},
	{"PUT", "/api/admin/settings", "Administration", "Update the settings.", nil, true},
	{"POST", "/api/admin/settings/test-mail", "Administration", "Send a test e-mail.", nil, true},
	{"POST", "/api/admin/settings/test-ai", "Administration", "Check the assistant's provider.", nil, false},
	{"GET", "/api/admin/system", "Administration", "Version, accounts, storage, server AWS identity and AI usage.", nil, false},
	{"GET", "/api/admin/audit", "Administration", "Audit log.", []string{"q", "limit", "offset"}, false},
	{"GET", "/api/admin/audit.csv", "Administration", "Audit log as CSV.", []string{"q"}, false},
}

var pathParam = regexp.MustCompile(`\{(\w+)\}`)

func openAPI(version string) map[string]any {
	paths := map[string]any{}
	for _, op := range apiOps {
		item, _ := paths[op.path].(map[string]any)
		if item == nil {
			item = map[string]any{}
			paths[op.path] = item
		}
		var params []map[string]any
		for _, m := range pathParam.FindAllStringSubmatch(op.path, -1) {
			params = append(params, map[string]any{"name": m[1], "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
		}
		for _, q := range op.query {
			params = append(params, map[string]any{"name": q, "in": "query", "schema": map[string]any{"type": "string"}})
		}
		o := map[string]any{
			"tags": []string{op.tag}, "summary": op.summary,
			"operationId": strings.ToLower(op.method) + strings.NewReplacer("/api", "", "/", "_", "{", "", "}", "", ".", "_", "-", "_").Replace(op.path),
			"responses":   map[string]any{"200": map[string]any{"description": "OK"}, "4XX": map[string]any{"$ref": "#/components/responses/Error"}},
		}
		if len(params) > 0 {
			o["parameters"] = params
		}
		if op.body {
			o["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}}
		}
		if strings.HasPrefix(op.path, "/api/meta") || op.path == "/api/health" || op.path == "/api/openapi.json" || op.path == "/api/auth/login" {
			o["security"] = []any{}
		}
		item[strings.ToLower(op.method)] = o
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": "ArchAnalyser API", "version": version,
			"description": "Read-only AWS architecture inventory. Authenticate scripts with a personal API key (Authorization: Bearer aak_…); browser sessions use a cookie and the X-CSRF-Token header for writes. The MCP server is served on /mcp with the same keys."},
		"servers":  []map[string]any{{"url": "/"}},
		"security": []map[string]any{{"apiKey": []string{}}, {"session": []string{}}},
		"paths":    paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"apiKey":  map[string]any{"type": "http", "scheme": "bearer", "description": "Personal API key aak_…"},
				"session": map[string]any{"type": "apiKey", "in": "cookie", "name": "aa_session"},
			},
			"responses": map[string]any{"Error": map[string]any{"description": "Error", "content": map[string]any{"application/json": map[string]any{
				"schema": map[string]any{"type": "object", "properties": map[string]any{"error": map[string]any{"type": "string"}, "code": map[string]any{"type": "string"}}}}}}},
		},
	}
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, openAPI(s.Version))
}
