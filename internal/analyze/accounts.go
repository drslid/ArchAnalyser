package analyze

import (
	"sort"
	"strings"
	"time"

	"archanalyser/internal/graph"
)

// maxLinkExamples bounds the example relations kept for one link between two accounts.
const maxLinkExamples = 6

// Relation categories of a link between accounts, in display order.
const (
	RelTraffic = "traffic" // a request or a network flow can go through
	RelAccess  = "access"  // an identity can use a resource (roles, secrets)
	RelEvent   = "event"   // events, logs, metrics and backups are sent across
	RelConfig  = "config"  // anything else: encryption keys, images, certificates, containment
)

var relCategories = []string{RelTraffic, RelAccess, RelEvent, RelConfig}

// relCategory sorts an edge kind into a category; a stub that no edge reaches counts as "config".
func relCategory(kind string) string {
	switch kind {
	case graph.RoutesTo, graph.Targets, graph.ReachesSG, graph.Allows, graph.Alias, graph.RouteVia, graph.Peers:
		return RelTraffic
	case graph.CanAccess, graph.Assumes, graph.SecretRef:
		return RelAccess
	case graph.Triggers, graph.LogsTo, graph.Monitors, graph.BacksUp:
		return RelEvent
	}
	return RelConfig
}

// AccountScan is a project of a space with its latest finished scan (nil when it has none).
// Account is the AWS account the project's connection reaches, when known: it places a project
// that was never scanned among the accounts of the space.
type AccountScan struct {
	ProjectID   string
	ProjectName string
	Env         string
	Account     string
	Scan        *graph.Scan
}

// AccountProject is a project of the space that reaches an account.
type AccountProject struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Env     string `json:"env,omitempty"`
	Scanned bool   `json:"scanned"`
}

// Severities counts findings by severity.
type Severities struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
	Info   int `json:"info"`
}

// AccountNode is one AWS account of the map.
type AccountNode struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"` // alias, or the name of a project of the space
	Alias string `json:"alias,omitempty"`
	// InSpace: a project of the space reaches the account; otherwise it is only referenced by others.
	InSpace  bool             `json:"inSpace"`
	Scanned  bool             `json:"scanned"` // a finished scan describes the account
	Projects []AccountProject `json:"projects"`
	// Resources are the resources collected in the account (references to other accounts excluded).
	Resources int        `json:"resources"`
	Findings  Severities `json:"findings"`
	Regions   []string   `json:"regions"`
	LastScan  *time.Time `json:"lastScan,omitempty"`
	// LinksOut and LinksIn count the relations that leave and reach the account.
	LinksOut int `json:"linksOut"`
	LinksIn  int `json:"linksIn"`
}

// LinkExample is one relation behind a link between two accounts.
type LinkExample struct {
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	Target     string `json:"target"`
	TargetName string `json:"targetName"`
	Kind       string `json:"kind"` // edge kind; "reference" for a resource that no relation reaches
	Category   string `json:"category"`
	Label      string `json:"label,omitempty"`
}

// AccountLink is a directed link: the scanned account From refers to resources of the account To.
type AccountLink struct {
	From     string         `json:"from"`
	To       string         `json:"to"`
	Count    int            `json:"count"`
	Kinds    map[string]int `json:"kinds"` // relations per category
	Examples []LinkExample  `json:"examples"`
}

// AccountsMap is the cross-account picture of a space.
type AccountsMap struct {
	Accounts  []AccountNode    `json:"accounts"`
	Links     []AccountLink    `json:"links"`
	Unscanned []AccountProject `json:"unscanned"` // projects without a finished scan
}

func isAccountID(s string) bool {
	if len(s) != 12 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// nodeAccount is the AWS account of a node, from its account or from its ARN; "" when unknown
// (Internet, service principals, IP addresses, global names, AWS-managed resources).
func nodeAccount(n *graph.Node, id string) string {
	if n != nil && isAccountID(n.Account) {
		return n.Account
	}
	if rest, ok := strings.CutPrefix(id, "account:"); ok && isAccountID(rest) {
		return rest
	}
	if strings.HasPrefix(id, "arn:") {
		if parts := strings.SplitN(id, ":", 6); len(parts) == 6 && isAccountID(parts[4]) {
			return parts[4]
		}
	}
	return ""
}

func isStub(n *graph.Node) bool {
	return n != nil && n.Props != nil && n.Props["stub"] == true
}

// syntheticType tells the nodes that stand for something other than a resource of the account:
// Internet, addresses, the account itself, service principals and external patterns.
func syntheticType(t string) bool {
	return strings.HasPrefix(t, "net:") || t == "aws:account" || t == "aws:external" || t == "aws:service-principal"
}

func displayName(n *graph.Node, id string) string {
	if n != nil && n.Name != "" {
		return n.Name
	}
	return id
}

// linkAcc accumulates the relations of one link.
type linkAcc struct {
	link     AccountLink
	examples []LinkExample
}

func (l *linkAcc) add(ex LinkExample) {
	l.link.Count++
	l.link.Kinds[ex.Category]++
	l.examples = append(l.examples, ex)
}

// Accounts builds the map of the AWS accounts of a space from the latest finished scan of each of
// its projects. A scan describes one account; every relation (or stub resource) that reaches a
// resource of another account becomes a link from the scanned account to that account. An account
// scanned by several projects is merged by account ID and described by its newest scan. Accounts
// that are referenced but not reached by any project of the space are marked as outside of it.
func Accounts(in []AccountScan) *AccountsMap {
	type acc struct {
		node AccountNode
		scan *graph.Scan
	}
	accs := map[string]*acc{}
	get := func(id string) *acc {
		a := accs[id]
		if a == nil {
			a = &acc{node: AccountNode{ID: id, Projects: []AccountProject{}, Regions: []string{}}}
			accs[id] = a
		}
		return a
	}
	out := &AccountsMap{Unscanned: []AccountProject{}}

	sorted := append([]AccountScan(nil), in...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ProjectName != sorted[j].ProjectName {
			return sorted[i].ProjectName < sorted[j].ProjectName
		}
		return sorted[i].ProjectID < sorted[j].ProjectID
	})
	for _, p := range sorted {
		pr := AccountProject{ID: p.ProjectID, Name: p.ProjectName, Env: p.Env}
		id := ""
		if p.Scan != nil && len(p.Scan.Accounts) > 0 && isAccountID(p.Scan.Accounts[0].ID) {
			id = p.Scan.Accounts[0].ID
		}
		if id == "" {
			out.Unscanned = append(out.Unscanned, pr)
			if isAccountID(p.Account) {
				a := get(p.Account)
				a.node.InSpace = true
				a.node.Projects = append(a.node.Projects, pr)
			}
			continue
		}
		pr.Scanned = true
		a := get(id)
		a.node.InSpace, a.node.Scanned = true, true
		a.node.Projects = append(a.node.Projects, pr)
		if a.scan == nil || p.Scan.FinishedAt.After(a.scan.FinishedAt) {
			a.scan = p.Scan
		}
	}

	links := map[[2]string]*linkAcc{}
	addLink := func(from, to string, ex LinkExample) {
		key := [2]string{from, to}
		l := links[key]
		if l == nil {
			l = &linkAcc{link: AccountLink{From: from, To: to, Kinds: map[string]int{}}}
			links[key] = l
		}
		l.add(ex)
	}

	ids := make([]string, 0, len(accs))
	for id := range accs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, own := range ids {
		a := accs[own]
		if a.scan == nil {
			continue
		}
		s := a.scan
		if !s.FinishedAt.IsZero() {
			t := s.FinishedAt
			a.node.LastScan = &t
		}
		a.node.Alias = s.Accounts[0].Alias
		a.node.Regions = append([]string{}, s.Accounts[0].Regions...)
		sort.Strings(a.node.Regions)
		for _, f := range s.Findings {
			switch f.Severity {
			case "high":
				a.node.Findings.High++
			case "medium":
				a.node.Findings.Medium++
			case "low":
				a.node.Findings.Low++
			default:
				a.node.Findings.Info++
			}
		}

		byID := make(map[string]*graph.Node, len(s.Nodes))
		for _, n := range s.Nodes {
			byID[n.ID] = n
		}
		foreign := func(id string) string {
			if x := nodeAccount(byID[id], id); x != "" && x != own {
				return x
			}
			return ""
		}
		for _, n := range s.Nodes {
			if !isStub(n) && foreign(n.ID) == "" && !syntheticType(n.Type) {
				a.node.Resources++
			}
		}
		if len(a.node.Regions) == 0 {
			seen := map[string]bool{}
			for _, n := range s.Nodes {
				if n.Region != "" && !isStub(n) && !seen[n.Region] {
					seen[n.Region] = true
					a.node.Regions = append(a.node.Regions, n.Region)
				}
			}
			sort.Strings(a.node.Regions)
		}

		reached := map[string]bool{}
		for _, e := range s.Edges {
			ff, tf := foreign(e.From), foreign(e.To)
			if (ff == "") == (tf == "") {
				continue // no foreign end, or two foreign ends: not a link of this account
			}
			other, id := tf, e.To
			if ff != "" {
				other, id = ff, e.From
			}
			reached[id] = true
			addLink(own, other, LinkExample{
				Source: e.From, SourceName: displayName(byID[e.From], e.From),
				Target: e.To, TargetName: displayName(byID[e.To], e.To),
				Kind: e.Kind, Category: relCategory(e.Kind), Label: e.Label,
			})
		}
		// Resources of other accounts that no relation reaches (a peering, a trust…).
		for _, n := range s.Nodes {
			if x := foreign(n.ID); x != "" && isStub(n) && !reached[n.ID] {
				addLink(own, x, LinkExample{
					Source: n.ID, SourceName: displayName(n, n.ID), Target: n.ID, TargetName: displayName(n, n.ID),
					Kind: "reference", Category: RelConfig,
				})
			}
		}
	}

	for key, l := range links {
		get(key[1]) // referenced accounts outside the space
		l.link.Examples = pickExamples(l.examples)
		out.Links = append(out.Links, l.link)
		accs[key[0]].node.LinksOut += l.link.Count
		accs[key[1]].node.LinksIn += l.link.Count
	}
	sort.Slice(out.Links, func(i, j int) bool {
		a, b := out.Links[i], out.Links[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.From != b.From {
			return a.From < b.From
		}
		return a.To < b.To
	})
	if out.Links == nil {
		out.Links = []AccountLink{}
	}

	for _, a := range accs {
		if a.node.Alias != "" {
			a.node.Name = a.node.Alias
		} else if len(a.node.Projects) > 0 {
			a.node.Name = a.node.Projects[0].Name
		}
		out.Accounts = append(out.Accounts, a.node)
	}
	sort.Slice(out.Accounts, func(i, j int) bool {
		a, b := out.Accounts[i], out.Accounts[j]
		if a.InSpace != b.InSpace {
			return a.InSpace
		}
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if an != bn {
			return an < bn
		}
		return a.ID < b.ID
	})
	if out.Accounts == nil {
		out.Accounts = []AccountNode{}
	}
	return out
}

// pickExamples keeps at most maxLinkExamples relations, one category after the other so that a
// busy category does not hide the others, in a stable order.
func pickExamples(all []LinkExample) []LinkExample {
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.SourceName != b.SourceName {
			return a.SourceName < b.SourceName
		}
		if a.TargetName != b.TargetName {
			return a.TargetName < b.TargetName
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Label < b.Label
	})
	byCat := map[string][]LinkExample{}
	for _, ex := range all {
		byCat[ex.Category] = append(byCat[ex.Category], ex)
	}
	picked := []LinkExample{}
	for round := 0; len(picked) < maxLinkExamples && len(picked) < len(all); round++ {
		for _, c := range relCategories {
			if round < len(byCat[c]) && len(picked) < maxLinkExamples {
				picked = append(picked, byCat[c][round])
			}
		}
	}
	return picked
}
