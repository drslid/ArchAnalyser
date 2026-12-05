package analyze

import (
	"math"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Sources of a resource in the infrastructure-as-code coverage. "none" is the absence of a marker:
// it does not prove that a resource was made by hand (Terraform without default tags leaves no
// trace), and "unknown" means the tags of the resource were not read.
const (
	IacCloudFormation = "cloudformation"
	IacCDK            = "cdk"
	IacTerraform      = "terraform"
	IacPulumi         = "pulumi"
	IacServerless     = "serverless" // Serverless Framework, SAM, SST
	IacOther          = "other"
	IacDeclaredManual = "declared-manual" // a tag says it is managed by hand
	IacNone           = "none"
	IacUnknown        = "unknown"
)

// iacSources lists the sources in display order.
var iacSources = []string{IacCloudFormation, IacCDK, IacTerraform, IacPulumi, IacServerless, IacOther, IacDeclaredManual, IacNone, IacUnknown}

// IacRow is one resource of the coverage.
type IacRow struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Region  string `json:"region,omitempty"`
	Program string `json:"program,omitempty"`
	Env     string `json:"env,omitempty"`
	Source  string `json:"source"`
	Stack   string `json:"stack,omitempty"`  // CloudFormation stack name, when known
	Marker  string `json:"marker,omitempty"` // the tag (key=value) that tells the source
}

// IacCount is the number of resources of one source and its share of the resources whose tags were read.
type IacCount struct {
	Source  string  `json:"source"`
	Count   int     `json:"count"`
	Percent float64 `json:"percent"`
}

// IacGroup summarises the resources of one program or one environment (Key "": unclassified).
type IacGroup struct {
	Key     string  `json:"key"`
	Total   int     `json:"total"`   // resources whose tags were read
	IaC     int     `json:"iac"`     // with an IaC marker
	Manual  int     `json:"manual"`  // tagged as managed by hand
	None    int     `json:"none"`    // without marker
	Unknown int     `json:"unknown"` // tags not read
	Percent float64 `json:"percent"` // IaC among Total
}

// IacReport is the infrastructure-as-code coverage of a scope.
type IacReport struct {
	TagsRead  bool       `json:"tagsRead"`
	Total     int        `json:"total"`   // resources evaluated whose tags were read
	Unknown   int        `json:"unknown"` // resources evaluated whose tags were not read
	Sources   []IacCount `json:"sources"`
	Programs  []IacGroup `json:"programs"`
	Envs      []IacGroup `json:"envs"`
	Resources []IacRow   `json:"resources"`
}

// iacTypes are the resource types that can carry tags, are collected with them and can be created
// by an IaC tool. Sub-resources (listeners, rules, tasks, network interfaces) and the types that
// have no tags are left out: counting them as "no marker" would be wrong.
var iacTypes = map[string]bool{
	"acm:certificate": true, "apigateway:rest-api": true, "apigateway:http-api": true, "autoscaling:group": true,
	"cloudfront:distribution": true, "cloudtrail:trail": true, "cloudwatch:alarm": true, "cognito-idp:userpool": true,
	"dynamodb:table": true, "ec2:elastic-ip": true, "ec2:instance": true, "ec2:internet-gateway": true, "ec2:nat-gateway": true,
	"ec2:network-acl": true, "ec2:route-table": true, "ec2:security-group": true, "ec2:subnet": true, "ec2:vpc": true,
	"ec2:vpc-endpoint": true, "ec2:vpc-peering": true, "ecr:repository": true, "ecs:cluster": true, "ecs:service": true,
	"ecs:task-definition": true, "efs:file-system": true, "eks:cluster": true, "elasticache:cluster": true,
	"elb:load-balancer": true, "elbv2:load-balancer": true, "elbv2:target-group": true, "events:rule": true, "iam:role": true,
	"kms:key": true, "lambda:function": true, "logs:log-group": true, "rds:cluster": true, "rds:instance": true,
	"route53:hosted-zone": true, "s3:bucket": true, "secretsmanager:secret": true, "sns:topic": true, "sqs:queue": true,
	"ssm:parameter": true, "wafv2:web-acl": true,
}

// iacOwnTags are the types, besides the ones of ownTags, whose collectors read the tags themselves
// (EC2 and IAM APIs return them), so they are known without the tagging API.
var iacOwnTags = map[string]bool{
	"ec2:elastic-ip": true, "ec2:internet-gateway": true, "ec2:nat-gateway": true, "ec2:network-acl": true,
	"ec2:route-table": true, "ec2:security-group": true, "ec2:subnet": true, "ec2:vpc": true, "ec2:vpc-endpoint": true,
	"ec2:vpc-peering": true, "autoscaling:group": true, "efs:file-system": true, "iam:role": true,
}

// iacManaged are the tag keys (lower case, without - _ . and spaces) whose value names the tool
// that manages the resource; true: the key is specific enough for a "by hand" value to count
// (CreatedBy usually holds a person, so only a tool name is read from it).
var iacManaged = map[string]bool{
	"managedby": true, "managedwith": true, "provisioner": true, "provisionedby": true, "iac": true, "iactool": true,
	"createdby": false, "createdwith": false, "deployedby": false, "deployedwith": false, "builtby": false,
}

// iacOtherTools are the other tools a "managed by" value can name.
var iacOtherTools = []string{"ansible", "crossplane", "helm", "argocd", "flux", "eksctl", "copilot", "amplify", "chef", "puppet", "salt"}

// iacByHand are the values of those keys that say a resource is managed by hand.
var iacByHand = map[string]bool{"manual": true, "manually": true, "console": true, "awsconsole": true, "clickops": true, "hand": true, "none": true}

// iacExcluded tells whether a resource cannot be owned by an IaC tool: created by AWS or by one of
// its services (default VPC and what it holds, service-linked roles, AWS-managed keys, service log
// groups, auto-scaling alarms…), or not collected (another account).
func iacExcluded(n *graph.Node, defaultVPC map[string]bool, inDefaultVPC map[string]bool) bool {
	if !iacTypes[n.Type] || !strings.HasPrefix(n.ID, "arn:") {
		return true
	}
	if b, _ := n.Props["stub"].(bool); b {
		return true
	}
	if b, _ := n.Props["external"].(bool); b {
		return true
	}
	if inDefaultVPC[n.ID] {
		return true
	}
	if v, _ := n.Props["vpcId"].(string); v != "" && defaultVPC[v] {
		return true
	}
	switch n.Type {
	case "ec2:vpc":
		d, _ := n.Props["default"].(bool)
		return d
	case "ec2:network-acl":
		d, _ := n.Props["default"].(bool)
		return d
	case "ec2:security-group":
		return n.Name == "default"
	case "ec2:route-table":
		m, _ := n.Props["main"].(bool)
		return m
	case "iam:role":
		// a role that could not be read has no path: its tags are not known
		path, ok := n.Props["path"].(string)
		return !ok || strings.HasPrefix(path, "/aws-service-role/") || strings.HasPrefix(path, "/aws-reserved/") ||
			strings.HasPrefix(n.Name, "AWSServiceRoleFor") || strings.HasPrefix(n.Name, "AWSReservedSSO_")
	case "kms:key":
		m, _ := n.Props["manager"].(string)
		return m == "AWS"
	case "logs:log-group", "ssm:parameter":
		return strings.HasPrefix(n.Name, "/aws/")
	case "cloudwatch:alarm":
		return strings.HasPrefix(n.Name, "TargetTracking-")
	case "events:rule":
		return strings.HasPrefix(n.Name, "AutoScalingManagedRule") || strings.HasPrefix(n.Name, "DO-NOT-DELETE-")
	}
	return false
}

func normKey(k string) string {
	return strings.NewReplacer("-", "", "_", "", ".", "", " ", "").Replace(strings.ToLower(k))
}

// stackFromID returns the stack name of a CloudFormation stack ARN.
func stackFromID(id string) string {
	_, rest, ok := strings.Cut(id, ":stack/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// toolOfValue maps the value of a "managed by" tag to a source; "" when the value names no tool
// (a team, a person, a pipeline): it is not evidence.
func toolOfValue(v string) string {
	l := strings.ToLower(strings.TrimSpace(v))
	nl := normKey(l)
	switch {
	case iacByHand[nl]:
		return IacDeclaredManual
	case strings.Contains(l, "terraform") || strings.Contains(l, "terragrunt") || strings.Contains(l, "opentofu") || nl == "tofu" || nl == "tf":
		return IacTerraform
	case strings.Contains(l, "pulumi"):
		return IacPulumi
	case strings.Contains(l, "cdk"):
		return IacCDK
	case strings.Contains(l, "cloudformation") || nl == "cfn":
		return IacCloudFormation
	case nl == "sam" || strings.Contains(l, "serverless") || nl == "sst":
		return IacServerless
	}
	for _, t := range iacOtherTools {
		if strings.Contains(l, t) {
			return IacOther
		}
	}
	return ""
}

// iacRank orders the sources when a resource carries several markers: the ones AWS itself writes
// (CloudFormation stack tags) come first, then the declared tools, then the hand-managed claim.
var iacRank = map[string]int{IacCDK: 0, IacServerless: 1, IacCloudFormation: 2, IacPulumi: 3, IacTerraform: 4, IacOther: 5, IacDeclaredManual: 6}

// DetectIaC reads the tags of a resource for evidence of the tool that created it. It returns the
// source ("" when no tag tells), the CloudFormation stack name when known and the tag that decided.
func DetectIaC(tags map[string]string) (source, stack, marker string) {
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	best := ""
	consider := func(src, k string) {
		if src == "" {
			return
		}
		if best == "" || iacRank[src] < iacRank[best] {
			best, marker = src, k+"="+tags[k]
			if tags[k] == "" {
				marker = k
			}
		}
	}
	for _, k := range keys {
		l := strings.ToLower(k)
		switch {
		case l == "aws:cloudformation:stack-name":
			stack = tags[k]
			consider(IacCloudFormation, k)
		case l == "aws:cloudformation:stack-id":
			if stack == "" {
				stack = stackFromID(tags[k])
			}
			consider(IacCloudFormation, k)
		case strings.HasPrefix(l, "aws:cdk:") || strings.HasPrefix(l, "aws-cdk:"):
			consider(IacCDK, k)
		case l == "lambda:createdby" && strings.EqualFold(tags[k], "sam"), strings.HasPrefix(l, "aws:serverlessrepo:"),
			strings.HasPrefix(l, "sst:"), strings.HasPrefix(l, "serverless:"):
			consider(IacServerless, k)
		case strings.HasPrefix(l, "pulumi:") || strings.HasPrefix(l, "pulumi_"):
			consider(IacPulumi, k)
		case strings.Contains(l, "terraform") || strings.Contains(l, "terragrunt") || strings.Contains(l, "opentofu"):
			consider(IacTerraform, k) // "Terraform: true", "terraform:module", "terragrunt_path"
		case strings.HasPrefix(l, "aws:servicecatalog:"), strings.HasPrefix(l, "alpha.eksctl.io/"), l == "copilot-application":
			consider(IacOther, k)
		default:
			if strong, ok := iacManaged[normKey(k)]; ok {
				src := toolOfValue(tags[k])
				if src != IacDeclaredManual || strong {
					consider(src, k)
				}
			}
		}
	}
	return best, stack, marker
}

func percent(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return math.Round(float64(n)*1000/float64(of)) / 10
}

// IaC reports, for the resources of a scope that can carry tags, which ones show evidence of an
// infrastructure-as-code tool in their tags. Only resources whose tags were read count: when the
// tags of a region were not read, its resources are "unknown", never "no marker".
func IaC(s *graph.Scan, scope map[string]bool) *IacReport {
	r := &IacReport{Sources: []IacCount{}, Programs: []IacGroup{}, Envs: []IacGroup{}, Resources: []IacRow{}}
	tagRegions := map[string]bool{}
	for _, reg := range s.TagRegions {
		tagRegions[reg] = true
	}
	r.TagsRead = len(tagRegions) > 0

	defaultVPC := map[string]bool{} // vpc ids
	defaultVPCNode := map[string]bool{}
	for _, n := range s.Nodes {
		if d, _ := n.Props["default"].(bool); d && n.Type == "ec2:vpc" {
			defaultVPCNode[n.ID] = true
			if id, _ := n.Props["vpcId"].(string); id != "" {
				defaultVPC[id] = true
			}
		}
	}
	inDefaultVPC := map[string]bool{}
	for _, e := range s.Edges {
		if e.Kind == graph.Contains && defaultVPCNode[e.From] {
			inDefaultVPC[e.To] = true
		}
	}

	counts := map[string]int{}
	progs, envs := map[string]*IacGroup{}, map[string]*IacGroup{}
	group := func(m map[string]*IacGroup, key string) *IacGroup {
		g := m[key]
		if g == nil {
			g = &IacGroup{Key: key}
			m[key] = g
		}
		return g
	}
	for _, n := range s.Nodes {
		if scope != nil && !scope[n.ID] || iacExcluded(n, defaultVPC, inDefaultVPC) {
			continue
		}
		row := IacRow{ID: n.ID, Type: n.Type, Name: n.Name, Region: n.Region, Program: n.Program, Env: n.Env}
		gp, ge := group(progs, n.Program), group(envs, n.Env)
		if !TagsKnown(n, tagRegions) && !iacOwnTags[n.Type] {
			row.Source = IacUnknown
			r.Unknown++
			gp.Unknown++
			ge.Unknown++
		} else {
			src, stack, marker := DetectIaC(n.Tags)
			if src == "" {
				src = IacNone
			}
			row.Source, row.Stack, row.Marker = src, stack, marker
			r.Total++
			for _, g := range []*IacGroup{gp, ge} {
				g.Total++
				switch src {
				case IacNone:
					g.None++
				case IacDeclaredManual:
					g.Manual++
				default:
					g.IaC++
				}
			}
		}
		counts[row.Source]++
		r.Resources = append(r.Resources, row)
	}
	for _, src := range iacSources {
		c := IacCount{Source: src, Count: counts[src]}
		if src != IacUnknown {
			c.Percent = percent(c.Count, r.Total)
		}
		r.Sources = append(r.Sources, c)
	}
	flush := func(m map[string]*IacGroup) []IacGroup {
		out := []IacGroup{}
		for _, g := range m {
			g.Percent = percent(g.IaC, g.Total)
			out = append(out, *g)
		}
		sort.Slice(out, func(i, j int) bool {
			a, b := out[i], out[j]
			if (a.Key == "") != (b.Key == "") {
				return b.Key == ""
			}
			return a.Total+a.Unknown > b.Total+b.Unknown || a.Total+a.Unknown == b.Total+b.Unknown && a.Key < b.Key
		})
		return out
	}
	r.Programs, r.Envs = flush(progs), flush(envs)
	sort.Slice(r.Resources, func(i, j int) bool {
		a, b := r.Resources[i], r.Resources[j]
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return r
}
