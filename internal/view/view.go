// Package view turns a scan into diagrams: a scope, a level of detail, containers and contracted paths.
package view

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"archanalyser/internal/analyze"
	"archanalyser/internal/collect"
	"archanalyser/internal/graph"
)

// Scope selects part of a scan.
type Scope struct {
	Kind     string `json:"kind"` // all | program | entry | vpc | tag | keyword
	Program  string `json:"program,omitempty"`
	Env      string `json:"env,omitempty"`
	Entry    string `json:"entry,omitempty"`
	VPC      string `json:"vpc,omitempty"` // one or several VPC IDs, comma-separated
	TagKey   string `json:"tagKey,omitempty"`
	TagValue string `json:"tagValue,omitempty"`
	Keywords string `json:"keywords,omitempty"` // words separated by spaces or commas: resources containing any of them
}

// VPCs returns the VPC IDs of a vpc scope.
func (sc Scope) VPCs() []string {
	var out []string
	for _, v := range strings.Split(sc.VPC, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Words returns the keywords of a keyword scope, lower-cased (at most 10, of 2 characters or more).
func (sc Scope) Words() []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(sc.Keywords), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' }) {
		if len(w) >= 2 && len(w) <= 100 && !seen[w] && len(out) < 10 {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// Options configures a view.
type Options struct {
	Level    int    // 1 overview, 2 services and network, 3 detailed
	Scope    Scope  //
	Focus    string // node ID: neighbourhood of one resource
	Depth    int    // focus depth
	MaxNodes int
}

// Node is a resource drawn in a view.
type Node struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Category string         `json:"category"`
	Name     string         `json:"name"`
	Sub      string         `json:"sub,omitempty"`
	Parent   string         `json:"parent,omitempty"`
	Region   string         `json:"region,omitempty"`
	Account  string         `json:"account,omitempty"`
	Program  string         `json:"program,omitempty"`
	Env      string         `json:"env,omitempty"`
	Badges   []string       `json:"badges,omitempty"`
	Findings map[string]int `json:"findings,omitempty"`
	Stub     bool           `json:"stub,omitempty"`
}

// Group is a container: region, VPC, subnet tier, edge, external, global, other AWS account.
type Group struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	Sub    string `json:"sub,omitempty"`
	Parent string `json:"parent,omitempty"`
}

// Edge is a relation drawn in a view; contracted edges summarise a path through hidden resources.
type Edge struct {
	ID     string   `json:"id"`
	Source string   `json:"source"`
	Target string   `json:"target"`
	Class  string   `json:"class"` // traffic | network | access | event | config | structure
	Kind   string   `json:"kind"`
	Label  string   `json:"label,omitempty"`
	Via    []string `json:"via,omitempty"` // hidden resources crossed
	Count  int      `json:"count"`
}

// View is a diagram.
type View struct {
	Level     int     `json:"level"`
	Nodes     []Node  `json:"nodes"`
	Groups    []Group `json:"groups"`
	Edges     []Edge  `json:"edges"`
	Total     int     `json:"total"`
	Truncated bool    `json:"truncated"`
}

// Type returns the canonical type of a node (stubs of older scans included).
func Type(n *graph.Node) string {
	if n.Props != nil && n.Props["stub"] == true && strings.HasPrefix(n.ID, "arn:") {
		t, _ := analyze.StubType(n.ID)
		return t
	}
	return n.Type
}

// Category groups types for colours and layout.
func Category(t string) string {
	p := t
	if i := strings.Index(t, ":"); i >= 0 {
		p = t[:i]
	}
	switch {
	case t == "net:host" || p == "route53":
		return "dns"
	case p == "net" || p == "aws":
		return "external"
	case p == "cloudfront" || p == "apigateway" || p == "elbv2" || p == "elb" || p == "execute-api":
		return "edge"
	case p == "ecs" || p == "lambda" || p == "eks" || p == "ecr" || t == "ec2:instance" || p == "autoscaling":
		return "compute"
	case p == "rds" || p == "dynamodb" || p == "s3" || p == "elasticache" || p == "efs":
		return "data"
	case p == "sqs" || p == "sns" || p == "events":
		return "messaging"
	case p == "ec2":
		return "network"
	case p == "iam" || p == "cognito-idp":
		return "identity"
	case p == "kms" || p == "secretsmanager" || p == "ssm" || p == "wafv2" || p == "acm":
		return "security"
	case p == "logs" || p == "cloudwatch" || p == "cloudtrail" || p == "backup":
		return "observability"
	}
	return "other"
}

var level1 = set("net:internet", "net:host", "cloudfront:distribution", "apigateway:rest-api", "apigateway:http-api", "elbv2:load-balancer", "elb:load-balancer",
	"ecs:service", "lambda:function", "ec2:instance", "eks:cluster", "autoscaling:group", "rds:instance", "rds:cluster", "dynamodb:table", "s3:bucket",
	"sqs:queue", "sns:topic", "elasticache:cluster", "efs:file-system")

var level2 = union(level1, set("elbv2:target-group", "ec2:nat-gateway", "ec2:internet-gateway", "ec2:vpc-endpoint", "ec2:vpc-peering", "ec2:transit-gateway-attachment",
	"ec2:vpn-connection", "wafv2:web-acl", "events:rule", "cognito-idp:userpool", "ecr:repository", "net:cidr", "net:ip", "aws:service", "ec2:prefix-list"))

// never drawn as nodes: containers or pure plumbing
var neverNode = set("ec2:vpc", "ec2:subnet", "aws:account")

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func union(a, b map[string]bool) map[string]bool {
	m := map[string]bool{}
	for k := range a {
		m[k] = true
	}
	for k := range b {
		m[k] = true
	}
	return m
}

func keepAt(level int, typ string) bool {
	if neverNode[typ] {
		return false
	}
	switch level {
	case 1:
		return level1[typ]
	case 2:
		return level2[typ]
	}
	return true
}

// Class of an original edge kind.
func Class(kind string) string {
	switch kind {
	case graph.Alias, graph.RoutesTo, graph.Targets:
		return "traffic"
	case graph.ReachesSG, graph.Allows:
		return "network"
	case graph.CanAccess, graph.Assumes:
		return "access"
	case graph.Triggers:
		return "event"
	case graph.ProtectBy, graph.UsesCert, graph.EncryptBy, graph.LogsTo, graph.SecretRef, graph.UsesImage, graph.Monitors, graph.BacksUp:
		return "config"
	}
	return "structure"
}

type index struct {
	s       *graph.Scan
	byID    map[string]*graph.Node
	types   map[string]string
	out     map[string][]graph.Edge
	in      map[string][]graph.Edge
	taskSvc map[string]string // ecs:task -> ecs:service
	vpcs    map[string]string // memo of vpcOf
	account string            // the scanned account
}

func newIndex(s *graph.Scan) *index {
	ix := &index{s: s, byID: map[string]*graph.Node{}, types: map[string]string{}, out: map[string][]graph.Edge{}, in: map[string][]graph.Edge{}, taskSvc: map[string]string{},
		vpcs: map[string]string{}}
	if len(s.Accounts) > 0 {
		ix.account = s.Accounts[0].ID
	}
	for _, n := range s.Nodes {
		ix.byID[n.ID] = n
		ix.types[n.ID] = Type(n)
	}
	for _, e := range s.Edges {
		ix.out[e.From] = append(ix.out[e.From], e)
		ix.in[e.To] = append(ix.in[e.To], e)
		if e.Kind == graph.Contains && ix.types[e.From] == "ecs:service" && ix.types[e.To] == "ecs:task" {
			ix.taskSvc[e.To] = e.From
		}
	}
	return ix
}

// followable tells whether a path may continue through an edge, given the kind used to arrive.
func (ix *index) followable(e graph.Edge, arrived string) bool {
	from := ix.types[e.From]
	switch e.Kind {
	case graph.Alias, graph.RoutesTo, graph.Targets, graph.Runs, graph.Triggers, graph.ReachesSG:
		return true
	case graph.Contains:
		return from == "elbv2:load-balancer" || from == "elbv2:listener"
	case graph.AttachedTo:
		return from == "ec2:network-interface"
	case graph.Assumes:
		return true
	case graph.CanAccess:
		return from == "iam:role" && arrived != graph.CanAccess
	}
	return false
}

// Scoped returns the resources selected by a scope (before the level filter) and the seeds
// (resources matched directly, kept even when isolated).
func Scoped(s *graph.Scan, sc Scope) (all map[string]bool, seeds map[string]bool) {
	ix := newIndex(s)
	return ix.scoped(sc)
}

func (ix *index) scoped(sc Scope) (map[string]bool, map[string]bool) {
	in, seeds := map[string]bool{}, map[string]bool{}
	addFlow := func(f graph.Flow) {
		for _, h := range f.Hops {
			in[h.Node] = true
		}
		for _, h := range f.Deps {
			in[h.Node] = true
		}
	}
	switch sc.Kind {
	case "program":
		for _, n := range ix.s.Nodes {
			if n.Program == sc.Program && (sc.Env == "" || n.Env == sc.Env) {
				in[n.ID], seeds[n.ID] = true, true
			}
		}
		for _, f := range ix.s.Flows {
			if f.Program == sc.Program && (sc.Env == "" || f.Env == sc.Env) {
				addFlow(f)
			}
		}
		ix.addNeighbours(in, seeds)
	case "entry":
		in[sc.Entry], seeds[sc.Entry] = true, true
		for _, f := range ix.s.Flows {
			if f.Entry == sc.Entry {
				addFlow(f)
			}
		}
		for _, e := range ix.out[sc.Entry] {
			in[e.To] = true
		}
	case "vpc":
		want := map[string]bool{}
		for _, v := range sc.VPCs() {
			want[v] = true
		}
		for id := range ix.byID {
			if want[ix.vpcOf(id)] {
				in[id], seeds[id] = true, true
			}
		}
		// the whole paths that reach the VPC: DNS names, CloudFront, data stores outside it
		ix.addFlows(in, seeds)
		ix.addNeighbours(in, seeds)
	case "tag":
		for _, n := range ix.s.Nodes {
			if v, ok := n.Tags[sc.TagKey]; ok && (sc.TagValue == "" || v == sc.TagValue) {
				in[n.ID], seeds[n.ID] = true, true
			}
		}
		ix.addFlows(in, seeds)
		ix.addNeighbours(in, seeds)
	case "keyword":
		words := sc.Words()
		for _, n := range ix.s.Nodes {
			if len(words) > 0 && n.Type != "net:internet" && matchesAny(n, words) {
				in[n.ID], seeds[n.ID] = true, true
			}
		}
		ix.addFlows(in, seeds)
		ix.addNeighbours(in, seeds)
	default:
		for id := range ix.byID {
			in[id] = true
		}
	}
	return in, seeds
}

// matchesAny tells whether a resource name, ID, program or tag value contains one of the words.
func matchesAny(n *graph.Node, words []string) bool {
	hay := []string{strings.ToLower(n.Name), strings.ToLower(n.ID), strings.ToLower(n.Program)}
	for _, v := range n.Tags {
		hay = append(hay, strings.ToLower(v))
	}
	for _, w := range words {
		for _, h := range hay {
			if strings.Contains(h, w) {
				return true
			}
		}
	}
	return false
}

// addFlows adds every flow that crosses a seed, from its entry point to its dependencies.
func (ix *index) addFlows(in, seeds map[string]bool) {
	for _, f := range ix.s.Flows {
		hit := seeds[f.Entry]
		for _, h := range f.Hops {
			hit = hit || seeds[h.Node]
		}
		if !hit {
			continue
		}
		for _, h := range f.Hops {
			in[h.Node] = true
		}
		for _, h := range f.Deps {
			in[h.Node] = true
		}
	}
}

// addNeighbours adds what the seeds route to or access (one or a few hops through plumbing).
func (ix *index) addNeighbours(in, seeds map[string]bool) {
	for id := range seeds {
		for _, e := range ix.out[id] {
			if Class(e.Kind) != "structure" || e.Kind == graph.Runs || e.Kind == graph.InSubnet {
				in[e.To] = true
			}
		}
		for _, e := range ix.in[id] {
			if Class(e.Kind) == "traffic" || Class(e.Kind) == "network" || e.Kind == graph.Triggers {
				in[e.From] = true
			}
		}
	}
	// roles of the task definitions and functions, and what they access
	for id := range in {
		t := ix.types[id]
		if t == "ecs:task-definition" || t == "lambda:function" {
			for _, e := range ix.out[id] {
				if e.Kind == graph.Assumes {
					in[e.To] = true
					for _, a := range ix.out[e.To] {
						if a.Kind == graph.CanAccess {
							in[a.To] = true
						}
					}
				}
			}
		}
	}
}

func (ix *index) subnetsOf(id string) []string {
	var subs []string
	for _, e := range ix.out[id] {
		if e.Kind == graph.InSubnet {
			subs = append(subs, e.To)
		}
	}
	if len(subs) == 0 && ix.types[id] == "ecs:task" {
		for _, e := range ix.in[id] {
			if e.Kind == graph.AttachedTo && ix.types[e.From] == "ec2:network-interface" {
				subs = append(subs, ix.subnetsOf(e.From)...)
			}
		}
	}
	return subs
}

func (ix *index) vpcOf(id string) string {
	if v, ok := ix.vpcs[id]; ok {
		return v
	}
	ix.vpcs[id] = "" // a cycle ends here
	v := ix.findVPC(id)
	ix.vpcs[id] = v
	return v
}

func (ix *index) findVPC(id string) string {
	n := ix.byID[id]
	if n == nil {
		return ""
	}
	if ix.types[id] == "ec2:vpc" {
		return id
	}
	if ix.types[id] == "ec2:subnet" {
		for _, e := range ix.in[id] {
			if e.Kind == graph.Contains && ix.types[e.From] == "ec2:vpc" {
				return e.From
			}
		}
	}
	for _, sub := range ix.subnetsOf(id) {
		if v := ix.vpcOf(sub); v != "" {
			return v
		}
	}
	for _, e := range ix.in[id] {
		if e.Kind == graph.Contains && ix.types[e.From] == "ec2:vpc" {
			return e.From
		}
	}
	if v, ok := n.Props["vpcId"].(string); ok && v != "" {
		for _, cand := range ix.s.Nodes {
			if ix.types[cand.ID] == "ec2:vpc" && (cand.Props["vpcId"] == v || strings.HasSuffix(cand.ID, "/"+v)) {
				return cand.ID
			}
		}
	}
	if svc, ok := ix.taskSvc[id]; ok {
		return ix.vpcOf(svc)
	}
	return ""
}

// tierOf tells whether a resource sits in public subnets only.
func (ix *index) tierOf(id string) string {
	subs := ix.subnetsOf(id)
	if len(subs) == 0 {
		return ""
	}
	for _, s := range subs {
		if n := ix.byID[s]; n == nil || n.Props["public"] != true {
			return "private"
		}
	}
	return "public"
}

// appRoles returns the IAM roles a service or function runs with (not the role of the ECS agent).
func (ix *index) appRoles(id string) []string {
	var roles []string
	switch ix.types[id] {
	case "ecs:service":
		for _, e := range ix.out[id] {
			if e.Kind != graph.Runs {
				continue
			}
			for _, e2 := range ix.out[e.To] {
				if e2.Kind == graph.Assumes && e2.Label == "task role" && ix.byID[e2.To] != nil {
					roles = append(roles, e2.To)
				}
			}
		}
	case "lambda:function", "ec2:instance":
		for _, e := range ix.out[id] {
			if e.Kind == graph.Assumes && ix.byID[e.To] != nil {
				roles = append(roles, e.To)
			}
		}
	}
	return roles
}

const internetID = "internet"

// internetEdges links the Internet to the entry points drawn without incoming traffic (public
// names, CloudFront, internet-facing load balancers, APIs). Those of the entry points container
// share one edge to the container; an open security group edge to another entry becomes its
// traffic edge.
func (ix *index) internetEdges(kept map[string]bool, edges []Edge) []Edge {
	entries := map[string]bool{}
	for _, f := range ix.s.Flows {
		entries[f.Entry] = true
	}
	routed := map[string]bool{}
	for _, e := range edges {
		if e.Class == "traffic" {
			routed[e.Target] = true
		}
	}
	var todo []string
	for id := range kept {
		if entries[id] && !routed[id] && !ix.privateHost(id) && ix.byID[id].Props["stub"] != true {
			todo = append(todo, id)
		}
	}
	if len(todo) == 0 {
		return edges
	}
	sort.Strings(todo)
	if ix.byID[internetID] == nil {
		n := &graph.Node{ID: internetID, Type: "net:internet", Name: "Internet"}
		ix.byID[internetID], ix.types[internetID] = n, n.Type
	}
	kept[internetID] = true
	grouped := 0
	for _, id := range todo {
		if n := ix.byID[id]; ix.inEdgeGroup(ix.types[id], n) && (n.Account == "" || n.Account == ix.account || ix.account == "") {
			grouped++
			continue
		}
		folded := false
		for i := range edges {
			if edges[i].Source == internetID && edges[i].Target == id && edges[i].Class == "network" {
				edges[i].Class, edges[i].Kind, folded = "traffic", "entry", true
			}
		}
		if !folded {
			h := sha1.Sum([]byte(internetID + "\x00" + id + "\x00traffic")) // nosemgrep: go.lang.security.audit.crypto.use_of_weak_crypto.use-of-sha1 -- a short stable identifier, not a security control
			edges = append(edges, Edge{ID: hex.EncodeToString(h[:8]), Source: internetID, Target: id, Class: "traffic", Kind: "entry", Count: 1})
		}
	}
	if grouped > 0 {
		h := sha1.Sum([]byte(internetID + "\x00edge\x00traffic")) // nosemgrep: go.lang.security.audit.crypto.use_of_weak_crypto.use-of-sha1 -- a short stable identifier, not a security control
		edges = append(edges, Edge{ID: hex.EncodeToString(h[:8]), Source: internetID, Target: "edge", Class: "traffic", Kind: "entry", Count: grouped})
	}
	return edges
}

// inEdgeGroup tells the types drawn in the entry points container.
func (ix *index) inEdgeGroup(t string, n *graph.Node) bool {
	return Category(t) == "dns" || t == "cloudfront:distribution" || t == "cloudfront:function" || t == "apigateway:rest-api" || t == "apigateway:http-api" ||
		t == "wafv2:web-acl" && n != nil && n.Props["scope"] == "CLOUDFRONT"
}

// privateHost tells a DNS name that only exists in private hosted zones.
func (ix *index) privateHost(id string) bool {
	if ix.types[id] != "net:host" {
		return false
	}
	zones := 0
	for _, e := range ix.in[id] {
		if e.Kind == graph.Contains && ix.types[e.From] == "route53:hosted-zone" {
			if z := ix.byID[e.From]; z == nil || z.Props["private"] != true {
				return false
			}
			zones++
		}
	}
	return zones > 0
}

// Build computes a view.
func Build(s *graph.Scan, o Options) *View {
	if o.Level < 1 || o.Level > 3 {
		o.Level = 1
	}
	if o.MaxNodes <= 0 {
		o.MaxNodes = 450
	}
	ix := newIndex(s)
	var inScope, seeds map[string]bool
	if o.Focus != "" && ix.byID[o.Focus] != nil {
		inScope, seeds = ix.neighbourhood(o.Focus, o.Depth), map[string]bool{o.Focus: true}
	} else {
		inScope, seeds = ix.scoped(o.Scope)
	}

	kept := map[string]bool{}
	for id := range inScope {
		if ix.byID[id] == nil {
			continue
		}
		if keepAt(o.Level, ix.types[id]) || seeds[id] && o.Focus != "" {
			kept[id] = true
		}
	}
	// levels 1 and 2: only the DNS names that are entry points
	if o.Level < 3 {
		entries := map[string]bool{}
		for _, f := range s.Flows {
			entries[f.Entry] = true
		}
		for id := range kept {
			if ix.types[id] == "net:host" && !entries[id] {
				delete(kept, id)
			}
		}
	}
	// services and network: the security groups and the application roles of what is drawn
	if o.Level == 2 {
		var extra []string
		for id := range kept {
			switch Category(ix.types[id]) {
			case "compute", "edge", "data":
				for _, e := range ix.out[id] {
					if e.Kind == graph.HasSG && ix.byID[e.To] != nil {
						extra = append(extra, e.To)
					}
				}
				extra = append(extra, ix.appRoles(id)...)
			}
		}
		for _, id := range extra {
			kept[id] = true
		}
	}

	edges := ix.contract(kept, inScope, o.Level)
	edges = ix.internetEdges(kept, edges)

	// drop isolated resources at levels 1 and 2 (noise), unless matched by the scope; services
	// and entry points stay, except references to resources that were not collected
	if o.Level < 3 {
		linked := map[string]bool{}
		for _, e := range edges {
			linked[e.Source], linked[e.Target] = true, true
		}
		for id := range kept {
			t := ix.types[id]
			c := Category(t)
			service := level1[t] && (c == "compute" || c == "edge") && ix.byID[id].Props["stub"] != true
			if !linked[id] && !seeds[id] && !service {
				delete(kept, id)
			}
		}
	}

	v := &View{Level: o.Level, Total: len(kept), Groups: []Group{}}
	ids := make([]string, 0, len(kept))
	for id := range kept {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		ri, rj := rank(ix.types[ids[i]]), rank(ix.types[ids[j]])
		if ri != rj {
			return ri < rj
		}
		return ix.byID[ids[i]].Name < ix.byID[ids[j]].Name
	})
	if len(ids) > o.MaxNodes {
		// keep what matters most for an architecture drawing
		sort.SliceStable(ids, func(i, j int) bool { return priority(ix.types[ids[i]]) < priority(ix.types[ids[j]]) })
		ids, v.Truncated = ids[:o.MaxNodes], true
		kept = map[string]bool{}
		for _, id := range ids {
			kept[id] = true
		}
		sort.SliceStable(ids, func(i, j int) bool { return rank(ix.types[ids[i]]) < rank(ix.types[ids[j]]) })
	}

	findings := map[string]map[string]int{}
	for _, f := range s.Findings {
		if findings[f.Resource] == nil {
			findings[f.Resource] = map[string]int{}
		}
		findings[f.Resource][f.Severity]++
	}
	waf := map[string]bool{}
	for _, e := range s.Edges {
		if e.Kind == graph.ProtectBy {
			waf[e.From] = true
		}
	}

	groups := map[string]Group{}
	for _, id := range ids {
		n := ix.byID[id]
		t := ix.types[id]
		vn := Node{ID: id, Type: t, Category: Category(t), Name: displayName(n, t), Sub: sub(n, t), Region: n.Region, Account: n.Account,
			Program: n.Program, Env: n.Env, Findings: findings[id], Stub: n.Props["stub"] == true}
		vn.Badges = badges(n, t, waf[id])
		vn.Parent = ix.place(id, t, groups, o.Level >= 2)
		v.Nodes = append(v.Nodes, vn)
	}
	for _, g := range groups {
		v.Groups = append(v.Groups, g)
	}
	sort.Slice(v.Groups, func(i, j int) bool { return v.Groups[i].ID < v.Groups[j].ID })

	v.Edges = []Edge{}
	for _, e := range edges {
		_, group := groups[e.Target]
		if kept[e.Source] && (kept[e.Target] || group) {
			v.Edges = append(v.Edges, e)
		}
	}
	if v.Nodes == nil {
		v.Nodes = []Node{}
	}
	return v
}

func rank(t string) int {
	switch Category(t) {
	case "external":
		return 0
	case "dns":
		return 1
	case "edge":
		return 2
	case "compute":
		return 3
	case "data":
		return 4
	case "messaging":
		return 5
	case "network":
		return 6
	case "security", "identity":
		return 7
	}
	return 8
}

// priority orders types when a view must be truncated.
func priority(t string) int {
	switch Category(t) {
	case "edge":
		return 0
	case "compute":
		return 1
	case "data":
		return 2
	case "messaging":
		return 3
	case "dns":
		return 4
	case "network":
		return 5
	case "external":
		return 6
	case "security":
		return 7
	case "identity":
		return 8
	}
	return 9
}

// neighbourhood collects the resources around one node.
func (ix *index) neighbourhood(id string, depth int) map[string]bool {
	if depth <= 0 {
		depth = 2
	}
	if depth > 4 {
		depth = 4
	}
	in := map[string]bool{id: true}
	frontier := []string{id}
	for d := 0; d < depth && len(in) < 300; d++ {
		var next []string
		for _, cur := range frontier {
			// do not expand through containers (a VPC holds everything)
			t := ix.types[cur]
			if cur != id && (t == "ec2:vpc" || t == "ec2:subnet" || t == "route53:hosted-zone" || t == "ec2:security-group" || t == "kms:key" || t == "aws:external") {
				continue
			}
			for _, e := range ix.out[cur] {
				if !in[e.To] {
					in[e.To] = true
					next = append(next, e.To)
				}
			}
			for _, e := range ix.in[cur] {
				if !in[e.From] {
					in[e.From] = true
					next = append(next, e.From)
				}
			}
		}
		frontier = next
	}
	return in
}

type pathEdge struct {
	kinds  []string
	labels []string
	via    []string
}

// contract links kept resources directly, or through hidden ones along traffic, access and event paths.
func (ix *index) contract(kept, inScope map[string]bool, level int) []Edge {
	merged := map[string]*Edge{}
	add := func(src, dst, class, kind, label string, via []string) {
		if src == dst {
			return
		}
		key := src + "\x00" + dst + "\x00" + class
		if e, ok := merged[key]; ok {
			e.Count++
			if label != "" && !strings.Contains(e.Label, label) && len(e.Label) < 400 {
				if e.Label != "" {
					e.Label += " | "
				}
				e.Label += label
			}
			return
		}
		h := sha1.Sum([]byte(key)) // nosemgrep: go.lang.security.audit.crypto.use_of_weak_crypto.use-of-sha1 -- a short stable identifier, not a security control
		merged[key] = &Edge{ID: hex.EncodeToString(h[:8]), Source: src, Target: dst, Class: class, Kind: kind, Label: label, Via: via, Count: 1}
	}

	for src := range kept {
		// direct edges between kept resources
		for _, e := range ix.out[src] {
			if !kept[e.To] {
				continue
			}
			c := Class(e.Kind)
			if e.Kind == graph.HasSG {
				c = "network" // the group drawn next to what it protects
			}
			if level < 3 && (c == "structure" || c == "config" && e.Kind != graph.ProtectBy && e.Kind != graph.UsesImage) {
				continue
			}
			// between two groups, the reachability of their members already tells it
			if level == 2 && e.Kind == graph.Allows && ix.types[src] == "ec2:security-group" {
				continue
			}
			if e.Kind == graph.Contains || e.Kind == graph.InSubnet {
				continue
			}
			add(src, e.To, c, e.Kind, edgeLabel(ix, e), nil)
		}
		// paths through hidden resources
		var walk func(cur string, p pathEdge, depth int, seen map[string]bool)
		walk = func(cur string, p pathEdge, depth int, seen map[string]bool) {
			if depth > 7 {
				return
			}
			arrived := ""
			if len(p.kinds) > 0 {
				arrived = p.kinds[len(p.kinds)-1]
			}
			for _, e := range ix.out[cur] {
				if !ix.followable(e, arrived) || seen[e.To] {
					continue
				}
				next := e.To
				substituted := false
				if t := ix.types[next]; t == "ecs:task" && !kept[next] {
					if svc, ok := ix.taskSvc[next]; ok {
						next, substituted = svc, true
					}
				}
				np := pathEdge{kinds: append(append([]string{}, p.kinds...), e.Kind), labels: append(append([]string{}, p.labels...), edgeLabel(ix, e)), via: p.via}
				if kept[next] {
					if len(np.kinds) > 1 || substituted { // single direct edges are handled above
						class, kind := pathClass(np.kinds)
						add(src, next, class, kind, pathLabel(class, np.kinds, np.labels), np.via)
					}
					continue
				}
				if ix.byID[next] == nil {
					continue
				}
				// compute is where traffic ends: never jump over another service or function
				if nt := ix.types[next]; Category(nt) == "compute" && nt != "ecs:task" && nt != "ecs:task-definition" {
					continue
				}
				seen[next] = true
				np.via = append(append([]string{}, p.via...), next)
				walk(next, np, depth+1, seen)
				delete(seen, next)
			}
		}
		walk(src, pathEdge{}, 0, map[string]bool{src: true})
	}

	out := make([]Edge, 0, len(merged))
	routed := map[string]bool{}
	for _, e := range merged {
		if e.Class == "traffic" {
			routed[e.Source+"\x00"+e.Target] = true
		}
	}
	for _, e := range merged {
		// the security-group reachability of a routed pair adds nothing to the drawing
		if e.Class == "network" && routed[e.Source+"\x00"+e.Target] {
			continue
		}
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Target < out[j].Target
	})
	return out
}

func pathClass(kinds []string) (string, string) {
	has := func(k string) bool {
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	switch {
	case has(graph.CanAccess):
		return "access", graph.CanAccess
	case has(graph.Assumes):
		return "access", graph.Assumes
	case has(graph.Triggers):
		return "event", graph.Triggers
	}
	for _, k := range kinds {
		if Class(k) == "traffic" {
			return "traffic", "flow"
		}
	}
	return "network", graph.ReachesSG
}

func pathLabel(class string, kinds, labels []string) string {
	switch class {
	case "access":
		for i := len(kinds) - 1; i >= 0; i-- {
			if kinds[i] == graph.CanAccess {
				return labels[i]
			}
		}
	case "network":
		for i := len(kinds) - 1; i >= 0; i-- {
			if labels[i] != "" {
				return labels[i]
			}
		}
	}
	var parts []string
	for i, k := range kinds {
		if (k == graph.RoutesTo || k == graph.Triggers) && labels[i] != "" && labels[i] != "default" {
			parts = append(parts, labels[i])
		}
	}
	return strings.Join(parts, " → ")
}

func edgeLabel(ix *index, e graph.Edge) string {
	return strings.TrimSpace(e.Label)
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func displayName(n *graph.Node, t string) string {
	name := n.Name
	if name == "" {
		name = n.ID
	}
	if t == "net:host" {
		return collect.UnescapeDNS(name) // names read before the collector decoded them
	}
	return name
}

func sub(n *graph.Node, t string) string {
	p := n.Props
	switch t {
	case "ecs:service":
		lt := str(p["launchType"])
		if lt == "" {
			lt = "ECS"
		}
		return fmt.Sprintf("%s · %s/%s", lt, str(p["running"]), str(p["desired"]))
	case "lambda:function":
		return str(p["runtime"])
	case "rds:instance", "rds:cluster":
		return strings.TrimSpace(str(p["engine"]) + " " + str(p["version"]))
	case "elbv2:load-balancer":
		return strings.TrimSpace(str(p["lbType"]) + " · " + str(p["scheme"]))
	case "cloudfront:distribution":
		if a, ok := p["aliases"].([]any); ok && len(a) > 0 {
			return str(a[0])
		}
		return str(p["domain"])
	case "elbv2:target-group":
		return fmt.Sprintf("%s:%s · %s/%s", str(p["protocol"]), str(p["port"]), str(p["healthy"]), str(p["registered"]))
	case "ec2:vpc-endpoint":
		s := str(p["service"])
		if i := strings.LastIndex(s, "."); i >= 0 {
			s = s[i+1:]
		}
		return s
	case "events:rule":
		if s := str(p["schedule"]); s != "" {
			return s
		}
	case "apigateway:rest-api", "apigateway:http-api":
		return str(p["apiKind"])
	case "dynamodb:table":
		return str(p["billing"])
	case "sqs:queue":
		if p["fifo"] == true {
			return "FIFO"
		}
	case "ec2:instance":
		return str(p["instanceType"])
	}
	return ""
}

func badges(n *graph.Node, t string, waf bool) []string {
	var b []string
	p := n.Props
	if p["public"] == true || t == "elbv2:load-balancer" && p["scheme"] == "internet-facing" {
		b = append(b, "public")
	}
	if waf {
		b = append(b, "waf")
	}
	if t == "elbv2:target-group" {
		if h, ok := p["healthy"].(float64); ok {
			if r, ok := p["registered"].(float64); ok && h < r {
				b = append(b, "unhealthy")
			}
		}
	}
	if p["multiAz"] == true {
		b = append(b, "multi-az")
	}
	return b
}

// targetGroupOf returns the target group that sends traffic to an IP target.
func (ix *index) targetGroupOf(id string) string {
	for _, e := range ix.in[id] {
		if e.Kind == graph.Targets && ix.types[e.From] == "elbv2:target-group" {
			return e.From
		}
	}
	return ""
}

// userRegion is the region of the functions and task definitions that assume a role, when they
// all are in the same one.
func (ix *index) userRegion(role string) string {
	region := ""
	for _, e := range ix.in[role] {
		if e.Kind != graph.Assumes || ix.byID[e.From] == nil {
			continue
		}
		r := ix.byID[e.From].Region
		if r == "" || region != "" && r != region {
			return ""
		}
		region = r
	}
	return region
}

// place puts a resource into its container and creates the containers on the way: Internet,
// edge (DNS names, CloudFront, APIs), regions with their VPCs (and subnet tiers when asked),
// global services, other AWS accounts.
func (ix *index) place(id, t string, groups map[string]Group, subnets bool) string {
	n := ix.byID[id]
	if n.Account != "" && ix.account != "" && n.Account != ix.account {
		gid := "account:" + n.Account
		groups[gid] = Group{ID: gid, Type: "account", Name: n.Account}
		return gid
	}
	edge := func() string {
		groups["edge"] = Group{ID: "edge", Type: "edge", Name: "Edge"}
		return "edge"
	}
	global := func() string {
		groups["global"] = Group{ID: "global", Type: "global", Name: "Global"}
		return "global"
	}
	switch {
	case t == "net:ip" && ix.targetGroupOf(id) != "":
		tg := ix.targetGroupOf(id) // an IP target sits with its target group
		return ix.place(tg, ix.types[tg], groups, subnets)
	case strings.HasPrefix(t, "net:") && t != "net:host":
		groups["external"] = Group{ID: "external", Type: "external", Name: "Internet"}
		return "external"
	case strings.HasPrefix(t, "aws:"):
		return global()
	case ix.inEdgeGroup(t, n):
		return edge()
	}
	region := n.Region
	if t == "iam:role" {
		region = ix.userRegion(id) // next to the services that run with it
	}
	if region == "" || region == "global" {
		return global()
	}
	rid := "region:" + region
	groups[rid] = Group{ID: rid, Type: "region", Name: region}
	vpc := ix.vpcOf(id)
	if vpc == "" {
		return rid
	}
	vn := ix.byID[vpc]
	gid := "vpc:" + vpc
	name, cidr := vpc, ""
	if vn != nil {
		name, cidr = vn.Name, str(vn.Props["cidr"])
	}
	groups[gid] = Group{ID: gid, Type: "vpc", Name: name, Sub: cidr, Parent: rid}
	tier := ""
	if subnets {
		tier = ix.tierOf(id)
	}
	if tier == "" {
		return gid
	}
	tid := gid + ":" + tier
	groups[tid] = Group{ID: tid, Type: "subnet-" + tier, Name: tier, Parent: gid}
	return tid
}
