package export

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/tables"
	"archanalyser/internal/view"
)

// Short product names (AWS names are not translated).
var typeNames = map[string]string{
	"net:internet": "Internet", "net:host": "DNS name", "net:cidr": "CIDR", "net:ip": "IP", "aws:service": "AWS service",
	"cloudfront:distribution": "CloudFront", "cloudfront:function": "CloudFront Function", "apigateway:rest-api": "API Gateway",
	"apigateway:http-api": "API Gateway HTTP", "elb:load-balancer": "Classic LB", "elbv2:load-balancer": "Load balancer",
	"elbv2:listener": "Listener", "elbv2:rule": "Listener rule", "elbv2:target-group": "Target group", "ecs:cluster": "ECS cluster",
	"ecs:service": "ECS service", "ecs:task": "ECS task", "ecs:task-definition": "Task definition", "ecr:repository": "ECR repository",
	"eks:cluster": "EKS cluster", "lambda:function": "Lambda", "ec2:instance": "EC2 instance", "autoscaling:group": "Auto Scaling group",
	"rds:instance": "RDS", "rds:cluster": "Aurora", "dynamodb:table": "DynamoDB", "s3:bucket": "S3 bucket", "elasticache:cluster": "ElastiCache",
	"efs:file-system": "EFS", "sqs:queue": "SQS queue", "sns:topic": "SNS topic", "events:rule": "EventBridge rule", "ec2:vpc": "VPC",
	"ec2:nat-gateway": "NAT gateway", "ec2:internet-gateway": "Internet gateway", "ec2:vpc-endpoint": "VPC endpoint",
	"ec2:vpc-peering": "VPC peering", "ec2:transit-gateway-attachment": "Transit gateway", "ec2:security-group": "Security group",
	"ec2:prefix-list": "Prefix list", "wafv2:web-acl": "WAF", "acm:certificate": "Certificate", "kms:key": "KMS key",
	"secretsmanager:secret": "Secret", "ssm:parameter": "SSM parameter", "iam:role": "IAM role", "cognito-idp:userpool": "Cognito",
	"logs:log-group": "Log group", "cloudwatch:alarm": "Alarm", "route53:hosted-zone": "Hosted zone",
}

// TypeName is the short product name of a resource type.
func TypeName(t string) string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return t
}

// maxMermaid keeps the Markdown diagram readable; larger views are left to draw.io.
const maxMermaid = 150

// Markdown writes a document readable in GitLab, GitHub or Confluence: summary, Mermaid diagram and tables.
func Markdown(w io.Writer, s *graph.Scan, scope map[string]bool, v *view.View, m Meta) error {
	lang := m.Lang
	sum := summarize(Subset(s, scope), m)
	var b strings.Builder
	title := m.Project
	if title == "" {
		title = "ArchAnalyser"
	}
	fmt.Fprintf(&b, "# %s\n\n> %s\n\n", mdText(title), i18n.T(lang, "x.readOnly"))
	fmt.Fprintf(&b, "| | |\n|---|---|\n")
	findings := []string{}
	for _, sev := range []string{"high", "medium", "low", "info"} {
		if n := sum.Findings[sev]; n > 0 {
			findings = append(findings, fmt.Sprintf("%d %s", n, i18n.T(lang, "sev."+sev)))
		}
	}
	for _, row := range [][2]string{
		{i18n.T(lang, "x.scope"), m.scope()},
		{i18n.T(lang, "x.account"), sum.Account},
		{i18n.T(lang, "x.regions"), sum.Regions},
		{i18n.T(lang, "x.scanDate"), sum.ScanDate},
		{i18n.T(lang, "x.resources"), fmt.Sprint(sum.Resources)},
		{i18n.T(lang, "x.flows"), fmt.Sprint(sum.Flows)},
		{i18n.T(lang, "x.findings"), strings.Join(findings, ", ")},
		{i18n.T(lang, "x.missing"), fmt.Sprint(sum.Missing)},
	} {
		fmt.Fprintf(&b, "| %s | %s |\n", mdCell(row[0]), mdCell(row[1]))
	}
	if v != nil && len(v.Nodes) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n", i18n.T(lang, "x.diagram"))
		if len(v.Nodes) > maxMermaid {
			fmt.Fprintf(&b, "%s\n", i18n.T(lang, "x.mermaidTooBig"))
		} else {
			fmt.Fprintf(&b, "```mermaid\n%s```\n", Mermaid(v, lang))
		}
	}
	for _, name := range docTables {
		t := narrow(tables.Build(s, name, lang, scope))
		if len(t.Rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n\n", mdText(t.Title))
		var head, line []string
		for _, c := range t.Columns {
			head = append(head, mdCell(c.Label))
			line = append(line, "---")
		}
		fmt.Fprintf(&b, "| %s |\n| %s |\n", strings.Join(head, " | "), strings.Join(line, " | "))
		for i, r := range t.Rows {
			if i == 500 {
				fmt.Fprintf(&b, "\n%s\n", i18n.T(lang, "x.more", "n", fmt.Sprint(len(t.Rows)-500)))
				break
			}
			var cells []string
			for _, c := range t.Columns {
				v := r[c.Key]
				if c.Kind == "severity" {
					v = i18n.T(lang, "sev."+v)
				}
				if c.Kind == "code" && v != "" && !strings.Contains(v, "\n") && !strings.Contains(v, "`") {
					v = "`" + v + "`"
					cells = append(cells, strings.ReplaceAll(v, "|", `\|`))
					continue
				}
				cells = append(cells, mdCell(v))
			}
			fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | "))
		}
	}
	fmt.Fprintf(&b, "\n---\n\n%s\n", sum.Generated)
	_, err := io.WriteString(w, b.String())
	return err
}

func mdCell(s string) string {
	s = strings.NewReplacer("|", `\|`, "\r", "", "<", "&lt;", ">", "&gt;").Replace(strings.TrimSpace(s))
	return strings.ReplaceAll(s, "\n", "<br>")
}

func mdText(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "\n", " ").Replace(s)
}

// Mermaid draws a view as a left-to-right flowchart, with its containers as subgraphs.
func Mermaid(v *view.View, lang string) string {
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	ids := map[string]string{}
	for i, n := range v.Nodes {
		ids[n.ID] = fmt.Sprintf("n%d", i)
	}
	gids := map[string]string{}
	for i, g := range v.Groups {
		gids[g.ID] = fmt.Sprintf("g%d", i)
	}
	children := map[string][]string{}
	nodesIn := map[string][]view.Node{}
	for _, g := range v.Groups {
		parent := ""
		if _, ok := gids[g.Parent]; ok {
			parent = g.Parent
		}
		children[parent] = append(children[parent], g.ID)
	}
	for _, n := range v.Nodes {
		parent := ""
		if _, ok := gids[n.Parent]; ok {
			parent = n.Parent
		}
		nodesIn[parent] = append(nodesIn[parent], n)
	}
	byGroup := map[string]view.Group{}
	for _, g := range v.Groups {
		byGroup[g.ID] = g
	}
	var write func(parent, indent string)
	write = func(parent, indent string) {
		kids := children[parent]
		sort.Strings(kids)
		for _, gid := range kids {
			g := byGroup[gid]
			label := groupLabel(g, lang)
			if g.Sub != "" {
				label += " " + g.Sub
			}
			fmt.Fprintf(&b, "%ssubgraph %s[\"%s\"]\n", indent, gids[gid], mmText(label))
			write(gid, indent+"  ")
			fmt.Fprintf(&b, "%send\n", indent)
		}
		for _, n := range nodesIn[parent] {
			sub := TypeName(n.Type)
			if n.Sub != "" {
				sub += " · " + n.Sub
			}
			fmt.Fprintf(&b, "%s%s[\"%s<br/><small>%s</small>\"]\n", indent, ids[n.ID], mmText(n.Name), mmText(sub))
		}
	}
	write("", "  ")
	arrows := map[string]string{"traffic": "-->", "network": "-.->", "access": "-.->", "event": "==>", "config": "-.-", "structure": "---"}
	for _, e := range v.Edges {
		if e.Class == "structure" || ids[e.Source] == "" || ids[e.Target] == "" || e.Source == e.Target {
			continue
		}
		arrow := arrows[e.Class]
		if arrow == "" {
			arrow = "-->"
		}
		if e.Label != "" {
			label := e.Label
			if len(label) > 40 {
				label = label[:37] + "..."
			}
			fmt.Fprintf(&b, "  %s %s|\"%s\"| %s\n", ids[e.Source], arrow, mmText(label), ids[e.Target])
		} else {
			fmt.Fprintf(&b, "  %s %s %s\n", ids[e.Source], arrow, ids[e.Target])
		}
	}
	colors := map[string]string{"region": "fill:none,stroke:#00A4A6,stroke-dasharray:5 5", "vpc": "fill:none,stroke:#8C4FFF",
		"subnet-public": "fill:#F2F6E8,stroke:#7AA116", "subnet-private": "fill:#E6F6F7,stroke:#00A4A6", "edge": "fill:none,stroke:#7D8998",
		"global": "fill:none,stroke:#7D8998", "external": "fill:none,stroke:#7D8998,stroke-dasharray:5 5"}
	for _, g := range v.Groups {
		if c, ok := colors[g.Type]; ok {
			fmt.Fprintf(&b, "  style %s %s\n", gids[g.ID], c)
		}
	}
	return b.String()
}

func groupLabel(g view.Group, lang string) string {
	switch g.Type {
	case "external":
		return "Internet"
	case "edge":
		return "Edge"
	case "global":
		return "Global"
	case "subnet-public":
		return "Public subnets"
	case "subnet-private":
		return "Private subnets"
	}
	return g.Name
}

// mmText escapes a Mermaid label (quotes and markup are entities).
func mmText(s string) string {
	return strings.NewReplacer(`"`, "#quot;", "<", "#lt;", ">", "#gt;", "|", "#124;", "\n", " ", "`", "'").Replace(s)
}
