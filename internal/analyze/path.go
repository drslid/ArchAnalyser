package analyze

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"archanalyser/internal/graph"
)

// PathStep is one check on the way from a resource to another.
type PathStep struct {
	Kind    string `json:"kind"` // sg-out | nacl-out | route | peering | tgw | route-back | nacl-in | sg-in | return-in | return-out
	OK      bool   `json:"ok"`
	Partial bool   `json:"partial,omitempty"` // the rule covers only part of the subnet
	ID      string `json:"id,omitempty"`      // group, ACL, route table or connection that decides
	Name    string `json:"name,omitempty"`
	Rule    string `json:"rule,omitempty"` // the rule or route that decides, as AWS shows it
}

// Path tells whether a resource may open a connection to another on one port, step by step.
type Path struct {
	From       string     `json:"from"`
	To         string     `json:"to"`
	Protocol   string     `json:"protocol"`
	Port       int        `json:"port"`
	Reachable  bool       `json:"reachable"`
	FromSubnet string     `json:"fromSubnet,omitempty"`
	ToSubnet   string     `json:"toSubnet,omitempty"`
	Reason     string     `json:"reason,omitempty"` // no-subnet: one side is not in a VPC of the scan
	Steps      []PathStep `json:"steps"`
}

type netIdx struct {
	byID     map[string]*graph.Node
	out, in  map[string][]graph.Edge
	sgByID   map[string]string // groupId -> node
	peerings map[string]*graph.Node
}

// NetworkPath checks, for each pair of subnets of the two resources, the security groups, the
// network ACLs (both ways: they are stateless), the routes and the peering or transit gateway on
// the way. It returns the first pair that works, else the first pair checked. Transit gateway
// route tables are not read: an attachment of both VPCs counts as a way through.
func NetworkPath(s *graph.Scan, from, to, proto string, port int) *Path {
	x := &netIdx{byID: map[string]*graph.Node{}, out: map[string][]graph.Edge{}, in: map[string][]graph.Edge{}, sgByID: map[string]string{}, peerings: map[string]*graph.Node{}}
	for _, n := range s.Nodes {
		x.byID[n.ID] = n
		switch n.Type {
		case "ec2:security-group":
			x.sgByID[str(n.Props["groupId"])] = n.ID
		case "ec2:vpc-peering":
			x.peerings[n.ID[strings.LastIndex(n.ID, "/")+1:]] = n
		}
	}
	for _, e := range s.Edges {
		x.out[e.From] = append(x.out[e.From], e)
		x.in[e.To] = append(x.in[e.To], e)
	}
	p := &Path{From: from, To: to, Protocol: proto, Port: port, Steps: []PathStep{}}
	srcs, dsts := x.subnets(from), x.subnets(to)
	if len(srcs) == 0 || len(dsts) == 0 {
		p.Reason = "no-subnet"
		return p
	}
	var first *Path
	for _, ss := range srcs {
		for _, ds := range dsts {
			c := *p
			c.FromSubnet, c.ToSubnet = x.byID[ss].Name, x.byID[ds].Name
			c.Steps, c.Reachable = x.check(from, to, ss, ds, proto, port)
			if c.Reachable {
				return &c
			}
			if first == nil {
				first = &c
			}
		}
	}
	return first
}

func (x *netIdx) subnets(id string) []string {
	var out []string
	for _, e := range x.out[id] {
		if e.Kind == graph.InSubnet && x.byID[e.To] != nil && x.byID[e.To].Type == "ec2:subnet" {
			out = append(out, e.To)
		}
	}
	sort.Strings(out)
	return out
}

func (x *netIdx) sgs(id string) []*graph.Node {
	var out []*graph.Node
	for _, e := range x.out[id] {
		if n := x.byID[e.To]; e.Kind == graph.HasSG && n != nil {
			out = append(out, n)
		}
	}
	return out
}

// attached returns the route table or network ACL of a subnet.
func (x *netIdx) attached(subnet, typ string) *graph.Node {
	for _, e := range x.in[subnet] {
		if n := x.byID[e.From]; e.Kind == graph.AttachedTo && n != nil && n.Type == typ {
			return n
		}
	}
	return nil
}

func (x *netIdx) check(from, to, ss, ds, proto string, port int) ([]PathStep, bool) {
	src, dst := x.byID[ss], x.byID[ds]
	srcNet, dstNet := prefix(str(src.Props["cidr"])), prefix(str(dst.Props["cidr"]))
	var steps []PathStep
	ok := true
	add := func(s PathStep) {
		steps = append(steps, s)
		ok = ok && s.OK
	}
	dstGroups := map[string]bool{}
	for _, g := range x.sgs(to) {
		dstGroups[str(g.Props["groupId"])] = true
	}
	if groups := x.sgs(from); len(groups) > 0 {
		add(sgOut(groups, dstGroups, dstNet, proto, port))
	}
	sameSubnet := ss == ds
	if !sameSubnet {
		add(naclStep("nacl-out", x.attached(ss, "ec2:network-acl"), true, dstNet, proto, port, port))
	}
	if str(src.Props["vpcId"]) != str(dst.Props["vpcId"]) {
		for _, s := range x.route(ss, ds, srcNet, dstNet) {
			add(s)
		}
	}
	if !sameSubnet {
		add(naclStep("nacl-in", x.attached(ds, "ec2:network-acl"), false, srcNet, proto, port, port))
	}
	if groups := x.sgs(to); len(groups) > 0 {
		add(x.sgIn(groups, from, srcNet, proto, port))
	}
	if !sameSubnet {
		// replies leave the destination and enter the source on an ephemeral port
		add(naclStep("return-out", x.attached(ds, "ec2:network-acl"), true, srcNet, proto, 32768, 60999))
		add(naclStep("return-in", x.attached(ss, "ec2:network-acl"), false, dstNet, proto, 32768, 60999))
	}
	return steps, ok
}

func sgOut(groups []*graph.Node, dstGroups map[string]bool, dst netip.Prefix, proto string, port int) PathStep {
	step := PathStep{Kind: "sg-out", ID: groups[0].ID, Name: groups[0].Name}
	for _, g := range groups {
		for _, r := range objs(g.Props["egress"]) {
			if !covers(str(r["ports"]), proto, port, port) {
				continue
			}
			for _, peer := range strs(r["sources"]) {
				full, part := cidrMatch(peer, dst)
				if full || part || dstGroups[peer] {
					s := PathStep{Kind: "sg-out", OK: true, Partial: part && !full && !dstGroups[peer], ID: g.ID, Name: g.Name, Rule: str(r["ports"]) + " → " + peer}
					if !s.Partial {
						return s
					}
					step = s
				}
			}
		}
	}
	return step
}

func (x *netIdx) sgIn(groups []*graph.Node, from string, src netip.Prefix, proto string, port int) PathStep {
	mine := map[string]bool{}
	for _, g := range x.sgs(from) {
		mine[g.ID] = true
	}
	step := PathStep{Kind: "sg-in", ID: groups[0].ID, Name: groups[0].Name}
	for _, g := range groups {
		for _, e := range x.in[g.ID] {
			if e.Kind != graph.Allows || !covers(e.Label, proto, port, port) {
				continue
			}
			peer := x.byID[e.From]
			full, part := mine[e.From], false
			if peer != nil && (peer.Type == "net:cidr" || peer.Type == "net:internet") {
				cidr := peer.Name
				if peer.Type == "net:internet" {
					cidr = "0.0.0.0/0"
				}
				full, part = cidrMatch(cidr, src)
			}
			if full || part {
				name := e.From
				if peer != nil {
					name = peer.Name
				}
				s := PathStep{Kind: "sg-in", OK: true, Partial: !full, ID: g.ID, Name: g.Name, Rule: e.Label + " ← " + name}
				if full {
					return s
				}
				step = s
			}
		}
	}
	return step
}

// naclStep applies the first matching entry of a network ACL (entries in rule order).
func naclStep(kind string, acl *graph.Node, egress bool, peer netip.Prefix, proto string, lo, hi int) PathStep {
	if acl == nil {
		return PathStep{Kind: kind, OK: true}
	}
	entries := objs(acl.Props["entries"])
	sort.SliceStable(entries, func(i, j int) bool { return num(entries[i]["rule"]) < num(entries[j]["rule"]) })
	for _, e := range entries {
		if e["egress"] != egress {
			continue
		}
		full, _ := cidrMatch(str(e["cidr"]), peer)
		if !full || !covers(str(e["ports"]), proto, lo, hi) {
			continue
		}
		rule := strconv.Itoa(num(e["rule"]))
		if num(e["rule"]) == 32767 {
			rule = "*"
		}
		return PathStep{Kind: kind, OK: str(e["action"]) == "allow", ID: acl.ID, Name: acl.Name, Rule: rule + " " + str(e["action"]) + " " + str(e["ports"]) + " " + str(e["cidr"])}
	}
	return PathStep{Kind: kind, ID: acl.ID, Name: acl.Name, Rule: "* deny"}
}

// route follows the route table of the source subnet to the destination VPC, then checks the way back.
func (x *netIdx) route(ss, ds string, srcNet, dstNet netip.Prefix) []PathStep {
	there := x.bestRoute(ss, dstNet)
	there.Kind = "route"
	if !there.OK {
		return []PathStep{there}
	}
	steps := []PathStep{there}
	target := there.Rule[strings.LastIndex(there.Rule, " ")+1:]
	srcVPC, dstVPC := str(x.byID[ss].Props["vpcId"]), str(x.byID[ds].Props["vpcId"])
	switch {
	case strings.HasPrefix(target, "pcx-"):
		pc := x.peerings[target]
		link := PathStep{Kind: "peering", Rule: target}
		if pc != nil {
			link.ID, link.Name = pc.ID, pc.Name
			vpcs := map[string]bool{}
			for _, side := range []string{"requester", "accepter"} {
				if m, ok := pc.Props[side].(map[string]any); ok {
					vpcs[str(m["vpcId"])] = true
				} else if m, ok := pc.Props[side].(map[string]string); ok {
					vpcs[m["vpcId"]] = true
				}
			}
			link.OK = vpcs[srcVPC] && vpcs[dstVPC] && str(pc.Props["status"]) == "active"
		}
		steps = append(steps, link)
	case strings.HasPrefix(target, "tgw-"):
		link := PathStep{Kind: "tgw", Rule: target}
		attached := map[string]bool{}
		for _, n := range x.byID {
			if n.Type == "ec2:transit-gateway-attachment" && str(n.Props["transitGateway"]) == target && str(n.Props["state"]) != "deleted" {
				attached[str(n.Props["resourceId"])] = true
			}
		}
		link.OK = attached[srcVPC] && attached[dstVPC]
		steps = append(steps, link)
	default:
		// an Internet, NAT or VPN gateway leaves the private network
		steps[0].OK = false
		return steps
	}
	back := x.bestRoute(ds, srcNet)
	back.Kind = "route-back"
	if back.OK && !strings.HasSuffix(back.Rule, " "+target) {
		back.OK = false
	}
	return append(steps, back)
}

// bestRoute is the longest route of a subnet's route table that contains the destination.
func (x *netIdx) bestRoute(subnet string, dst netip.Prefix) PathStep {
	rt := x.attached(subnet, "ec2:route-table")
	if rt == nil {
		return PathStep{}
	}
	step := PathStep{ID: rt.ID, Name: rt.Name}
	best := -1
	for _, r := range objs(rt.Props["routes"]) {
		full, _ := cidrMatch(str(r["destination"]), dst)
		if b := prefix(str(r["destination"])).Bits(); full && b > best && str(r["state"]) != "blackhole" {
			best = b
			step.OK, step.Rule = true, str(r["destination"])+" → "+str(r["target"])
		}
	}
	return step
}

// covers tells whether a port label ("all", "tcp", "tcp/443", "tcp/1024-65535") covers [lo, hi].
func covers(label, proto string, lo, hi int) bool {
	if label == "all" || label == "" {
		return true
	}
	p, ports, _ := strings.Cut(label, "/")
	if p != proto && p != "all" {
		return false
	}
	if ports == "" || ports == "all" {
		return true
	}
	a, b, found := strings.Cut(ports, "-")
	from, err1 := strconv.Atoi(a)
	to := from
	var err2 error
	if found {
		to, err2 = strconv.Atoi(b)
	}
	return err1 == nil && err2 == nil && from <= lo && hi <= to
}

func prefix(cidr string) netip.Prefix {
	p, _ := netip.ParsePrefix(cidr)
	return p.Masked()
}

// cidrMatch: full when the rule's range contains the whole target, partial when they overlap.
func cidrMatch(rule string, target netip.Prefix) (full, partial bool) {
	r, err := netip.ParsePrefix(rule)
	if err != nil || !target.IsValid() || r.Addr().Is4() != target.Addr().Is4() {
		return false, false
	}
	r = r.Masked()
	full = r.Bits() <= target.Bits() && r.Contains(target.Addr())
	return full, !full && r.Overlaps(target)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int32:
		return int(n)
	case int:
		return n
	}
	return 0
}

func strs(v any) []string {
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			out = append(out, str(x))
		}
		return out
	}
	return nil
}

// objs reads a list of objects, as collected ([]map) or loaded from JSON ([]any).
func objs(v any) []map[string]any {
	var out []map[string]any
	switch l := v.(type) {
	case []map[string]any:
		out = append(out, l...)
	case []map[string]string:
		for _, m := range l {
			o := map[string]any{}
			for k, s := range m {
				o[k] = s
			}
			out = append(out, o)
		}
	case []any:
		for _, x := range l {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	return out
}
