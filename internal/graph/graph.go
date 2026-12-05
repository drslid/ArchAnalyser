// Package graph holds the normalised architecture graph produced by a scan.
package graph

import (
	"sort"
	"sync"
	"time"
)

// Node is one AWS resource (or a synthetic element such as "Internet").
type Node struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Name    string            `json:"name"`
	Account string            `json:"account,omitempty"`
	Region  string            `json:"region,omitempty"`
	Tags    map[string]string `json:"tags,omitempty"`
	Props   map[string]any    `json:"props,omitempty"`
	Program string            `json:"program,omitempty"`
	Env     string            `json:"env,omitempty"`
}

// Edge is a typed relation between two nodes.
type Edge struct {
	From  string         `json:"from"`
	To    string         `json:"to"`
	Kind  string         `json:"kind"`
	Label string         `json:"label,omitempty"`
	Props map[string]any `json:"props,omitempty"`
}

// Edge kinds.
const (
	Contains   = "contains"   // parent -> child (VPC -> subnet, LB -> listener)
	InSubnet   = "in-subnet"  // resource -> subnet
	HasSG      = "has-sg"     // resource -> security group
	RoutesTo   = "routes-to"  // traffic routing (CloudFront -> origin, rule -> TG, API -> integration)
	Targets    = "targets"    // target group -> target
	Runs       = "runs"       // service -> task definition / task
	UsesImage  = "uses-image" // task definition -> ECR repository
	Assumes    = "assumes"    // compute -> IAM role
	CanAccess  = "can-access" // IAM role -> resource (from its policies)
	EncryptBy  = "encrypted-by"
	LogsTo     = "logs-to"
	ProtectBy  = "protected-by" // CloudFront/ALB/API -> WAF
	UsesCert   = "uses-cert"
	Allows     = "allows"   // source (SG/CIDR) -> SG, label = ports
	Triggers   = "triggers" // event source -> function/target
	SecretRef  = "secret-ref"
	Alias      = "alias" // DNS name -> resource
	RouteVia   = "route-via"
	Peers      = "peers"
	Monitors   = "monitors"
	BacksUp    = "backs-up"
	ReachesSG  = "reaches" // computed: SG allowed by SG rules (potential network flow)
	AttachedTo = "attached-to"
)

// Graph is safe for concurrent use while collectors run.
type Graph struct {
	mu    sync.Mutex
	nodes map[string]*Node
	edges []Edge
	seen  map[string]bool
}

func New() *Graph {
	return &Graph{nodes: map[string]*Node{}, seen: map[string]bool{}}
}

// Add inserts a node or merges it into an existing one with the same ID.
func (g *Graph) Add(n *Node) *Node {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old, ok := g.nodes[n.ID]; ok {
		if old.Name == "" {
			old.Name = n.Name
		}
		if old.Type == "" || old.Type == "unknown" {
			old.Type = n.Type
		}
		for k, v := range n.Tags {
			if old.Tags == nil {
				old.Tags = map[string]string{}
			}
			old.Tags[k] = v
		}
		for k, v := range n.Props {
			if old.Props == nil {
				old.Props = map[string]any{}
			}
			old.Props[k] = v
		}
		return old
	}
	g.nodes[n.ID] = n
	return n
}

// Link adds an edge once (same from/to/kind/label is deduplicated).
func (g *Graph) Link(from, to, kind, label string, props map[string]any) {
	if from == "" || to == "" || from == to {
		return
	}
	key := from + "\x00" + to + "\x00" + kind + "\x00" + label
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.seen[key] {
		return
	}
	g.seen[key] = true
	g.edges = append(g.edges, Edge{From: from, To: to, Kind: kind, Label: label, Props: props})
}

func (g *Graph) Get(id string) *Node {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.nodes[id]
}

// Nodes returns the nodes sorted by type then name.
func (g *Graph) Nodes() []*Node {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]*Node, 0, len(g.nodes))
	for _, n := range g.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (g *Graph) Edges() []Edge {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]Edge(nil), g.edges...)
}

// Account describes the identity used for one scanned account.
type Account struct {
	ID      string   `json:"id"`
	Caller  string   `json:"caller"`
	Alias   string   `json:"alias,omitempty"`
	Regions []string `json:"regions"`
}

// Call aggregates the outcome of one AWS API action during a scan.
type Call struct {
	Service   string `json:"service"`
	Operation string `json:"operation"`
	Action    string `json:"action"`
	Region    string `json:"region,omitempty"`
	OK        int    `json:"ok"`
	Denied    int    `json:"denied"`
	Failed    int    `json:"failed"`
	LastError string `json:"lastError,omitempty"`
}

// Finding is an automatic check result.
type Finding struct {
	Check    string   `json:"check"`
	Severity string   `json:"severity"` // high, medium, low, info
	Resource string   `json:"resource"`
	Detail   string   `json:"detail"`
	Related  []string `json:"related,omitempty"`
}

// Hop is one step of a flow.
type Hop struct {
	Node  string `json:"node"`
	Via   string `json:"via,omitempty"` // edge kind used to reach this node
	Label string `json:"label,omitempty"`
}

// Flow is an end-to-end path from an entry point; Deps are what the final compute reaches
// (databases through security groups, AWS services through its IAM role).
type Flow struct {
	Entry   string `json:"entry"`
	Program string `json:"program,omitempty"`
	Env     string `json:"env,omitempty"`
	Hops    []Hop  `json:"hops"`
	Deps    []Hop  `json:"deps,omitempty"`
}

// Scan is the document written by a scan (scan.json).
type Scan struct {
	Schema     int       `json:"schema"`
	Tool       string    `json:"tool"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	Accounts   []Account `json:"accounts"`
	Programs   []string  `json:"programs"`
	Nodes      []*Node   `json:"nodes"`
	Edges      []Edge    `json:"edges"`
	Calls      []Call    `json:"calls"`
	Findings   []Finding `json:"findings"`
	Flows      []Flow    `json:"flows"`
	Errors     []string  `json:"errors,omitempty"`
	// TagRegions lists the regions (and "global") whose tags were all read with the tagging API:
	// there, a resource without tags really has none.
	TagRegions []string `json:"tagRegions,omitempty"`
}
