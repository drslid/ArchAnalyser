package collect

import (
	"context"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/acm"
	acmt "github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	cft "github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/wafv2"
	waft "github.com/aws/aws-sdk-go-v2/service/wafv2/types"

	"archanalyser/internal/graph"
)

// HostID is the placeholder node for a DNS host name, resolved to a resource in analyze.
func HostID(host string) string {
	return "host:" + strings.TrimSuffix(strings.ToLower(UnescapeDNS(host)), ".")
}

func (c *Ctx) host(name string) string {
	id := HostID(name)
	c.G.Add(&graph.Node{ID: id, Type: "net:host", Name: strings.TrimSuffix(strings.ToLower(UnescapeDNS(name)), ".")})
	return id
}

// UnescapeDNS decodes the \ddd octal escapes Route 53 writes in record names ("\052" is "*").
func UnescapeDNS(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	oct := func(b byte) bool { return b >= '0' && b <= '7' }
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) && s[i+1] >= '0' && s[i+1] <= '3' && oct(s[i+2]) && oct(s[i+3]) {
			b.WriteByte((s[i+1]-'0')*64 + (s[i+2]-'0')*8 + (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func collectCloudFront(ctx context.Context, c *Ctx, region string) {
	cli := cloudfront.NewFromConfig(c.Cfg(region))
	for p := cloudfront.NewListDistributionsPaginator(cli, &cloudfront.ListDistributionsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListDistributions", region) || out.DistributionList == nil {
			return
		}
		for _, d := range out.DistributionList.Items {
			id := aws.ToString(d.ARN)
			var aliases []string
			if d.Aliases != nil {
				aliases = d.Aliases.Items
			}
			origins := map[string]map[string]any{}
			if d.Origins != nil {
				for _, o := range d.Origins.Items {
					kind := "custom"
					policy := ""
					if o.S3OriginConfig != nil {
						kind = "s3"
					}
					if o.CustomOriginConfig != nil {
						policy = string(o.CustomOriginConfig.OriginProtocolPolicy)
					}
					origins[aws.ToString(o.Id)] = map[string]any{
						"id": aws.ToString(o.Id), "domain": strings.ToLower(aws.ToString(o.DomainName)), "path": aws.ToString(o.OriginPath),
						"kind": kind, "protocolPolicy": policy, "oac": aws.ToString(o.OriginAccessControlId) != "",
					}
				}
			}
			// Which path patterns go to which origin.
			paths := map[string][]string{}
			var behaviors []map[string]string
			addBehavior := func(path, origin, viewer string) {
				paths[origin] = append(paths[origin], path)
				behaviors = append(behaviors, map[string]string{"path": path, "origin": origin, "viewer": viewer})
			}
			if b := d.DefaultCacheBehavior; b != nil {
				addBehavior("*", aws.ToString(b.TargetOriginId), string(b.ViewerProtocolPolicy))
				linkEdgeFunctions(c, id, b.FunctionAssociations, b.LambdaFunctionAssociations)
			}
			if d.CacheBehaviors != nil {
				for _, b := range d.CacheBehaviors.Items {
					addBehavior(aws.ToString(b.PathPattern), aws.ToString(b.TargetOriginId), string(b.ViewerProtocolPolicy))
					linkEdgeFunctions(c, id, b.FunctionAssociations, b.LambdaFunctionAssociations)
				}
			}
			var originList []map[string]any
			for oid, o := range origins {
				originList = append(originList, o)
				c.G.Link(id, c.host(o["domain"].(string)), graph.RoutesTo, strings.Join(paths[oid], " "), map[string]any{"origin": oid})
			}
			props := map[string]any{
				"domain": aws.ToString(d.DomainName), "aliases": aliases, "enabled": aws.ToBool(d.Enabled), "status": aws.ToString(d.Status),
				"priceClass": string(d.PriceClass), "origins": originList, "behaviors": behaviors, "comment": aws.ToString(d.Comment),
				"webAcl": aws.ToString(d.WebACLId),
			}
			if vc := d.ViewerCertificate; vc != nil {
				props["minTls"] = string(vc.MinimumProtocolVersion)
				if a := aws.ToString(vc.ACMCertificateArn); a != "" {
					c.G.Link(id, a, graph.UsesCert, "", nil)
				}
			}
			name := aws.ToString(d.Id)
			if len(aliases) > 0 {
				name = aliases[0]
			}
			c.node(id, "cloudfront:distribution", name, "", nil, props)
			if w := aws.ToString(d.WebACLId); w != "" {
				c.G.Link(id, w, graph.ProtectBy, "", nil)
			}
			c.G.Link(c.host(aws.ToString(d.DomainName)), id, graph.Alias, "", nil)
			for _, a := range aliases {
				c.G.Link(c.host(a), id, graph.Alias, "", nil)
			}
		}
	}
}

func linkEdgeFunctions(c *Ctx, dist string, fa *cft.FunctionAssociations, la *cft.LambdaFunctionAssociations) {
	if fa != nil {
		for _, f := range fa.Items {
			arn := aws.ToString(f.FunctionARN)
			c.G.Add(&graph.Node{ID: arn, Type: "cloudfront:function", Name: lastPart(arn, "/"), Account: c.Account})
			c.G.Link(dist, arn, graph.Triggers, string(f.EventType), nil)
		}
	}
	if la != nil {
		for _, l := range la.Items {
			arn := aws.ToString(l.LambdaFunctionARN)
			if parts := strings.Split(arn, ":"); len(parts) > 7 {
				arn = strings.Join(parts[:7], ":") // drop the version suffix
			}
			c.G.Link(dist, arn, graph.Triggers, string(l.EventType), nil)
		}
	}
}

func collectWAF(ctx context.Context, c *Ctx, region string) {
	collectWebACLs(ctx, c, region, waft.ScopeRegional)
}

func collectWAFGlobal(ctx context.Context, c *Ctx, region string) {
	collectWebACLs(ctx, c, region, waft.ScopeCloudfront)
}

func collectWebACLs(ctx context.Context, c *Ctx, region string, scope waft.Scope) {
	cli := wafv2.NewFromConfig(c.Cfg(region))
	var marker *string
	for {
		out, err := cli.ListWebACLs(ctx, &wafv2.ListWebACLsInput{Scope: scope, NextMarker: marker})
		if !c.ok(err, "ListWebACLs", region) {
			return
		}
		for _, s := range out.WebACLs {
			id := aws.ToString(s.ARN)
			props := map[string]any{"scope": string(scope)}
			if w, err := cli.GetWebACL(ctx, &wafv2.GetWebACLInput{Id: s.Id, Name: s.Name, Scope: scope}); c.ok(err, "GetWebACL", region) && w.WebACL != nil {
				var rules []string
				for _, r := range w.WebACL.Rules {
					rules = append(rules, ruleSummary(r))
				}
				props["rules"] = rules
				props["capacity"] = w.WebACL.Capacity
				if w.WebACL.DefaultAction != nil && w.WebACL.DefaultAction.Block != nil {
					props["defaultAction"] = "block"
				} else {
					props["defaultAction"] = "allow"
				}
			}
			nodeRegion := region
			if scope == waft.ScopeCloudfront {
				nodeRegion = ""
			}
			c.node(id, "wafv2:web-acl", aws.ToString(s.Name), nodeRegion, nil, props)
			if scope == waft.ScopeRegional {
				for _, rt := range []waft.ResourceType{waft.ResourceTypeApplicationLoadBalancer, waft.ResourceTypeApiGateway} {
					res, err := cli.ListResourcesForWebACL(ctx, &wafv2.ListResourcesForWebACLInput{WebACLArn: s.ARN, ResourceType: rt})
					if !c.ok(err, "ListResourcesForWebACL", region) {
						break
					}
					for _, r := range res.ResourceArns {
						c.G.Link(r, id, graph.ProtectBy, "", nil)
					}
				}
			}
		}
		if out.NextMarker == nil || len(out.WebACLs) == 0 {
			return
		}
		marker = out.NextMarker
	}
}

func ruleSummary(r waft.Rule) string {
	name := aws.ToString(r.Name)
	st := r.Statement
	switch {
	case st == nil:
	case st.ManagedRuleGroupStatement != nil:
		return name + " (managed " + aws.ToString(st.ManagedRuleGroupStatement.VendorName) + "/" + aws.ToString(st.ManagedRuleGroupStatement.Name) + ")"
	case st.RateBasedStatement != nil:
		return name + " (rate limit)"
	case st.IPSetReferenceStatement != nil:
		return name + " (IP set)"
	case st.GeoMatchStatement != nil:
		return name + " (geo)"
	}
	return name
}

func collectACM(ctx context.Context, c *Ctx, region string) { collectCertificates(ctx, c, region) }
func collectACMGlobal(ctx context.Context, c *Ctx, region string) {
	collectCertificates(ctx, c, region)
}

func collectCertificates(ctx context.Context, c *Ctx, region string) {
	cli := acm.NewFromConfig(c.Cfg(region))
	all := []acmt.KeyAlgorithm{acmt.KeyAlgorithmRsa1024, acmt.KeyAlgorithmRsa2048, acmt.KeyAlgorithmRsa3072, acmt.KeyAlgorithmRsa4096,
		acmt.KeyAlgorithmEcPrime256v1, acmt.KeyAlgorithmEcSecp384r1, acmt.KeyAlgorithmEcSecp521r1}
	for p := acm.NewListCertificatesPaginator(cli, &acm.ListCertificatesInput{Includes: &acmt.Filters{KeyTypes: all}}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListCertificates", region) {
			return
		}
		for _, s := range out.CertificateSummaryList {
			id := aws.ToString(s.CertificateArn)
			props := map[string]any{"domain": aws.ToString(s.DomainName), "status": string(s.Status)}
			if d, err := cli.DescribeCertificate(ctx, &acm.DescribeCertificateInput{CertificateArn: s.CertificateArn}); c.ok(err, "DescribeCertificate", region) && d.Certificate != nil {
				cert := d.Certificate
				props["sans"] = cert.SubjectAlternativeNames
				props["inUseBy"] = cert.InUseBy
				props["certType"] = string(cert.Type)
				props["renewalEligibility"] = string(cert.RenewalEligibility)
				if cert.NotAfter != nil {
					props["notAfter"] = cert.NotAfter.UTC().Format(time.RFC3339)
				}
			}
			c.node(id, "acm:certificate", aws.ToString(s.DomainName), region, nil, props)
		}
	}
}

func collectRoute53(ctx context.Context, c *Ctx, region string) {
	cli := route53.NewFromConfig(c.Cfg(region))
	for p := route53.NewListHostedZonesPaginator(cli, &route53.ListHostedZonesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListHostedZones", region) {
			return
		}
		for _, z := range out.HostedZones {
			zid := strings.TrimPrefix(aws.ToString(z.Id), "/hostedzone/")
			id := "arn:" + c.Partition + ":route53:::hostedzone/" + zid
			private := z.Config != nil && z.Config.PrivateZone
			c.node(id, "route53:hosted-zone", strings.TrimSuffix(aws.ToString(z.Name), "."), "", nil, map[string]any{
				"private": private, "records": aws.ToInt64(z.ResourceRecordSetCount),
			})
			for rp := route53.NewListResourceRecordSetsPaginator(cli, &route53.ListResourceRecordSetsInput{HostedZoneId: z.Id}); rp.HasMorePages(); {
				rs, err := rp.NextPage(ctx)
				if !c.ok(err, "ListResourceRecordSets", region) {
					break
				}
				for _, r := range rs.ResourceRecordSets {
					name := aws.ToString(r.Name)
					var targets []string
					switch {
					case r.AliasTarget != nil:
						targets = append(targets, aws.ToString(r.AliasTarget.DNSName))
					case r.Type == "CNAME":
						for _, v := range r.ResourceRecords {
							targets = append(targets, aws.ToString(v.Value))
						}
					default:
						continue
					}
					src := c.host(name)
					c.G.Link(id, src, graph.Contains, "", nil)
					for _, t := range targets {
						c.G.Link(src, c.host(strings.TrimPrefix(strings.ToLower(t), "dualstack.")), graph.Alias, string(r.Type), nil)
					}
				}
			}
		}
	}
}
