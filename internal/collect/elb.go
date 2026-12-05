package collect

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancing"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbt "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"

	"archanalyser/internal/graph"
)

func collectELB(ctx context.Context, c *Ctx, region string) {
	cli := elbv2.NewFromConfig(c.Cfg(region))
	subnetARN := func(id string) string { return c.arn("ec2", region, "subnet/"+id) }

	var lbArns []string
	for p := elbv2.NewDescribeLoadBalancersPaginator(cli, &elbv2.DescribeLoadBalancersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeLoadBalancers", region) {
			break
		}
		for _, lb := range out.LoadBalancers {
			id := aws.ToString(lb.LoadBalancerArn)
			lbArns = append(lbArns, id)
			props := map[string]any{
				"dns": strings.ToLower(aws.ToString(lb.DNSName)), "scheme": string(lb.Scheme), "lbType": string(lb.Type),
				"ipAddressType": string(lb.IpAddressType), "vpcId": aws.ToString(lb.VpcId),
			}
			if lb.State != nil {
				props["state"] = string(lb.State.Code)
			}
			c.node(id, "elbv2:load-balancer", aws.ToString(lb.LoadBalancerName), region, nil, props)
			c.G.Link(c.arn("ec2", region, "vpc/"+aws.ToString(lb.VpcId)), id, graph.Contains, "", nil)
			for _, az := range lb.AvailabilityZones {
				c.G.Link(id, subnetARN(aws.ToString(az.SubnetId)), graph.InSubnet, "", nil)
			}
			for _, sg := range lb.SecurityGroups {
				c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
			}
		}
	}

	var tgArns []string
	for p := elbv2.NewDescribeTargetGroupsPaginator(cli, &elbv2.DescribeTargetGroupsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeTargetGroups", region) {
			break
		}
		for _, tg := range out.TargetGroups {
			id := aws.ToString(tg.TargetGroupArn)
			tgArns = append(tgArns, id)
			props := map[string]any{
				"protocol": string(tg.Protocol), "port": aws.ToInt32(tg.Port), "targetType": string(tg.TargetType),
				"healthCheckPath": aws.ToString(tg.HealthCheckPath), "healthCheckPort": aws.ToString(tg.HealthCheckPort),
				"loadBalancers": len(tg.LoadBalancerArns), "vpcId": aws.ToString(tg.VpcId),
			}
			if tg.Matcher != nil {
				props["healthyCodes"] = aws.ToString(tg.Matcher.HttpCode)
			}
			c.node(id, "elbv2:target-group", aws.ToString(tg.TargetGroupName), region, nil, props)
			describeTargets(ctx, c, cli, region, id)
		}
	}

	for _, lbArn := range lbArns {
		for p := elbv2.NewDescribeListenersPaginator(cli, &elbv2.DescribeListenersInput{LoadBalancerArn: aws.String(lbArn)}); p.HasMorePages(); {
			out, err := p.NextPage(ctx)
			if !c.ok(err, "DescribeListeners", region) {
				break
			}
			for _, l := range out.Listeners {
				lid := aws.ToString(l.ListenerArn)
				name := fmt.Sprintf("%s:%d", l.Protocol, aws.ToInt32(l.Port))
				c.node(lid, "elbv2:listener", name, region, nil, map[string]any{
					"protocol": string(l.Protocol), "port": aws.ToInt32(l.Port), "sslPolicy": aws.ToString(l.SslPolicy),
					"default": actionsSummary(l.DefaultActions),
				})
				c.G.Link(lbArn, lid, graph.Contains, "", nil)
				for _, cert := range l.Certificates {
					c.G.Link(lid, aws.ToString(cert.CertificateArn), graph.UsesCert, "", nil)
				}
				linkActions(c, lid, l.DefaultActions, "default")
				describeRules(ctx, c, cli, region, lid)
			}
		}
	}

	tagELB(ctx, c, cli, region, append(lbArns, tgArns...))
	collectClassicELB(ctx, c, region)
}

func describeTargets(ctx context.Context, c *Ctx, cli *elbv2.Client, region, tgArn string) {
	out, err := cli.DescribeTargetHealth(ctx, &elbv2.DescribeTargetHealthInput{TargetGroupArn: aws.String(tgArn)})
	if !c.ok(err, "DescribeTargetHealth", region) {
		return
	}
	var targets []map[string]any
	healthy := 0
	for _, d := range out.TargetHealthDescriptions {
		if d.Target == nil {
			continue
		}
		tid := aws.ToString(d.Target.Id)
		state := ""
		reason := ""
		if d.TargetHealth != nil {
			state = string(d.TargetHealth.State)
			reason = string(d.TargetHealth.Reason)
		}
		if d.TargetHealth != nil && d.TargetHealth.State == elbt.TargetHealthStateEnumHealthy {
			healthy++
		}
		targets = append(targets, map[string]any{"id": tid, "port": aws.ToInt32(d.Target.Port), "state": state, "reason": reason})
		label := fmt.Sprintf("%d", aws.ToInt32(d.Target.Port))
		switch {
		case strings.HasPrefix(tid, "i-"):
			c.G.Link(tgArn, c.arn("ec2", region, "instance/"+tid), graph.Targets, label, map[string]any{"state": state})
		case strings.HasPrefix(tid, "arn:"):
			c.G.Link(tgArn, tid, graph.Targets, label, map[string]any{"state": state})
		default: // IP target: resolved to its network interface owner in analyze
			ipID := "ip:" + region + ":" + tid
			c.G.Add(&graph.Node{ID: ipID, Type: "net:ip", Name: tid, Account: c.Account, Region: region})
			c.G.Link(tgArn, ipID, graph.Targets, label, map[string]any{"state": state})
		}
	}
	c.G.Add(&graph.Node{ID: tgArn, Props: map[string]any{"targets": targets, "healthy": healthy, "registered": len(targets)}})
}

func describeRules(ctx context.Context, c *Ctx, cli *elbv2.Client, region, listenerArn string) {
	var marker *string
	for {
		out, err := cli.DescribeRules(ctx, &elbv2.DescribeRulesInput{ListenerArn: aws.String(listenerArn), Marker: marker})
		if !c.ok(err, "DescribeRules", region) {
			return
		}
		for _, r := range out.Rules {
			if aws.ToBool(r.IsDefault) {
				continue // same as the listener default action
			}
			rid := aws.ToString(r.RuleArn)
			cond := conditionsSummary(r.Conditions)
			c.node(rid, "elbv2:rule", "#"+aws.ToString(r.Priority)+" "+cond, region, nil, map[string]any{
				"priority": aws.ToString(r.Priority), "conditions": cond, "actions": actionsSummary(r.Actions),
			})
			c.G.Link(listenerArn, rid, graph.Contains, "", nil)
			linkActions(c, rid, r.Actions, cond)
		}
		if out.NextMarker == nil {
			return
		}
		marker = out.NextMarker
	}
}

func linkActions(c *Ctx, from string, actions []elbt.Action, label string) {
	for _, a := range actions {
		if a.TargetGroupArn != nil {
			c.G.Link(from, aws.ToString(a.TargetGroupArn), graph.RoutesTo, label, nil)
		}
		if a.ForwardConfig != nil {
			for _, tg := range a.ForwardConfig.TargetGroups {
				l := label
				if len(a.ForwardConfig.TargetGroups) > 1 {
					l = fmt.Sprintf("%s (weight %d)", label, aws.ToInt32(tg.Weight))
				}
				c.G.Link(from, aws.ToString(tg.TargetGroupArn), graph.RoutesTo, l, nil)
			}
		}
	}
}

func conditionsSummary(conds []elbt.RuleCondition) string {
	var parts []string
	for _, cd := range conds {
		field := aws.ToString(cd.Field)
		vals := cd.Values
		switch {
		case cd.HostHeaderConfig != nil:
			vals = cd.HostHeaderConfig.Values
		case cd.PathPatternConfig != nil:
			vals = cd.PathPatternConfig.Values
		case cd.HttpHeaderConfig != nil:
			// Header values are often shared secrets (e.g. CloudFront origin verification): never kept.
			field = "header " + aws.ToString(cd.HttpHeaderConfig.HttpHeaderName)
			vals = []string{"(value hidden)"}
		case cd.SourceIpConfig != nil:
			vals = cd.SourceIpConfig.Values
		case cd.HttpRequestMethodConfig != nil:
			vals = cd.HttpRequestMethodConfig.Values
		case cd.QueryStringConfig != nil:
			for _, kv := range cd.QueryStringConfig.Values {
				vals = append(vals, aws.ToString(kv.Key)+"=(value hidden)")
			}
		}
		parts = append(parts, field+" "+strings.Join(vals, ","))
	}
	return strings.Join(parts, " & ")
}

func actionsSummary(actions []elbt.Action) string {
	var parts []string
	for _, a := range actions {
		switch a.Type {
		case elbt.ActionTypeEnumRedirect:
			if r := a.RedirectConfig; r != nil {
				parts = append(parts, fmt.Sprintf("redirect %s %s://%s:%s%s", r.StatusCode, aws.ToString(r.Protocol), aws.ToString(r.Host), aws.ToString(r.Port), aws.ToString(r.Path)))
			}
		case elbt.ActionTypeEnumFixedResponse:
			if f := a.FixedResponseConfig; f != nil {
				parts = append(parts, "fixed "+aws.ToString(f.StatusCode))
			}
		case elbt.ActionTypeEnumForward:
			parts = append(parts, "forward")
		default:
			parts = append(parts, string(a.Type))
		}
	}
	return strings.Join(parts, ", ")
}

func tagELB(ctx context.Context, c *Ctx, cli *elbv2.Client, region string, arns []string) {
	for i := 0; i < len(arns); i += 20 {
		end := min(i+20, len(arns))
		out, err := cli.DescribeTags(ctx, &elbv2.DescribeTagsInput{ResourceArns: arns[i:end]})
		if !c.ok(err, "DescribeTags", region) {
			return
		}
		for _, d := range out.TagDescriptions {
			if len(d.Tags) == 0 {
				continue
			}
			tags := map[string]string{}
			for _, t := range d.Tags {
				tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
			}
			c.G.Add(&graph.Node{ID: aws.ToString(d.ResourceArn), Tags: tags})
		}
	}
}

func collectClassicELB(ctx context.Context, c *Ctx, region string) {
	cli := elb.NewFromConfig(c.Cfg(region))
	for p := elb.NewDescribeLoadBalancersPaginator(cli, &elb.DescribeLoadBalancersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeLoadBalancers (classic)", region) {
			return
		}
		for _, lb := range out.LoadBalancerDescriptions {
			id := c.arn("elasticloadbalancing", region, "loadbalancer/"+aws.ToString(lb.LoadBalancerName))
			var listeners []string
			for _, l := range lb.ListenerDescriptions {
				if l.Listener != nil {
					listeners = append(listeners, fmt.Sprintf("%s:%d->%d", aws.ToString(l.Listener.Protocol), l.Listener.LoadBalancerPort, aws.ToInt32(l.Listener.InstancePort)))
				}
			}
			c.node(id, "elb:load-balancer", aws.ToString(lb.LoadBalancerName), region, nil, map[string]any{
				"dns": strings.ToLower(aws.ToString(lb.DNSName)), "scheme": aws.ToString(lb.Scheme), "listeners": listeners, "lbType": "classic",
			})
			for _, s := range lb.Subnets {
				c.G.Link(id, c.arn("ec2", region, "subnet/"+s), graph.InSubnet, "", nil)
			}
			for _, sg := range lb.SecurityGroups {
				c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
			}
			for _, in := range lb.Instances {
				c.G.Link(id, c.arn("ec2", region, "instance/"+aws.ToString(in.InstanceId)), graph.Targets, "", nil)
			}
		}
	}
}
