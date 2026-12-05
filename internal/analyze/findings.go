package analyze

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"archanalyser/internal/collect"
	"archanalyser/internal/graph"
)

// Findings runs the automatic checks.
func Findings(nodes []*graph.Node, edges []graph.Edge, now time.Time) []graph.Finding {
	byID := map[string]*graph.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	out := map[string][]graph.Edge{}
	in := map[string][]graph.Edge{}
	for _, e := range edges {
		out[e.From] = append(out[e.From], e)
		in[e.To] = append(in[e.To], e)
	}
	var fs []graph.Finding
	add := func(check, sev, res, detail string, related ...string) {
		fs = append(fs, graph.Finding{Check: check, Severity: sev, Resource: res, Detail: detail, Related: related})
	}
	users := func(sg string) []string {
		var u []string
		for _, e := range in[sg] {
			if e.Kind == graph.HasSG {
				u = append(u, e.From)
			}
		}
		return u
	}

	for _, n := range nodes {
		p := n.Props
		switch n.Type {
		case "ec2:security-group":
			if b, _ := p["external"].(bool); b {
				continue
			}
			u := users(n.ID)
			referenced := false
			for _, e := range out[n.ID] {
				if e.Kind == graph.Allows {
					referenced = true
				}
			}
			for _, e := range in[n.ID] {
				if e.Kind == graph.Allows && e.From == collect.InternetID {
					sev := "high"
					web := e.Label == "tcp/443" || e.Label == "tcp/80"
					if web {
						sev = "medium"
						for _, r := range u {
							if t := byID[r]; t != nil && strings.HasSuffix(t.Type, "load-balancer") {
								sev = "info"
							}
						}
					}
					if len(u) == 0 {
						sev = "low"
					}
					add("open-to-internet", sev, n.ID, fmt.Sprintf("%s open to 0.0.0.0/0 or ::/0, used by %d resource(s)", e.Label, len(u)), u...)
				}
			}
			if len(u) == 0 && !referenced && asString(p["groupId"]) != "" && n.Name != "default" {
				add("unused-security-group", "low", n.ID, "Security group attached to nothing and referenced by no rule")
			}
		case "elbv2:target-group":
			reg, _ := toInt(p["registered"])
			healthy, _ := toInt(p["healthy"])
			lbs, _ := toInt(p["loadBalancers"])
			switch {
			case lbs == 0:
				add("orphan-target-group", "low", n.ID, "Target group not used by any load balancer")
			case reg == 0:
				add("empty-target-group", "medium", n.ID, "Target group has no registered target")
			case healthy == 0:
				add("unhealthy-target-group", "high", n.ID, fmt.Sprintf("0 healthy target out of %d", reg))
			}
		case "cloudfront:distribution":
			if asString(p["webAcl"]) == "" {
				add("no-waf", "medium", n.ID, "CloudFront distribution without WAF")
			}
		case "elbv2:load-balancer":
			if p["scheme"] != "internet-facing" || p["lbType"] != "application" {
				continue
			}
			protected := false
			for _, e := range out[n.ID] {
				if e.Kind == graph.ProtectBy {
					protected = true
				}
			}
			if !protected {
				add("no-waf", "medium", n.ID, "Internet-facing ALB without WAF")
			}
		case "acm:certificate":
			na := asString(p["notAfter"])
			inUse := len(strSlice(p["inUseBy"])) > 0
			if t, err := time.Parse(time.RFC3339, na); err == nil {
				days := int(t.Sub(now).Hours() / 24)
				switch {
				case days < 0 && inUse:
					add("certificate-expired", "high", n.ID, fmt.Sprintf("Expired %d day(s) ago and still in use", -days))
				case days >= 0 && days <= 30 && inUse && asString(p["renewalEligibility"]) != "ELIGIBLE":
					add("certificate-expiring", "high", n.ID, fmt.Sprintf("Expires in %d day(s), not eligible for automatic renewal", days))
				case days >= 0 && days <= 30 && inUse:
					add("certificate-expiring", "low", n.ID, fmt.Sprintf("Expires in %d day(s) (automatic renewal expected)", days))
				case days > 30 && days <= 90 && inUse && asString(p["certType"]) == "IMPORTED":
					add("certificate-expiring", "medium", n.ID, fmt.Sprintf("Imported certificate expires in %d day(s): renew it manually", days))
				}
			}
			if !inUse && asString(p["status"]) == "ISSUED" {
				add("unused-certificate", "info", n.ID, "Certificate not used by any resource")
			}
		case "ecs:service":
			d, _ := toInt(p["desired"])
			r, _ := toInt(p["running"])
			if d != r {
				add("ecs-service-degraded", "medium", n.ID, fmt.Sprintf("%d running task(s) for %d desired", r, d))
			}
		case "rds:instance":
			if b, _ := p["public"].(bool); b {
				add("database-public", "high", n.ID, "Database publicly accessible")
			}
			if b, _ := p["encrypted"].(bool); !b {
				add("database-unencrypted", "medium", n.ID, "Storage not encrypted")
			}
			if r, _ := toInt(p["backupRetention"]); r == 0 && asString(p["engine"]) != "" && !strings.HasPrefix(asString(p["engine"]), "aurora") {
				add("database-no-backup", "medium", n.ID, "Automated backups disabled")
			}
		case "s3:bucket":
			if b, _ := p["public"].(bool); b {
				add("bucket-public", "high", n.ID, "Bucket policy makes it public")
			}
			if b, ok := p["publicAccessBlocked"].(bool); ok && !b {
				add("bucket-public-access-not-blocked", "medium", n.ID, "Block Public Access is not fully enabled")
			}
		case "ec2:elastic-ip":
			if b, _ := p["associated"].(bool); !b {
				add("unused-elastic-ip", "low", n.ID, "Elastic IP not associated (billed)")
			}
		case "logs:log-group":
			if d, ok := toInt(p["retentionDays"]); ok && d == 0 {
				add("log-retention-infinite", "low", n.ID, "Logs kept forever (no retention)")
			}
		case "kms:key":
			if rot, ok := p["rotation"].(bool); ok && !rot {
				add("kms-rotation-disabled", "low", n.ID, "Automatic rotation disabled on a customer key")
			}
		case "lambda:function":
			if asString(p["urlAuth"]) == "NONE" {
				add("function-url-public", "medium", n.ID, "Function URL without authentication")
			}
		}
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	sort.SliceStable(fs, func(i, j int) bool {
		if rank[fs[i].Severity] != rank[fs[j].Severity] {
			return rank[fs[i].Severity] < rank[fs[j].Severity]
		}
		return fs[i].Check < fs[j].Check
	})
	return fs
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int32:
		return int(x), true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}
