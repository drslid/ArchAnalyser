package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpInstructions = `ArchAnalyser inventories AWS accounts read-only and rebuilds their architecture.

Vocabulary: a space groups projects; a project scans one AWS connection; a scan is a dated inventory.
Programs are applications detected from names and tags; environments are INT, REC, PROD and so on.
Start with archanalyser_list_projects, then archanalyser_get_project for its scans (newest first),
then archanalyser_get_outline on a scan to see its programs, environments and entry points.
To explain a resource, use archanalyser_search then archanalyser_get_resource. archanalyser_get_markdown
returns a ready-made summary with a Mermaid diagram. Every tool is read-only; nothing is changed in AWS
or in ArchAnalyser. The data holds no secret value and no environment variable value.`

type mcpNone struct{}

type mcpProject struct {
	ProjectID string `json:"project_id" jsonschema:"project ID, from archanalyser_list_projects"`
}

type mcpScan struct {
	ScanID string `json:"scan_id" jsonschema:"scan ID, from archanalyser_get_project"`
}

type mcpScoped struct {
	ScanID  string `json:"scan_id" jsonschema:"scan ID"`
	Program string `json:"program,omitempty" jsonschema:"limit to one program (see archanalyser_get_outline)"`
	Env     string `json:"env,omitempty" jsonschema:"with program: limit to one environment"`
	Level   int    `json:"level,omitempty" jsonschema:"diagram level: 1 overview (default), 2 services and network, 3 detailed"`
}

type mcpScope struct {
	ScanID  string `json:"scan_id" jsonschema:"scan ID"`
	Program string `json:"program,omitempty" jsonschema:"limit to one program (see archanalyser_get_outline)"`
	Env     string `json:"env,omitempty" jsonschema:"with program: limit to one environment"`
}

type mcpPath struct {
	ScanID   string `json:"scan_id" jsonschema:"scan ID"`
	From     string `json:"from" jsonschema:"ID (ARN) of the resource that opens the connection"`
	To       string `json:"to" jsonschema:"ID (ARN) of the resource it connects to"`
	Port     int    `json:"port" jsonschema:"destination port"`
	Protocol string `json:"protocol,omitempty" jsonschema:"tcp (default) or udp"`
}

type mcpTable struct {
	ScanID  string `json:"scan_id" jsonschema:"scan ID"`
	Table   string `json:"table" jsonschema:"services, lb-rules, target-groups, sg-rules, flow-matrix, iam-roles, flows, resources, findings or permissions"`
	Program string `json:"program,omitempty" jsonschema:"limit to one program"`
	Env     string `json:"env,omitempty" jsonschema:"with program: limit to one environment"`
}

type mcpSearch struct {
	ScanID string `json:"scan_id" jsonschema:"scan ID"`
	Query  string `json:"query" jsonschema:"name, identifier or type to look for"`
}

type mcpResource struct {
	ScanID     string `json:"scan_id" jsonschema:"scan ID"`
	ResourceID string `json:"resource_id" jsonschema:"resource ID, from archanalyser_search"`
}

type mcpCompare struct {
	ScanID         string `json:"scan_id" jsonschema:"newer scan"`
	PreviousScanID string `json:"previous_scan_id" jsonschema:"older scan of the same project"`
	Program        string `json:"program,omitempty" jsonschema:"limit to one program"`
	Env            string `json:"env,omitempty" jsonschema:"with program: limit to one environment"`
}

type mcpEnvs struct {
	ScanID  string `json:"scan_id" jsonschema:"scan ID"`
	Program string `json:"program" jsonschema:"program name"`
	A       string `json:"a" jsonschema:"first environment, e.g. INT"`
	B       string `json:"b" jsonschema:"second environment, e.g. PROD"`
}

func boolPtr(b bool) *bool { return &b }

var readOnlyTool = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}

const maxMCPOutput = 200000

// mcpCaller is the HTTP client of an MCP request, kept for the API calls made on its behalf.
type mcpCaller struct{ ip, host string }

type mcpCallerKey struct{}

func scopeQuery(program, env string, level int) url.Values {
	q := url.Values{}
	if program != "" {
		q.Set("kind", "program")
		q.Set("program", program)
		if env != "" {
			q.Set("env", env)
		}
	} else {
		q.Set("kind", "all")
	}
	if level > 0 {
		q.Set("level", strconv.Itoa(level))
	}
	return q
}

// apiGet performs a read-only API call for an MCP tool: GET path with the Authorization header auth.
type apiGet func(ctx context.Context, path, auth string) (status int, body string, err error)

// MCPServer exposes read-only tools that call this server's API with the caller's credentials:
// the API key of the HTTP request, or key for the stdio transport.
func (s *Server) MCPServer(key string) *mcp.Server {
	return newMCP(s.Version, key, func(ctx context.Context, path, auth string) (int, string, error) {
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		r.RemoteAddr = "127.0.0.1:0"
		if c, ok := ctx.Value(mcpCallerKey{}).(mcpCaller); ok {
			r.RemoteAddr, r.Host = net.JoinHostPort(c.ip, "0"), c.host
		}
		r.Header.Set("Authorization", auth)
		r.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		return rec.Code, rec.Body.String(), nil
	})
}

// RemoteMCP exposes the same tools for an ArchAnalyser instance reached at base, with an API key.
// The key only travels over HTTPS, or plain HTTP to this machine.
func RemoteMCP(version, base, key string) (*mcp.Server, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("the URL must look like https://archanalyser.example.com")
	}
	if host := u.Hostname(); u.Scheme == "http" && host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("use https: the API key must not travel in clear text")
	}
	if !strings.HasPrefix(key, "aak_") {
		return nil, errors.New("set ARCHANALYSER_API_KEY to a personal API key (aak_…)")
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	root := u.String()
	return newMCP(version, key, func(ctx context.Context, path, auth string) (int, string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+path, nil)
		if err != nil {
			return 0, "", err
		}
		req.Header.Set("Authorization", auth)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "archanalyser-mcp/"+version)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxMCPOutput+1))
		return resp.StatusCode, string(b), err
	}), nil
}

func newMCP(version, key string, get apiGet) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "archanalyser", Title: "ArchAnalyser", Version: version}, &mcp.ServerOptions{Instructions: mcpInstructions})
	call := func(ctx context.Context, req *mcp.CallToolRequest, path string, q url.Values) (*mcp.CallToolResult, any, error) {
		auth := ""
		if extra := req.GetExtra(); extra != nil && extra.Header != nil {
			auth = extra.Header.Get("Authorization")
		}
		if auth == "" && key != "" {
			auth = "Bearer " + key
		}
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		code, text, err := get(ctx, path, auth)
		if err != nil {
			text, code = "ArchAnalyser cannot be reached: "+err.Error(), http.StatusBadGateway
		}
		if len(text) > maxMCPOutput {
			text = strings.ToValidUTF8(text[:maxMCPOutput], "") + "\n… (truncated: narrow the scope)"
		}
		return &mcp.CallToolResult{IsError: code >= 400, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	}
	esc := url.PathEscape
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_whoami", Description: "The account of the API key: name, role, language.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, _ mcpNone) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/auth/me", nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_list_projects", Description: "Projects you can read, with their space, tags, default scope and last scan.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, _ mcpNone) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/projects", nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_project", Description: "A project, its AWS connection (no secret) and its scans, newest first.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpProject) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/projects/"+esc(in.ProjectID), nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_costs", Description: "Monthly cost of a project's AWS account by program and AWS service (last three months), from the last report read on the project page; never calls Cost Explorer itself.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpProject) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/projects/"+esc(in.ProjectID)+"/costs", nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_accounts_map", Description: "Every AWS account of a space and the links between them, from the latest finished scan of each project: for each account its projects, resource count, findings by severity, regions and whether it is in the space or only referenced by others; for each link a count per category (traffic, access, event, config) and example relations. A scan sees one account: references to accounts that no project of the space scans are known only from the scanned side.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpSpace) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/spaces/"+esc(in.SpaceID)+"/accounts-map", nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_outline", Description: "Programs and environments, entry points, VPCs, tags, resource counts and findings of a scan.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScan) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/outline", nil)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_search", Description: "Find resources of a scan by name, identifier or type (20 best matches).", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpSearch) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/search", url.Values{"q": {in.Query}})
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_resource", Description: "Everything known about one resource: properties, tags, relations, findings, flows and AWS console link.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpResource) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/node", url.Values{"node": {in.ResourceID}})
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_diagram", Description: "The architecture diagram of a scope: nodes in their containers (region, VPC, subnet tier) and typed links.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScoped) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/view", scopeQuery(in.Program, in.Env, in.Level))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_table", Description: "A table of a scope: services and roles, load balancer rules, target groups, security group rules, flow matrix (who may connect to what, on which ports), IAM roles, flows, resources, findings or missing permissions.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpTable) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/tables/"+esc(in.Table), scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_network_path", Description: "Whether a resource may open a connection to another on a port, step by step: security groups, network ACLs both ways, routes, peering or transit gateway.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpPath) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/path", url.Values{"from": {in.From}, "to": {in.To}, "port": {strconv.Itoa(in.Port)}, "protocol": {in.Protocol}})
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_security_matrix", Description: "Inbound security group matrix of a scope: sources, groups in use and allowed ports.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScope) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/sg-matrix", scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_recommendations", Description: "Recommendations for a scope: tag coverage, tags to add to each resource (program, environment), naming inconsistencies and findings grouped by check.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScope) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/recommendations", scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_compliance", Description: "Controls of CIS AWS Foundations 3.0.0, ISO 27001:2022 and DORA that the scan can check for a scope (failed, passed, not applicable), with the findings as evidence. Controls the scan cannot see are not listed.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScope) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/compliance", scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_iac", Description: "Infrastructure-as-code coverage of a scope: for each taggable resource, the tool its tags point to (CloudFormation, CDK, Terraform, Pulumi, Serverless/SAM, other), none or unknown (tags not read), with the stack when known. No marker is not proof of a hand-made resource.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScope) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/iac", scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_resilience", Description: "Single points of failure and recovery posture of a scope: per component (database, load balancer, ECS service, Auto Scaling group, instance, VPC function, EFS, ElastiCache) the availability zones, a verdict (redundant, single point of failure, not enough data) with its reason, backup retention days, Multi-AZ and replicas, plus the flows through a single point of failure. RTO and RPO cannot be read from an AWS account.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScope) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/resilience", scopeQuery(in.Program, in.Env, 0))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_c4", Description: "C4 view of a scope derived from the scan: level 1 system context (Internet users, other programs and AWS accounts, AWS-managed services used) or level 2 containers (entry points, compute, data stores, messaging, identity and secrets, with technology, underlying resources and relations with ports). format=mermaid returns Mermaid C4 text. Components (level 3) cannot be derived from AWS metadata.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpC4) (*mcp.CallToolResult, any, error) {
			q := scopeQuery(in.Program, in.Env, in.Level)
			if in.Format != "" {
				q.Set("format", in.Format)
			}
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/c4", q)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_list_decisions", Description: "Architecture decision records written by people for a project (title, status, date, context, decision, consequences, linked resources and supersession), by number. resource_id keeps the records linked to one resource.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpDecisions) (*mcp.CallToolResult, any, error) {
			q := url.Values{}
			if in.ResourceID != "" {
				q.Set("resource", in.ResourceID)
			}
			return call(ctx, req, "/api/projects/"+esc(in.ProjectID)+"/adrs", q)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_get_markdown", Description: "Markdown summary of a scope: key figures, Mermaid diagram and main tables.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpScoped) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/export/md", scopeQuery(in.Program, in.Env, in.Level))
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_compare_scans", Description: "What changed between an older and a newer scan: resources added, removed and changed, new and resolved findings.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpCompare) (*mcp.CallToolResult, any, error) {
			q := scopeQuery(in.Program, in.Env, 0)
			q.Set("with", in.PreviousScanID)
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/diff", q)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "archanalyser_compare_environments", Description: "Differences between two environments of a program in one scan.", Annotations: readOnlyTool},
		func(ctx context.Context, req *mcp.CallToolRequest, in mcpEnvs) (*mcp.CallToolResult, any, error) {
			return call(ctx, req, "/api/scans/"+esc(in.ScanID)+"/envdiff", url.Values{"program": {in.Program}, "a": {in.A}, "b": {in.B}})
		})
	return srv
}

// mcpHandler serves the MCP server over streamable HTTP, without sessions, to clients holding an API key.
// The localhost Host check of the SDK is off: it would refuse a local reverse proxy, and DNS rebinding
// cannot use ambient credentials here since every request must carry a personal API key.
func (s *Server) mcpHandler() http.Handler {
	srv := s.MCPServer("")
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, DisableLocalhostProtection: true, MaxRequestBodyBytes: 1 << 20,
	})
	return s.user(func(w http.ResponseWriter, r *http.Request, a *Auth) {
		if !a.APIKey {
			writeError(w, http.StatusUnauthorized, "api_key_required", "use a personal API key: Authorization: Bearer aak_…")
			return
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mcpCallerKey{}, mcpCaller{ip: s.clientIP(r), host: r.Host})))
	})
}
