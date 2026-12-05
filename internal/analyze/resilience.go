package analyze

import (
	"sort"

	"archanalyser/internal/graph"
)

// Verdicts of a component.
const (
	Redundant = "redundant"
	SPOF      = "spof"   // single point of failure
	NoData    = "nodata" // not enough data in the scan to tell
)

// ResilienceRow is the redundancy of one component and the recovery indicators the scan holds.
// Code and N identify the reason in a machine-readable way (the interface translates it); Reason
// is the same in English.
type ResilienceRow struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Name    string   `json:"name"`
	Region  string   `json:"region,omitempty"`
	Program string   `json:"program,omitempty"`
	Env     string   `json:"env,omitempty"`
	AZs     []string `json:"azs"`
	AZBasis string   `json:"azBasis,omitempty"` // placement: where tasks or instances run; subnets: where they may run
	Verdict string   `json:"verdict"`
	Code    string   `json:"code"`
	N       int      `json:"n,omitempty"`
	Reason  string   `json:"reason"`
	// Recovery indicators, only when the scan read them.
	BackupDays *int  `json:"backupDays,omitempty"`
	MultiAZ    *bool `json:"multiAz,omitempty"`
	Members    *int  `json:"members,omitempty"` // instances of a cluster, nodes of a replication group
}

// ResilienceGroup summarises the components of one program and environment.
type ResilienceGroup struct {
	Program    string  `json:"program"`
	Env        string  `json:"env"`
	Components int     `json:"components"`
	Redundant  int     `json:"redundant"`
	SPOF       int     `json:"spof"`
	NoData     int     `json:"nodata"`
	Percent    float64 `json:"percent"` // redundant among the components that could be judged
}

// ResilienceFlow is a flow that goes through at least one single point of failure.
type ResilienceFlow struct {
	Entry     string   `json:"entry"`
	EntryName string   `json:"entryName"`
	Program   string   `json:"program,omitempty"`
	Env       string   `json:"env,omitempty"`
	SPOFs     []string `json:"spofs"` // ids of the components, in the order of the flow
}

// ResilienceReport is the redundancy and recovery posture of a scope.
type ResilienceReport struct {
	Components    []ResilienceRow   `json:"components"`
	Groups        []ResilienceGroup `json:"groups"`
	Redundant     int               `json:"redundant"`
	SPOF          int               `json:"spof"`
	NoData        int               `json:"nodata"`
	FlowsAssessed int               `json:"flowsAssessed"` // flows that go through at least one assessed component
	Flows         []ResilienceFlow  `json:"flows"`
}

// reasons are the English texts of the codes.
var reasons = map[string]string{
	"db-multi-az":       "Multi-AZ: a standby in another zone takes over",
	"db-single-az":      "Single-AZ database: no standby in another zone",
	"db-unknown":        "Multi-AZ setting not read",
	"db-members":        "Cluster with several instances (writer and replicas)",
	"db-cluster-single": "Cluster with a single instance and no multi-AZ",
	"db-no-members":     "No instance of the cluster was read",
	"lb-zones":          "Load balancer in several zones",
	"lb-one-zone":       "Load balancer in a single zone",
	"scale-none":        "Nothing desired (scaled to zero)",
	"scale-one":         "A single task or instance desired",
	"scale-spread":      "Running in several zones",
	"scale-one-az":      "Several desired, all running in one zone",
	"ec2-single":        "A single instance, in one zone",
	"subnets-spread":    "Subnets in several zones",
	"subnets-one":       "Subnets in a single zone",
	"no-az":             "Zones or size not read",
	"no-subnets":        "No subnet read",
	"cache-replicas":    "Replication group with replicas",
	"cache-no-replica":  "No replica: a node failure loses its data",
}

func reasonText(code string) string { return reasons[code] }

// resIndex gives quick access to the nodes and relations of a scan.
type resIndex struct {
	nodes map[string]*graph.Node
	out   map[string]map[string][]string // from -> kind -> targets
}

func newResIndex(s *graph.Scan) *resIndex {
	x := &resIndex{nodes: map[string]*graph.Node{}, out: map[string]map[string][]string{}}
	for _, n := range s.Nodes {
		x.nodes[n.ID] = n
	}
	for _, e := range s.Edges {
		if x.out[e.From] == nil {
			x.out[e.From] = map[string][]string{}
		}
		x.out[e.From][e.Kind] = append(x.out[e.From][e.Kind], e.To)
	}
	return x
}

// subnetAZs returns the zones of the subnets a resource is in (sorted) and whether one of its subnets
// has no known zone.
func (x *resIndex) subnetAZs(id string) (azs []string, unresolved bool) {
	seen := map[string]bool{}
	for _, to := range x.out[id][graph.InSubnet] {
		sn := x.nodes[to]
		az := ""
		if sn != nil && sn.Type == "ec2:subnet" {
			az = asString(sn.Props["az"])
		}
		if az == "" {
			unresolved = true
		} else if !seen[az] {
			seen[az] = true
			azs = append(azs, az)
		}
	}
	sort.Strings(azs)
	return azs, unresolved
}

func (x *resIndex) children(id, typ string) []*graph.Node {
	var out []*graph.Node
	for _, to := range x.out[id][graph.Contains] {
		if n := x.nodes[to]; n != nil && n.Type == typ {
			out = append(out, n)
		}
	}
	return out
}

func distinctSorted(v []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range v {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func (r *ResilienceRow) set(verdict, code string, n int) {
	r.Verdict, r.Code, r.N, r.Reason = verdict, code, n, reasonText(code)
}

// bySubnets judges a component by the zones of its subnets.
func (r *ResilienceRow) bySubnets(x *resIndex, id, spread, one string) {
	azs, unresolved := x.subnetAZs(id)
	r.AZs, r.AZBasis = azs, "subnets"
	switch {
	case len(azs) >= 2:
		r.set(Redundant, spread, len(azs))
	case unresolved:
		r.set(NoData, "no-az", 0)
	case len(azs) == 1:
		r.set(SPOF, one, 1)
	default:
		r.AZBasis = ""
		r.set(NoData, "no-subnets", 0)
	}
}

func intProp(n *graph.Node, key string) (int, bool) { return toInt(n.Props[key]) }

// Resilience reports, per component of a scope, whether the loss of one availability zone or of one
// instance stops it, from what the scan holds: subnet zones, task placement, instance counts and
// the Multi-AZ and backup settings of databases. A component whose zones the scan could not read
// is "not enough data", never "redundant". RTO and RPO cannot be read from an account: only
// measured indicators (retention days, Multi-AZ, replicas) are reported.
func Resilience(s *graph.Scan, scope map[string]bool) *ResilienceReport {
	x := newResIndex(s)
	rep := &ResilienceReport{Components: []ResilienceRow{}, Groups: []ResilienceGroup{}, Flows: []ResilienceFlow{}}

	// members of the DB clusters, ASGs and ElastiCache replication groups
	hasParent := map[string]bool{} // DB instances of a cluster, EC2 instances of a group: judged with their parent
	cacheGroup := map[string][]*graph.Node{}
	for _, n := range s.Nodes {
		switch n.Type {
		case "rds:cluster":
			for _, c := range x.children(n.ID, "rds:instance") {
				hasParent[c.ID] = true
			}
		case "autoscaling:group":
			for _, c := range x.children(n.ID, "ec2:instance") {
				hasParent[c.ID] = true
			}
		case "elasticache:cluster":
			if g := asString(n.Props["replicationGroup"]); g != "" {
				cacheGroup[g] = append(cacheGroup[g], n)
			}
		}
	}

	seenGroup := map[string]bool{}
	byID := map[string]*ResilienceRow{}
	for _, n := range s.Nodes {
		if scope != nil && !scope[n.ID] {
			continue
		}
		if stub, _ := n.Props["stub"].(bool); stub {
			continue
		}
		if ext, _ := n.Props["external"].(bool); ext {
			continue
		}
		row := ResilienceRow{ID: n.ID, Type: n.Type, Name: n.Name, Region: n.Region, Program: n.Program, Env: n.Env, AZs: []string{}}
		switch n.Type {
		case "rds:instance":
			if hasParent[n.ID] {
				continue
			}
			if v, ok := intProp(n, "backupRetention"); ok {
				row.BackupDays = &v
			}
			if m, ok := n.Props["multiAz"].(bool); ok {
				row.MultiAZ = &m
				if m {
					row.set(Redundant, "db-multi-az", 0)
				} else {
					row.set(SPOF, "db-single-az", 0)
				}
			} else {
				row.set(NoData, "db-unknown", 0)
			}
		case "rds:cluster":
			if v, ok := intProp(n, "backupRetention"); ok {
				row.BackupDays = &v
			}
			members := len(x.children(n.ID, "rds:instance"))
			row.Members = &members
			m, hasM := n.Props["multiAz"].(bool)
			if hasM {
				row.MultiAZ = &m
			}
			switch {
			case members >= 2:
				row.set(Redundant, "db-members", members)
			case hasM && m:
				row.set(Redundant, "db-multi-az", 0)
			case members == 1:
				row.set(SPOF, "db-cluster-single", 1)
			default:
				row.set(NoData, "db-no-members", 0)
			}
		case "elbv2:load-balancer", "elb:load-balancer":
			row.bySubnets(x, n.ID, "lb-zones", "lb-one-zone")
		case "ecs:service":
			ecsService(x, n, &row)
		case "autoscaling:group":
			asGroup(x, n, &row)
		case "ec2:instance":
			if hasParent[n.ID] {
				continue
			}
			if st := asString(n.Props["state"]); st == "terminated" || st == "shutting-down" {
				continue
			}
			row.AZs, _ = x.subnetAZs(n.ID)
			row.AZBasis = "placement"
			row.set(SPOF, "ec2-single", 1)
		case "lambda:function", "efs:file-system":
			if n.Type == "lambda:function" && len(x.out[n.ID][graph.InSubnet]) == 0 {
				continue // outside a VPC, Lambda runs in every zone of the region
			}
			row.bySubnets(x, n.ID, "subnets-spread", "subnets-one")
		case "ec2:vpc-endpoint":
			if t := asString(n.Props["endpointType"]); t != "Interface" {
				continue
			}
			row.bySubnets(x, n.ID, "subnets-spread", "subnets-one")
		case "elasticache:cluster":
			g := asString(n.Props["replicationGroup"])
			if g != "" {
				if seenGroup[g] {
					continue
				}
				seenGroup[g] = true
				row.Name = g
			}
			members := 1
			if g != "" {
				members = len(cacheGroup[g])
			}
			row.Members = &members
			if g != "" && members >= 2 {
				row.set(Redundant, "cache-replicas", members-1)
			} else {
				row.set(SPOF, "cache-no-replica", 0)
			}
		default:
			continue
		}
		rep.Components = append(rep.Components, row)
	}
	order := map[string]int{SPOF: 0, NoData: 1, Redundant: 2}
	sort.Slice(rep.Components, func(i, j int) bool {
		a, b := rep.Components[i], rep.Components[j]
		if a.Verdict != b.Verdict {
			return order[a.Verdict] < order[b.Verdict]
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		return a.Name < b.Name
	})

	groups := map[[2]string]*ResilienceGroup{}
	for i := range rep.Components {
		c := &rep.Components[i]
		byID[c.ID] = c
		k := [2]string{c.Program, c.Env}
		g := groups[k]
		if g == nil {
			g = &ResilienceGroup{Program: c.Program, Env: c.Env}
			groups[k] = g
		}
		g.Components++
		switch c.Verdict {
		case Redundant:
			g.Redundant++
			rep.Redundant++
		case SPOF:
			g.SPOF++
			rep.SPOF++
		default:
			g.NoData++
			rep.NoData++
		}
	}
	for _, g := range groups {
		g.Percent = percent(g.Redundant, g.Redundant+g.SPOF)
		rep.Groups = append(rep.Groups, *g)
	}
	sort.Slice(rep.Groups, func(i, j int) bool {
		a, b := rep.Groups[i], rep.Groups[j]
		if (a.Program == "") != (b.Program == "") {
			return b.Program == ""
		}
		if a.SPOF != b.SPOF {
			return a.SPOF > b.SPOF
		}
		if a.Program != b.Program {
			return a.Program < b.Program
		}
		return a.Env < b.Env
	})

	// flows: the components along the path and the ones it depends on
	for _, f := range s.Flows {
		if scope != nil && !scope[f.Entry] {
			continue
		}
		fl := ResilienceFlow{Entry: f.Entry, Program: f.Program, Env: f.Env, SPOFs: []string{}}
		if n := x.nodes[f.Entry]; n != nil {
			fl.EntryName = n.Name
		}
		assessed := false
		seen := map[string]bool{}
		for _, h := range append(append([]graph.Hop{}, f.Hops...), f.Deps...) {
			c := byID[h.Node]
			if c == nil || c.Verdict == NoData || seen[h.Node] {
				continue
			}
			seen[h.Node] = true
			assessed = true
			if c.Verdict == SPOF {
				fl.SPOFs = append(fl.SPOFs, c.ID)
			}
		}
		if assessed {
			rep.FlowsAssessed++
		}
		if len(fl.SPOFs) > 0 {
			rep.Flows = append(rep.Flows, fl)
		}
	}
	sort.SliceStable(rep.Flows, func(i, j int) bool { return len(rep.Flows[i].SPOFs) > len(rep.Flows[j].SPOFs) })
	return rep
}

// ecsService judges a service by the zones its running tasks are in, else by its subnets.
func ecsService(x *resIndex, n *graph.Node, row *ResilienceRow) {
	desired, ok := intProp(n, "desired")
	if !ok {
		row.set(NoData, "no-az", 0)
		return
	}
	var taskAZ []string
	for _, t := range x.children(n.ID, "ecs:task") {
		if st := asString(t.Props["status"]); st == "" || st == "RUNNING" {
			taskAZ = append(taskAZ, asString(t.Props["az"]))
		}
	}
	taskAZ = distinctSorted(taskAZ)
	subnetAZ, unresolved := x.subnetAZs(n.ID)
	row.AZs, row.AZBasis = taskAZ, "placement"
	if len(taskAZ) == 0 {
		row.AZs, row.AZBasis = subnetAZ, "subnets"
	}
	switch {
	case desired == 0:
		row.set(NoData, "scale-none", 0)
	case desired == 1:
		row.set(SPOF, "scale-one", 1)
	case len(taskAZ) >= 2:
		row.set(Redundant, "scale-spread", len(taskAZ))
	case len(taskAZ) == 1:
		row.set(SPOF, "scale-one-az", 1)
	case len(subnetAZ) >= 2:
		row.set(Redundant, "subnets-spread", len(subnetAZ))
	case unresolved:
		row.set(NoData, "no-az", 0)
	case len(subnetAZ) == 1:
		row.set(SPOF, "subnets-one", 1)
	default:
		row.AZBasis = ""
		row.set(NoData, "no-subnets", 0)
	}
}

// asGroup judges an Auto Scaling group by the zones of its instances, else by its subnets.
func asGroup(x *resIndex, n *graph.Node, row *ResilienceRow) {
	desired, ok := intProp(n, "desired")
	if !ok {
		row.set(NoData, "no-az", 0)
		return
	}
	var instAZ []string
	instances := x.children(n.ID, "ec2:instance")
	for _, in := range instances {
		a, _ := x.subnetAZs(in.ID)
		instAZ = append(instAZ, a...)
	}
	instAZ = distinctSorted(instAZ)
	subnetAZ, unresolved := x.subnetAZs(n.ID)
	row.AZs, row.AZBasis = instAZ, "placement"
	if len(instAZ) == 0 {
		row.AZs, row.AZBasis = subnetAZ, "subnets"
	}
	switch {
	case desired == 0:
		row.set(NoData, "scale-none", 0)
	case desired == 1:
		row.set(SPOF, "scale-one", 1)
	case len(instAZ) >= 2:
		row.set(Redundant, "scale-spread", len(instAZ))
	case len(instAZ) == 1:
		row.set(SPOF, "scale-one-az", 1)
	case len(subnetAZ) >= 2:
		row.set(Redundant, "subnets-spread", len(subnetAZ))
	case unresolved:
		row.set(NoData, "no-az", 0)
	case len(subnetAZ) == 1:
		row.set(SPOF, "subnets-one", 1)
	default:
		row.AZBasis = ""
		row.set(NoData, "no-subnets", 0)
	}
}
