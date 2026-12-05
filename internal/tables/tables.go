// Package tables turns a scan into tables (shown in the explorer and exported to spreadsheets).
package tables

import (
	"fmt"
	"sort"
	"strings"

	"archanalyser/internal/catalog"
	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/view"
)

// Column describes one column.
type Column struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind,omitempty"` // text (default) | number | code | ref | severity | list
}

// Table is a named set of rows; the "_id" cell of a row is the resource it describes.
type Table struct {
	Name    string              `json:"name"`
	Title   string              `json:"title"`
	Columns []Column            `json:"columns"`
	Rows    []map[string]string `json:"rows"`
}

// Names lists the available tables, in display order.
var Names = []string{"services", "lb-rules", "target-groups", "sg-rules", "flow-matrix", "iam-roles", "flows", "resources", "findings", "permissions"}

type ctx struct {
	s     *graph.Scan
	lang  string
	scope map[string]bool // nil: everything
	byID  map[string]*graph.Node
	types map[string]string
	out   map[string][]graph.Edge
	in    map[string][]graph.Edge
}

// Build returns one table, restricted to the resources of scope when not nil.
func Build(s *graph.Scan, name, lang string, scope map[string]bool) *Table {
	if scope != nil {
		// the security groups of the resources in scope belong to it (their rules are part of the picture)
		ext := make(map[string]bool, len(scope))
		for id := range scope {
			ext[id] = true
		}
		for _, e := range s.Edges {
			if e.Kind == graph.HasSG && scope[e.From] {
				ext[e.To] = true
			}
		}
		scope = ext
	}
	c := &ctx{s: s, lang: lang, scope: scope, byID: map[string]*graph.Node{}, types: map[string]string{}, out: map[string][]graph.Edge{}, in: map[string][]graph.Edge{}}
	for _, n := range s.Nodes {
		c.byID[n.ID] = n
		c.types[n.ID] = view.Type(n)
	}
	for _, e := range s.Edges {
		c.out[e.From] = append(c.out[e.From], e)
		c.in[e.To] = append(c.in[e.To], e)
	}
	var t *Table
	switch name {
	case "services":
		t = c.services()
	case "lb-rules":
		t = c.lbRules()
	case "target-groups":
		t = c.targetGroups()
	case "sg-rules":
		t = c.sgRules()
	case "flow-matrix":
		t = c.flowMatrix()
	case "iam-roles":
		t = c.roles()
	case "flows":
		t = c.flows()
	case "resources":
		t = c.resources()
	case "findings":
		t = c.findings()
	case "permissions":
		t = c.permissions()
	default:
		return nil
	}
	t.Name, t.Title = name, i18n.T(lang, "table."+name)
	for i := range t.Columns {
		t.Columns[i].Label = i18n.T(lang, "col."+t.Columns[i].Key)
	}
	if t.Rows == nil {
		t.Rows = []map[string]string{}
	}
	return t
}

func (c *ctx) in_(id string) bool { return c.scope == nil || c.scope[id] }

func (c *ctx) name(id string) string {
	if n := c.byID[id]; n != nil && n.Name != "" {
		return n.Name
	}
	return id
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprint(x)
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, str(e))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}

func list(xs []string) string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return strings.Join(out, "\n")
}

func col(key string, kind ...string) Column {
	k := ""
	if len(kind) > 0 {
		k = kind[0]
	}
	return Column{Key: key, Kind: k}
}

// rolesOf returns the roles used by a compute resource, labelled (task role, execution role).
func (c *ctx) rolesOf(id string) [][2]string {
	var out [][2]string
	add := func(from string) {
		for _, e := range c.out[from] {
			if e.Kind == graph.Assumes {
				out = append(out, [2]string{e.To, e.Label})
			}
		}
	}
	add(id)
	for _, e := range c.out[id] {
		if e.Kind == graph.Runs {
			add(e.To)
		}
	}
	return out
}

// access summarises what a role can reach.
func (c *ctx) access(role string) []string {
	var out []string
	for _, e := range c.out[role] {
		if e.Kind != graph.CanAccess {
			continue
		}
		label := e.Label
		if len(label) > 120 {
			label = label[:117] + "…"
		}
		out = append(out, c.types[e.To]+" "+c.name(e.To)+" ("+label+")")
	}
	sort.Strings(out)
	return out
}

func (c *ctx) neighbours(id, kind string, dir string) []string {
	var out []string
	if dir == "out" {
		for _, e := range c.out[id] {
			if e.Kind == kind {
				out = append(out, e.To)
			}
		}
	} else {
		for _, e := range c.in[id] {
			if e.Kind == kind {
				out = append(out, e.From)
			}
		}
	}
	return out
}

func (c *ctx) names(ids []string) []string {
	var out []string
	for _, id := range ids {
		out = append(out, c.name(id))
	}
	return out
}

func (c *ctx) services() *Table {
	t := &Table{Columns: []Column{col("name", "ref"), col("type"), col("program"), col("env"), col("runtime"), col("tasks"), col("taskRole", "list"),
		col("executionRole", "list"), col("access", "list"), col("images", "list"), col("variables", "number"), col("secrets", "list"),
		col("network"), col("securityGroups", "list"), col("entryPoints", "list")}}
	entries := map[string][]string{}
	for _, f := range c.s.Flows {
		if len(f.Hops) > 0 {
			last := f.Hops[len(f.Hops)-1].Node
			entries[last] = append(entries[last], c.name(f.Entry))
		}
	}
	for _, n := range c.s.Nodes {
		typ := c.types[n.ID]
		if typ != "ecs:service" && typ != "lambda:function" && typ != "ec2:instance" || !c.in_(n.ID) {
			continue
		}
		row := map[string]string{"_id": n.ID, "name": n.Name, "type": typ, "program": n.Program, "env": n.Env}
		var taskRoles, execRoles, access, images, secrets []string
		vars := 0
		for _, r := range c.rolesOf(n.ID) {
			if r[1] == "execution role" {
				execRoles = append(execRoles, c.name(r[0]))
			} else {
				taskRoles = append(taskRoles, c.name(r[0]))
				access = append(access, c.access(r[0])...)
			}
		}
		switch typ {
		case "ecs:service":
			row["runtime"] = str(n.Props["launchType"])
			row["tasks"] = str(n.Props["running"]) + "/" + str(n.Props["desired"])
			for _, td := range c.neighbours(n.ID, graph.Runs, "out") {
				if tdn := c.byID[td]; tdn != nil {
					if cs, ok := tdn.Props["containers"].([]any); ok {
						for _, ci := range cs {
							cm, _ := ci.(map[string]any)
							images = append(images, str(cm["image"]))
							if env, ok := cm["env"].([]any); ok {
								vars += len(env)
							}
							if ss, ok := cm["secrets"].([]any); ok {
								for _, si := range ss {
									sm, _ := si.(map[string]any)
									secrets = append(secrets, str(sm["name"]))
								}
							}
						}
					}
				}
			}
			if n.Props["assignPublicIp"] == "ENABLED" {
				row["network"] = "public IP"
			}
		case "lambda:function":
			row["runtime"] = str(n.Props["runtime"])
			if env, ok := n.Props["env"].([]any); ok {
				vars = len(env)
			}
		case "ec2:instance":
			row["runtime"] = str(n.Props["instanceType"])
		}
		subnets := c.neighbours(n.ID, graph.InSubnet, "out")
		if len(subnets) > 0 {
			pub := true
			for _, s := range subnets {
				if sn := c.byID[s]; sn == nil || sn.Props["public"] != true {
					pub = false
				}
			}
			tier := "private subnets"
			if pub {
				tier = "public subnets"
			}
			row["network"] = strings.TrimSpace(tier + " " + row["network"])
		} else if typ == "lambda:function" {
			row["network"] = "outside VPC"
		}
		row["taskRole"], row["executionRole"], row["access"] = list(taskRoles), list(execRoles), list(access)
		row["images"], row["secrets"] = list(images), list(secrets)
		row["variables"] = fmt.Sprint(vars)
		row["securityGroups"] = list(c.names(c.neighbours(n.ID, graph.HasSG, "out")))
		row["entryPoints"] = list(entries[n.ID])
		t.Rows = append(t.Rows, row)
	}
	sortRows(t.Rows, "type", "name")
	return t
}

func (c *ctx) lbRules() *Table {
	t := &Table{Columns: []Column{col("loadBalancer", "ref"), col("listener"), col("priority", "number"), col("conditions", "code"), col("action"), col("targetGroups", "list")}}
	for _, lb := range c.s.Nodes {
		if c.types[lb.ID] != "elbv2:load-balancer" || !c.in_(lb.ID) {
			continue
		}
		for _, l := range c.neighbours(lb.ID, graph.Contains, "out") {
			ln := c.byID[l]
			if ln == nil || c.types[l] != "elbv2:listener" {
				continue
			}
			tgs := c.names(c.neighbours(l, graph.RoutesTo, "out"))
			t.Rows = append(t.Rows, map[string]string{"_id": lb.ID, "loadBalancer": lb.Name, "listener": ln.Name, "priority": "default",
				"conditions": "", "action": str(ln.Props["default"]), "targetGroups": list(tgs)})
			for _, r := range c.neighbours(l, graph.Contains, "out") {
				rn := c.byID[r]
				if rn == nil {
					continue
				}
				t.Rows = append(t.Rows, map[string]string{"_id": lb.ID, "loadBalancer": lb.Name, "listener": ln.Name, "priority": str(rn.Props["priority"]),
					"conditions": str(rn.Props["conditions"]), "action": str(rn.Props["actions"]), "targetGroups": list(c.names(c.neighbours(r, graph.RoutesTo, "out")))})
			}
		}
	}
	sort.SliceStable(t.Rows, func(i, j int) bool {
		a, b := t.Rows[i], t.Rows[j]
		if a["loadBalancer"] != b["loadBalancer"] {
			return a["loadBalancer"] < b["loadBalancer"]
		}
		if a["listener"] != b["listener"] {
			return a["listener"] < b["listener"]
		}
		return prio(a["priority"]) < prio(b["priority"])
	})
	return t
}

func prio(p string) int {
	var n int
	if _, err := fmt.Sscanf(p, "%d", &n); err != nil {
		return 1 << 30
	}
	return n
}

func (c *ctx) targetGroups() *Table {
	t := &Table{Columns: []Column{col("name", "ref"), col("loadBalancers", "list"), col("protocol"), col("targetType"), col("healthCheck", "code"),
		col("health"), col("targets", "list")}}
	for _, n := range c.s.Nodes {
		if c.types[n.ID] != "elbv2:target-group" || !c.in_(n.ID) {
			continue
		}
		var lbs []string
		for _, r := range c.neighbours(n.ID, graph.RoutesTo, "in") {
			// rule or listener -> listener -> load balancer
			cur := r
			for i := 0; i < 3 && c.types[cur] != "elbv2:load-balancer"; i++ {
				parents := c.neighbours(cur, graph.Contains, "in")
				if len(parents) == 0 {
					break
				}
				cur = parents[0]
			}
			if c.types[cur] == "elbv2:load-balancer" {
				lbs = append(lbs, c.name(cur))
			}
		}
		var targets []string
		for _, e := range c.out[n.ID] {
			if e.Kind == graph.Targets {
				state := ""
				if e.Props != nil {
					state = str(e.Props["state"])
				}
				targets = append(targets, strings.TrimSpace(c.types[e.To]+" "+c.name(e.To)+" :"+e.Label+" "+state))
			}
		}
		t.Rows = append(t.Rows, map[string]string{"_id": n.ID, "name": n.Name, "loadBalancers": list(lbs),
			"protocol": str(n.Props["protocol"]) + ":" + str(n.Props["port"]), "targetType": str(n.Props["targetType"]),
			"healthCheck": strings.TrimSpace(str(n.Props["healthCheckPath"]) + " " + str(n.Props["healthyCodes"])),
			"health":      str(n.Props["healthy"]) + "/" + str(n.Props["registered"]), "targets": list(targets)})
	}
	sortRows(t.Rows, "name")
	return t
}

func (c *ctx) sgRules() *Table {
	t := &Table{Columns: []Column{col("securityGroup", "ref"), col("groupId", "code"), col("direction"), col("ports", "code"), col("peer", "code"),
		col("peerName"), col("usedBy", "list")}}
	sgNames := map[string]string{}
	for _, n := range c.s.Nodes {
		if c.types[n.ID] == "ec2:security-group" {
			sgNames[str(n.Props["groupId"])] = n.Name
		}
	}
	for _, n := range c.s.Nodes {
		if c.types[n.ID] != "ec2:security-group" || !c.in_(n.ID) {
			continue
		}
		var users []string
		for _, u := range c.neighbours(n.ID, graph.HasSG, "in") {
			if c.types[u] == "ec2:network-interface" {
				continue // shown through their owners
			}
			users = append(users, c.types[u]+" "+c.name(u))
		}
		for _, dir := range []string{"ingress", "egress"} {
			rules, _ := n.Props[dir].([]any)
			for _, ri := range rules {
				rm, _ := ri.(map[string]any)
				peers, _ := rm["sources"].([]any)
				for _, p := range peers {
					peer := str(p)
					t.Rows = append(t.Rows, map[string]string{"_id": n.ID, "securityGroup": n.Name, "groupId": str(n.Props["groupId"]),
						"direction": i18n.T(c.lang, "dir."+dir), "ports": str(rm["ports"]), "peer": peer, "peerName": sgNames[peer], "usedBy": list(users)})
				}
			}
		}
	}
	return t
}

func (c *ctx) roles() *Table {
	t := &Table{Columns: []Column{col("name", "ref"), col("trustedBy", "list"), col("usedBy", "list"), col("policies", "list"), col("access", "list"), col("lastUsed")}}
	for _, n := range c.s.Nodes {
		if c.types[n.ID] != "iam:role" || !c.in_(n.ID) {
			continue
		}
		var users []string
		for _, e := range c.in[n.ID] {
			if e.Kind != graph.Assumes {
				continue
			}
			u := e.From
			if c.types[u] == "ecs:task-definition" {
				for _, s := range c.neighbours(u, graph.Runs, "in") {
					users = append(users, "ecs:service "+c.name(s)+" ("+e.Label+")")
				}
				continue
			}
			users = append(users, c.types[u]+" "+c.name(u))
		}
		var trusted, policies []string
		if tb, ok := n.Props["trustedBy"].([]any); ok {
			for _, x := range tb {
				trusted = append(trusted, str(x))
			}
		}
		if mp, ok := n.Props["managedPolicies"].([]any); ok {
			for _, x := range mp {
				policies = append(policies, str(x))
			}
		}
		t.Rows = append(t.Rows, map[string]string{"_id": n.ID, "name": n.Name, "trustedBy": list(trusted), "usedBy": list(users),
			"policies": list(policies), "access": list(c.access(n.ID)), "lastUsed": str(n.Props["lastUsed"])})
	}
	sortRows(t.Rows, "name")
	return t
}

func (c *ctx) flows() *Table {
	t := &Table{Columns: []Column{col("entry", "ref"), col("program"), col("env"), col("path", "list"), col("dependencies", "list")}}
	for _, f := range c.s.Flows {
		inScope := c.scope == nil
		var path, deps []string
		for _, h := range f.Hops {
			inScope = inScope || c.scope[h.Node]
			step := c.name(h.Node)
			if h.Label != "" {
				step += "  [" + h.Label + "]"
			}
			path = append(path, step)
		}
		for _, h := range f.Deps {
			d := c.types[h.Node] + " " + c.name(h.Node)
			if h.Label != "" {
				d += " (" + h.Label + ")"
			}
			deps = append(deps, d)
		}
		if !inScope {
			continue
		}
		t.Rows = append(t.Rows, map[string]string{"_id": f.Entry, "entry": c.name(f.Entry), "program": f.Program, "env": f.Env,
			"path": strings.Join(path, "\n→ "), "dependencies": list(deps)})
	}
	sortRows(t.Rows, "program", "env", "entry")
	return t
}

func (c *ctx) resources() *Table {
	t := &Table{Columns: []Column{col("type"), col("name", "ref"), col("program"), col("env"), col("region"), col("arn", "code")}}
	for _, n := range c.s.Nodes {
		if !c.in_(n.ID) {
			continue
		}
		typ := c.types[n.ID]
		if typ == "net:ip" || typ == "ec2:network-interface" {
			continue
		}
		t.Rows = append(t.Rows, map[string]string{"_id": n.ID, "type": typ, "name": n.Name, "program": n.Program, "env": n.Env, "region": n.Region, "arn": n.ID})
	}
	sortRows(t.Rows, "type", "name")
	return t
}

func (c *ctx) findings() *Table {
	t := &Table{Columns: []Column{col("severity", "severity"), col("check"), col("resource", "ref"), col("detail")}}
	for _, f := range c.s.Findings {
		if !c.in_(f.Resource) {
			continue
		}
		t.Rows = append(t.Rows, map[string]string{"_id": f.Resource, "severity": f.Severity, "check": f.Check, "resource": c.name(f.Resource), "detail": f.Detail})
	}
	order := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	sort.SliceStable(t.Rows, func(i, j int) bool { return order[t.Rows[i]["severity"]] < order[t.Rows[j]["severity"]] })
	return t
}

func (c *ctx) permissions() *Table {
	t := &Table{Columns: []Column{col("action", "code"), col("region"), col("status"), col("feature"), col("explanation"), col("coveredBy", "list")}}
	for _, call := range c.s.Calls {
		if call.Denied == 0 && call.Failed == 0 {
			continue
		}
		status := "denied"
		if call.Denied == 0 {
			status = "failed"
		}
		feature, text := catalog.Describe(call.Action, c.lang)
		t.Rows = append(t.Rows, map[string]string{"action": call.Action, "region": call.Region, "status": i18n.T(c.lang, "status."+status),
			"feature": feature, "explanation": text, "coveredBy": list(catalog.CoveredBy(call.Action))})
	}
	sortRows(t.Rows, "status", "action")
	return t
}

func sortRows(rows []map[string]string, keys ...string) {
	sort.SliceStable(rows, func(i, j int) bool {
		for _, k := range keys {
			if rows[i][k] != rows[j][k] {
				return rows[i][k] < rows[j][k]
			}
		}
		return false
	})
}
