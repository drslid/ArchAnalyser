package analyze

import (
	"fmt"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// C4 element kinds.
const (
	C4Person    = "person"
	C4System    = "system"    // level 1: the scope
	C4Container = "container" // level 2: a group of resources with the same role
	C4External  = "external"  // another program or another AWS account
	C4Service   = "service"   // level 1: an AWS-managed service the scope uses
)

// Roles of the elements. Only these resources become elements: the network, IAM, logs and
// configuration resources are the plumbing that the relations pass through.
const (
	C4Entry     = "entry"
	C4Compute   = "compute"
	C4Data      = "data"
	C4Messaging = "messaging"
	C4Identity  = "identity"
)

const (
	c4MaxResources = 25 // resource IDs listed per element; the rest is counted
	c4Merge        = 8  // resources of one type above which siblings are merged
	c4Depth        = 8  // edges followed between two elements
)

// C4Element is one box of a C4 view. Everything in it comes from the scan: the name and the
// technology are those of the resources, the description is made of counts, regions and zones.
type C4Element struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Role        string         `json:"role"`
	Name        string         `json:"name"`
	Technology  string         `json:"technology,omitempty"`
	Description string         `json:"description"`
	Count       int            `json:"count"`             // underlying resources
	Resources   []string       `json:"resources"`         // their IDs, at most c4MaxResources
	More        int            `json:"more,omitempty"`    // resources not listed
	Types       []string       `json:"types,omitempty"`   // their resource types
	Regions     []string       `json:"regions,omitempty"` // regions of the resources
	AZs         int            `json:"azs,omitempty"`     // availability zones, when the scan knows them
	Counts      map[string]int `json:"counts,omitempty"`  // system: resources by role
}

// C4Relation links two elements. Kind is the class of the collapsed edges (traffic, network,
// access, event, secret, encryption), Label the ports or the port of the targets when known, and
// Count the number of pairs of resources behind it.
type C4Relation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	Count int    `json:"count"`
}

// C4Model is a C4 view of a scope. Level 3 (components) is not derived: AWS metadata does not
// describe the code inside a container.
type C4Model struct {
	Level     int          `json:"level"`
	System    string       `json:"system"`
	Elements  []C4Element  `json:"elements"`
	Relations []C4Relation `json:"relations"`
	Resources int          `json:"resources"` // resources of the scope
	Shown     int          `json:"shown"`     // of which belong to an element (the others are plumbing)
}

var c4Roles = map[string]string{
	"cloudfront:distribution": C4Entry, "apigateway:rest-api": C4Entry, "apigateway:http-api": C4Entry,
	"elbv2:load-balancer": C4Entry, "elb:load-balancer": C4Entry,
	"ecs:service": C4Compute, "lambda:function": C4Compute, "ec2:instance": C4Compute, "autoscaling:group": C4Compute, "eks:cluster": C4Compute,
	"rds:instance": C4Data, "rds:cluster": C4Data, "dynamodb:table": C4Data, "s3:bucket": C4Data, "elasticache:cluster": C4Data, "efs:file-system": C4Data,
	"sqs:queue": C4Messaging, "sns:topic": C4Messaging, "events:rule": C4Messaging, "kinesis:stream": C4Messaging,
	"kms:key": C4Identity, "secretsmanager:secret": C4Identity, "ssm:parameter": C4Identity, "cognito-idp:userpool": C4Identity,
}

var c4RoleOrder = map[string]int{"person": 0, C4Entry: 1, C4Compute: 2, C4Data: 3, C4Messaging: 4, C4Identity: 5, "system": 1, "aws": 3, "external": 6}

var c4TypeLabels = map[string]string{
	"net:host": "DNS name", "cloudfront:distribution": "CloudFront", "apigateway:rest-api": "API Gateway", "apigateway:http-api": "API Gateway HTTP",
	"elbv2:load-balancer": "Load balancer", "elb:load-balancer": "Classic load balancer", "ecs:service": "ECS service", "lambda:function": "Lambda",
	"ec2:instance": "EC2 instance", "autoscaling:group": "Auto Scaling group", "eks:cluster": "EKS cluster", "rds:instance": "RDS", "rds:cluster": "Aurora",
	"dynamodb:table": "DynamoDB", "s3:bucket": "S3 bucket", "elasticache:cluster": "ElastiCache", "efs:file-system": "EFS", "sqs:queue": "SQS queue",
	"sns:topic": "SNS topic", "events:rule": "EventBridge rule", "kinesis:stream": "Kinesis stream", "kms:key": "KMS key", "secretsmanager:secret": "Secret",
	"ssm:parameter": "SSM parameter", "cognito-idp:userpool": "Cognito",
}

// c4Services names the AWS service of a type, for level 1.
var c4Services = map[string]string{
	"rds:instance": "Amazon RDS", "rds:cluster": "Amazon RDS", "dynamodb:table": "Amazon DynamoDB", "s3:bucket": "Amazon S3",
	"elasticache:cluster": "Amazon ElastiCache", "efs:file-system": "Amazon EFS", "sqs:queue": "Amazon SQS", "sns:topic": "Amazon SNS",
	"events:rule": "Amazon EventBridge", "kinesis:stream": "Amazon Kinesis", "kms:key": "AWS KMS", "secretsmanager:secret": "AWS Secrets Manager",
	"ssm:parameter": "AWS Systems Manager Parameter Store", "cognito-idp:userpool": "Amazon Cognito",
}

func c4Label(t string) string {
	if l, ok := c4TypeLabels[t]; ok {
		return l
	}
	return t
}

// c4Type is the type of a node, a stub (a resource that was not collected) included.
func c4Type(n *graph.Node) string {
	if n.Props != nil && n.Props["stub"] == true && strings.HasPrefix(n.ID, "arn:") {
		t, _ := StubType(n.ID)
		return t
	}
	return n.Type
}

func c4Account(n *graph.Node) string {
	if n.Account != "" {
		return n.Account
	}
	if strings.HasPrefix(n.ID, "arn:") {
		if p := strings.SplitN(n.ID, ":", 6); len(p) == 6 {
			return p[4]
		}
	}
	return ""
}

// Kinds of relation, by decreasing priority when a path crosses several kinds of edges.
var c4Kinds = []string{"access", "network", "event", "secret", "encryption", "traffic"}

func c4Bit(kind string) uint8 {
	for i, k := range c4Kinds {
		if k == kind {
			return 1 << i
		}
	}
	return 0
}

func c4Kind(mask uint8) string {
	for i, k := range c4Kinds {
		if mask&(1<<i) != 0 {
			return k
		}
	}
	return ""
}

// c4Builder holds the indexes shared by the steps of the derivation.
type c4Builder struct {
	s        *graph.Scan
	scope    map[string]bool
	byID     map[string]*graph.Node
	out      map[string][]graph.Edge
	accounts map[string]bool
	adopted  map[string]bool
	canon    map[string]string   // member (task, DB instance, grouped instance) -> parent
	members  map[string][]string // parent -> members
	entries  map[string]bool     // entry points of the flows
	typ      map[string]string
}

func newC4Builder(s *graph.Scan, scope map[string]bool) *c4Builder {
	b := &c4Builder{s: s, scope: scope, byID: map[string]*graph.Node{}, out: map[string][]graph.Edge{}, accounts: map[string]bool{},
		adopted: map[string]bool{}, canon: map[string]string{}, members: map[string][]string{}, entries: map[string]bool{}, typ: map[string]string{}}
	for _, a := range s.Accounts {
		b.accounts[a.ID] = true
	}
	for _, n := range s.Nodes {
		b.byID[n.ID] = n
		b.typ[n.ID] = c4Type(n)
	}
	for _, e := range s.Edges {
		b.out[e.From] = append(b.out[e.From], e)
		if e.Kind != graph.Contains {
			continue
		}
		pt, ct := b.typ[e.From], b.typ[e.To]
		if (pt == "ecs:service" && ct == "ecs:task") || (pt == "rds:cluster" && ct == "rds:instance") || (pt == "autoscaling:group" && ct == "ec2:instance") {
			b.canon[e.To] = e.From
			b.members[e.From] = append(b.members[e.From], e.To)
		}
	}
	for _, f := range s.Flows {
		b.entries[f.Entry] = true
	}
	return b
}

func (b *c4Builder) canonical(id string) string {
	if p, ok := b.canon[id]; ok {
		return p
	}
	return id
}

// role of a node that is an element of its own (not a member of another one).
func (b *c4Builder) role(id string) string {
	n := b.byID[id]
	if n == nil {
		return ""
	}
	if _, member := b.canon[id]; member {
		return ""
	}
	t := b.typ[id]
	if t == "net:host" && b.entries[id] {
		return C4Entry
	}
	if st, _ := n.Props["state"].(string); t == "ec2:instance" && (st == "terminated" || st == "shutting-down") {
		return ""
	}
	return c4Roles[t]
}

// foreign tells the resources of another AWS account: they are outside the system whatever the scope.
func (b *c4Builder) foreign(n *graph.Node) bool {
	if ext, _ := n.Props["external"].(bool); ext {
		return true
	}
	a := c4Account(n)
	return a != "" && len(b.accounts) > 0 && !b.accounts[a]
}

func (b *c4Builder) inScope(id string) bool {
	n := b.byID[id]
	if n == nil || b.foreign(n) {
		return false
	}
	return b.scope == nil || b.scope[id] || b.adopted[id]
}

// pair is a relation between two resources, before the elements are known.
type c4Pair struct {
	from, to string
	kind     string
}

type c4Found struct {
	labels map[string]bool
}

type c4RelKey struct{ from, to, kind string }

// reach follows the routing, access, event and network edges from start (and its members) until
// they meet another element, and records the relations found.
func (b *c4Builder) reach(start string, found map[c4Pair]*c4Found, targetOK func(string) bool) {
	home := b.canonical(start)
	seen := map[string]bool{}
	var walk func(id string, mask uint8, labels []string, depth int)
	walk = func(id string, mask uint8, labels []string, depth int) {
		if depth > c4Depth {
			return
		}
		for _, e := range b.out[id] {
			bit, label := b.edgeBit(id, e)
			if bit == 0 && !b.passes(e) {
				continue
			}
			to := e.To
			tn := b.byID[to]
			if tn == nil {
				continue
			}
			m := mask | bit
			ls := labels
			if label != "" {
				ls = append(append([]string(nil), labels...), label)
			}
			c := b.canonical(to)
			if c == home {
				continue // a member of the element itself
			}
			if b.role(c) != "" {
				if m != 0 && targetOK(c) {
					p := c4Pair{from: home, to: c, kind: c4Kind(m)}
					f := found[p]
					if f == nil {
						f = &c4Found{labels: map[string]bool{}}
						found[p] = f
					}
					for _, l := range ls {
						f.labels[l] = true
					}
				}
				continue
			}
			key := to + "|" + fmt.Sprint(m)
			if seen[key] {
				continue
			}
			seen[key] = true
			walk(to, m, ls, depth+1)
		}
	}
	for _, id := range append([]string{start}, b.members[start]...) {
		walk(id, 0, nil, 0)
	}
}

// edgeBit gives the kind bit of an edge and its label when it tells something readable.
func (b *c4Builder) edgeBit(from string, e graph.Edge) (uint8, string) {
	tt := b.typ[e.To]
	switch e.Kind {
	case graph.Alias, graph.RoutesTo, graph.Targets:
		if e.Kind == graph.Targets && e.Label != "" {
			return c4Bit("traffic"), ":" + e.Label
		}
		return c4Bit("traffic"), ""
	case graph.ReachesSG:
		// functions and tasks never accept inbound connections: a shared group is not a flow
		if tt == "lambda:function" || tt == "ecs:task" {
			return 0, ""
		}
		return c4Bit("network"), e.Label
	case graph.CanAccess:
		if b.byID[e.To] != nil && b.byID[e.To].Type == "aws:external" {
			return 0, "" // broad grants (a wildcard) are not dependencies
		}
		return c4Bit("access"), ""
	case graph.Triggers:
		return c4Bit("event"), ""
	case graph.SecretRef:
		return c4Bit("secret"), ""
	case graph.EncryptBy:
		return c4Bit("encryption"), ""
	}
	return 0, ""
}

// passes tells the edges that carry a path through the plumbing without being a relation.
func (b *c4Builder) passes(e graph.Edge) bool {
	switch e.Kind {
	case graph.Runs, graph.Assumes:
		// the execution role only pulls images and writes logs
		return !(e.Kind == graph.Assumes && e.Label == "execution role" && b.typ[e.From] == "ecs:task-definition")
	case graph.Contains:
		t := b.typ[e.To]
		return t == "elbv2:listener" || t == "elbv2:rule"
	}
	return false
}

// prefix drops the last word of a name: "shop-api-orders" and "shop-api-users" share "shop-api".
func c4Prefix(name string) string {
	if i := strings.LastIndexAny(name, "-_./"); i > 0 {
		return name[:i]
	}
	return name
}

func c4Name(n *graph.Node) string {
	if n.Name != "" {
		return n.Name
	}
	return n.ID[strings.LastIndexAny(n.ID, "/:")+1:]
}

// c4Group is the nodes behind one element.
type c4Group struct {
	el    C4Element
	nodes []*graph.Node
}

// C4 derives the C4 view of a scope (nil: the whole scan) at level 1 (system context) or 2
// (containers). system names the scope.
//
// Level 1: the scope is one system. Persons: the Internet users who reach its public entry
// points. External systems: resources of other AWS accounts and of other programs that the scope
// reaches or is reached from. AWS-managed services: the data stores, queues, topics and keys of
// the scope, grouped by service.
//
// Level 2: the resources of the scope are grouped by role (entry points, compute, data stores,
// messaging, identity and secrets); more than c4Merge resources of one type are merged by name
// prefix. The relations collapse the traffic, network, IAM access, event, secret and encryption
// edges that join two elements through the plumbing (listeners, target groups, task definitions,
// roles, security groups).
func C4(s *graph.Scan, scope map[string]bool, level int, system string) *C4Model {
	if level != 1 {
		level = 2
	}
	b := newC4Builder(s, scope)
	m := &C4Model{Level: level, System: system, Elements: []C4Element{}, Relations: []C4Relation{}}

	// relations between resources, from every element: the scope decides which ones are kept
	found := map[c4Pair]*c4Found{}
	anyElement := func(id string) bool { return b.role(id) != "" }
	for _, n := range s.Nodes {
		if b.role(n.ID) != "" {
			b.reach(n.ID, found, anyElement)
		}
	}
	// resources of the account without program that the scope reaches (a shared database, a key) belong to it
	if scope != nil {
		var adopt []string
		for p := range found {
			if t := b.byID[p.to]; b.inScope(p.from) && !b.inScope(p.to) && !b.foreign(t) && t.Program == "" {
				adopt = append(adopt, p.to)
			}
		}
		for _, id := range adopt {
			b.adopted[id] = true
		}
	}

	// resources of the scope, and the element of each
	var local []*graph.Node
	for _, n := range s.Nodes {
		if b.inScope(n.ID) {
			local = append(local, n)
			if b.role(b.canonical(n.ID)) != "" {
				m.Shown++
			}
		}
	}
	m.Resources = len(local)

	groups := map[string]*c4Group{}
	elOf := map[string]string{} // canonical node -> element
	add := func(id string, kind, role, name, tech string, n *graph.Node) {
		g := groups[id]
		if g == nil {
			g = &c4Group{el: C4Element{ID: id, Kind: kind, Role: role, Name: name, Technology: tech}}
			groups[id] = g
		}
		g.nodes = append(g.nodes, n)
		elOf[n.ID] = id
	}
	if level == 1 {
		groups["c4:system"] = &c4Group{el: C4Element{ID: "c4:system", Kind: C4System, Role: "system", Name: system}}
		for _, n := range local {
			switch b.role(n.ID) {
			case "":
			case C4Entry, C4Compute:
				add("c4:system", C4System, "system", system, "", n)
			default:
				svc := c4Services[b.typ[n.ID]]
				if svc == "" {
					svc = c4Label(b.typ[n.ID])
				}
				add("c4:svc:"+svc, C4Service, "aws", svc, "", n)
			}
		}
	} else {
		b.containers(local, add)
	}

	pairs := map[c4RelKey]map[string]bool{}
	labels := map[c4RelKey]map[string]bool{}
	link := func(from, to, kind, pair string, ls map[string]bool) {
		if from == to || from == "" || to == "" {
			return
		}
		k := c4RelKey{from, to, kind}
		if pairs[k] == nil {
			pairs[k], labels[k] = map[string]bool{}, map[string]bool{}
		}
		pairs[k][pair] = true
		for l := range ls {
			labels[k][l] = true
		}
	}
	external := func(id string) string {
		n := b.byID[id]
		if n == nil {
			return ""
		}
		var key, name, tech string
		switch a := c4Account(n); {
		case b.foreign(n):
			key, name, tech = "account:"+a, "AWS account "+a, "AWS account"
		case n.Program != "":
			label := n.Program
			if n.Env != "" {
				label += " · " + n.Env
			}
			key, name, tech = "program:"+n.Program+"|"+n.Env, label, "Program"
		default:
			return "" // shared, unclassified resources of the account are not another system
		}
		eid := "c4:ext:" + key
		if groups[eid] == nil {
			groups[eid] = &c4Group{el: C4Element{ID: eid, Kind: C4External, Role: "external", Name: name, Technology: tech}}
		}
		g := groups[eid]
		g.nodes = append(g.nodes, n)
		elOf[id] = eid
		return eid
	}
	element := func(id string) string {
		if e, ok := elOf[id]; ok {
			return e
		}
		return external(id)
	}
	for p, f := range found {
		from, to := element(p.from), element(p.to)
		if !b.inScope(p.from) && !b.inScope(p.to) {
			continue
		}
		link(from, to, p.kind, p.from+"\x00"+p.to, f.labels)
	}

	// Internet users reach the public entry points, and what the network lets them reach
	person := ""
	reachedFromNet := map[string]bool{}
	for _, n := range s.Nodes {
		if n.Type != "net:internet" {
			continue
		}
		pf := map[c4Pair]*c4Found{}
		b.reach(n.ID, pf, func(id string) bool { return b.role(id) != "" && b.inScope(id) })
		for p, f := range pf {
			if p.kind != "network" {
				continue
			}
			if to := element(p.to); to != "" {
				person = "c4:person:internet"
				reachedFromNet[p.to] = true
				link(person, to, p.kind, p.to, f.labels)
			}
		}
	}
	for _, f := range s.Flows {
		target := ""
		if b.role(f.Entry) != "" && b.inScope(f.Entry) {
			target = f.Entry
		} else {
			for _, h := range f.Hops {
				if c := b.canonical(h.Node); b.role(c) != "" && b.inScope(c) {
					target = c
					break
				}
			}
		}
		if target == "" || reachedFromNet[target] {
			continue
		}
		if to := element(target); to != "" {
			person = "c4:person:internet"
			link(person, to, "traffic", target, nil)
		}
	}
	if person != "" {
		var ids []string
		for k, ps := range pairs {
			if k.from == person {
				for p := range ps {
					ids = append(ids, p)
				}
			}
		}
		sort.Strings(ids)
		ids = c4Dedupe(ids)
		g := &c4Group{el: C4Element{ID: person, Kind: C4Person, Role: "person", Name: "Internet users", Count: len(ids)}}
		for _, id := range ids {
			if n := b.byID[id]; n != nil {
				g.nodes = append(g.nodes, n)
			}
		}
		groups[person] = g
	}

	b.finish(m, groups, pairs, labels, local, level)
	return m
}

func c4Dedupe(v []string) []string {
	out := v[:0]
	for i, s := range v {
		if i == 0 || s != v[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// containers groups the elements of the scope by role and type, merging the siblings of a type
// that has too many.
func (b *c4Builder) containers(local []*graph.Node, add func(id, kind, role, name, tech string, n *graph.Node)) {
	byType := map[string][]*graph.Node{}
	for _, n := range local {
		if r := b.role(n.ID); r != "" {
			byType[r+"|"+b.typ[n.ID]] = append(byType[r+"|"+b.typ[n.ID]], n)
		}
	}
	keys := make([]string, 0, len(byType))
	for k := range byType {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		role, typ, _ := strings.Cut(k, "|")
		nodes := byType[k]
		tech := c4Technology(typ, nodes)
		single := func(n *graph.Node) {
			add("c4:"+n.ID, C4Container, role, c4Name(n), c4Technology(typ, []*graph.Node{n}), n)
		}
		if len(nodes) <= c4Merge {
			for _, n := range nodes {
				single(n)
			}
			continue
		}
		byPrefix := map[string][]*graph.Node{}
		for _, n := range nodes {
			p := c4Prefix(c4Name(n))
			byPrefix[p] = append(byPrefix[p], n)
		}
		if len(byPrefix) > c4Merge {
			for _, n := range nodes {
				add("c4:"+role+":"+typ, C4Container, role, c4Label(typ), tech, n)
			}
			continue
		}
		prefixes := make([]string, 0, len(byPrefix))
		for p := range byPrefix {
			prefixes = append(prefixes, p)
		}
		sort.Strings(prefixes)
		for _, p := range prefixes {
			g := byPrefix[p]
			if len(g) == 1 {
				single(g[0])
				continue
			}
			for _, n := range g {
				add("c4:"+role+":"+typ+":"+p+"*", C4Container, role, p+"-*", c4Technology(typ, g), n)
			}
		}
	}
}

// c4Technology is the type label with the engines, runtimes and launch types the resources declare.
func c4Technology(typ string, nodes []*graph.Node) string {
	seen := map[string]bool{}
	var facts []string
	for _, n := range nodes {
		for _, key := range []string{"engine", "runtime", "launchType", "lbType"} {
			v, _ := n.Props[key].(string)
			if v = strings.TrimSpace(v); v != "" && !seen[v] {
				seen[v] = true
				facts = append(facts, v)
			}
		}
	}
	sort.Strings(facts)
	if len(facts) > 3 {
		facts = facts[:3]
	}
	label := c4Label(typ)
	if len(facts) == 0 {
		return label
	}
	return label + " · " + strings.Join(facts, ", ")
}

// finish turns the groups and the collected relations into the model.
func (b *c4Builder) finish(m *C4Model, groups map[string]*c4Group, pairs, labels map[c4RelKey]map[string]bool, local []*graph.Node, level int) {
	rep := Resilience(b.s, b.scope)
	azs := map[string][]string{}
	for _, r := range rep.Components {
		azs[r.ID] = r.AZs
	}
	counts := map[string]int{}
	for _, n := range local {
		if r := b.role(n.ID); r != "" {
			counts[r]++
		}
	}
	used := map[string]bool{}
	for k := range pairs {
		used[k.from], used[k.to] = true, true
	}
	for id, g := range groups {
		if g.el.Kind == C4External && !used[id] {
			continue
		}
		el := g.el
		if el.Kind != C4Person {
			sort.Slice(g.nodes, func(i, j int) bool { return g.nodes[i].ID < g.nodes[j].ID })
			el.Count = len(g.nodes)
		}
		types, regions, zones := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for i, n := range g.nodes {
			types[b.typ[n.ID]] = true
			if n.Region != "" {
				regions[n.Region] = true
			}
			for _, z := range azs[n.ID] {
				zones[z] = true
			}
			if i < c4MaxResources {
				el.Resources = append(el.Resources, n.ID)
			}
		}
		if el.Resources == nil {
			el.Resources = []string{}
		}
		el.More = el.Count - len(el.Resources)
		el.Types, el.Regions, el.AZs = c4Keys(types), c4Keys(regions), len(zones)
		if el.Kind == C4Person {
			el.Regions, el.AZs = nil, 0
		}
		if el.Kind == C4System {
			el.Counts = counts
		}
		if el.Kind == C4Service {
			el.Technology = strings.Join(c4Labels(el.Types), ", ")
		}
		el.Description = c4Describe(el)
		m.Elements = append(m.Elements, el)
	}
	sort.Slice(m.Elements, func(i, j int) bool {
		a, c := m.Elements[i], m.Elements[j]
		if c4RoleOrder[a.Role] != c4RoleOrder[c.Role] {
			return c4RoleOrder[a.Role] < c4RoleOrder[c.Role]
		}
		if a.Name != c.Name {
			return a.Name < c.Name
		}
		return a.ID < c.ID
	})
	shown := map[string]bool{}
	for _, e := range m.Elements {
		shown[e.ID] = true
	}
	for k, ps := range pairs {
		if !shown[k.from] || !shown[k.to] {
			continue
		}
		ls := c4Keys(labels[k])
		if len(ls) > 3 {
			ls = append(ls[:3], fmt.Sprintf("+%d", len(ls)-3))
		}
		m.Relations = append(m.Relations, C4Relation{From: k.from, To: k.to, Kind: k.kind, Label: strings.Join(ls, ", "), Count: len(ps)})
	}
	sort.Slice(m.Relations, func(i, j int) bool {
		a, c := m.Relations[i], m.Relations[j]
		if a.From != c.From {
			return a.From < c.From
		}
		if a.To != c.To {
			return a.To < c.To
		}
		return a.Kind < c.Kind
	})
}

func c4Keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func c4Labels(types []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range types {
		if l := c4Label(t); !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

// c4Describe writes the description of an element from its counts, regions and zones only.
func c4Describe(e C4Element) string {
	var parts []string
	switch e.Kind {
	case C4System:
		order := []struct{ role, one, many string }{
			{C4Entry, "entry point", "entry points"}, {C4Compute, "compute resource", "compute resources"}, {C4Data, "data store", "data stores"},
			{C4Messaging, "messaging resource", "messaging resources"}, {C4Identity, "identity or secret resource", "identity and secret resources"},
		}
		for _, o := range order {
			switch n := e.Counts[o.role]; {
			case n == 1:
				parts = append(parts, "1 "+o.one)
			case n > 1:
				parts = append(parts, fmt.Sprintf("%d %s", n, o.many))
			}
		}
	case C4Person:
		parts = append(parts, fmt.Sprintf("%d %s reachable from the Internet", e.Count, map[bool]string{true: "resource", false: "resources"}[e.Count == 1]))
	default:
		parts = append(parts, fmt.Sprintf("%d %s", e.Count, map[bool]string{true: "resource", false: "resources"}[e.Count == 1]))
	}
	if len(e.Regions) > 0 {
		parts = append(parts, strings.Join(e.Regions, ", "))
	}
	if e.AZs > 0 {
		parts = append(parts, fmt.Sprintf("%d availability %s", e.AZs, map[bool]string{true: "zone", false: "zones"}[e.AZs == 1]))
	}
	return strings.Join(parts, ", ")
}

// C4Mermaid writes a model in the C4 syntax of Mermaid (C4Context at level 1, C4Container at level 2).
func C4Mermaid(m *C4Model) string {
	var b strings.Builder
	ids := map[string]string{}
	for i, e := range m.Elements {
		ids[e.ID] = fmt.Sprintf("e%d", i+1)
	}
	title := "System context"
	diagram := "C4Context"
	if m.Level == 2 {
		title, diagram = "Containers", "C4Container"
	}
	fmt.Fprintf(&b, "%s\n  title %s: %s\n", diagram, title, c4Text(m.System))
	write := func(indent string, e C4Element) {
		desc := c4Text(e.Description)
		name := c4Text(e.Name)
		if e.Count > 1 && e.Kind == C4Container {
			name += " (x" + fmt.Sprint(e.Count) + ")"
		}
		switch e.Kind {
		case C4Person:
			fmt.Fprintf(&b, "%sPerson(%s, \"%s\", \"%s\")\n", indent, ids[e.ID], name, desc)
		case C4System:
			fmt.Fprintf(&b, "%sSystem(%s, \"%s\", \"%s\")\n", indent, ids[e.ID], name, desc)
		case C4Container:
			fn := "Container"
			switch e.Role {
			case C4Data:
				fn = "ContainerDb"
			case C4Messaging:
				fn = "ContainerQueue"
			}
			fmt.Fprintf(&b, "%s%s(%s, \"%s\", \"%s\", \"%s\")\n", indent, fn, ids[e.ID], name, c4Text(e.Technology), desc)
		default:
			fmt.Fprintf(&b, "%sSystem_Ext(%s, \"%s\", \"%s\")\n", indent, ids[e.ID], name, c4Text(strings.Trim(e.Technology+" · "+desc, " ·")))
		}
	}
	if m.Level == 2 {
		for _, e := range m.Elements {
			if e.Kind == C4Person {
				write("  ", e)
			}
		}
		fmt.Fprintf(&b, "  System_Boundary(boundary, \"%s\") {\n", c4Text(m.System))
		for _, e := range m.Elements {
			if e.Kind == C4Container {
				write("    ", e)
			}
		}
		b.WriteString("  }\n")
		for _, e := range m.Elements {
			if e.Kind == C4External || e.Kind == C4Service {
				write("  ", e)
			}
		}
	} else {
		for _, e := range m.Elements {
			write("  ", e)
		}
	}
	for _, r := range m.Relations {
		label := r.Kind
		if r.Count > 1 {
			label += fmt.Sprintf(" (x%d)", r.Count)
		}
		if r.Label != "" {
			fmt.Fprintf(&b, "  Rel(%s, %s, \"%s\", \"%s\")\n", ids[r.From], ids[r.To], label, c4Text(r.Label))
		} else {
			fmt.Fprintf(&b, "  Rel(%s, %s, \"%s\")\n", ids[r.From], ids[r.To], label)
		}
	}
	return b.String()
}

// c4Text makes a string safe inside a Mermaid C4 quoted argument.
func c4Text(s string) string {
	return strings.NewReplacer(`"`, "'", "\n", " ", "\r", " ", "\t", " ", "`", "'").Replace(strings.TrimSpace(s))
}
