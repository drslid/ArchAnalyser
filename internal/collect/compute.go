package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	"github.com/aws/aws-sdk-go-v2/service/autoscaling"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/lambda"

	"archanalyser/internal/graph"
)

func collectLambda(ctx context.Context, c *Ctx, region string) {
	cli := lambda.NewFromConfig(c.Cfg(region))
	var names []string
	for p := lambda.NewListFunctionsPaginator(cli, &lambda.ListFunctionsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListFunctions", region) {
			return
		}
		for _, f := range out.Functions {
			id := aws.ToString(f.FunctionArn)
			names = append(names, aws.ToString(f.FunctionName))
			var envNames []string
			if f.Environment != nil {
				for k := range f.Environment.Variables {
					envNames = append(envNames, k) // names only
				}
				sort.Strings(envNames)
			}
			props := map[string]any{
				"runtime": string(f.Runtime), "memory": aws.ToInt32(f.MemorySize), "timeout": aws.ToInt32(f.Timeout),
				"packageType": string(f.PackageType), "env": envNames, "lastModified": aws.ToString(f.LastModified),
			}
			c.node(id, "lambda:function", aws.ToString(f.FunctionName), region, nil, props)
			if r := aws.ToString(f.Role); r != "" {
				c.useRole(r)
				c.G.Link(id, r, graph.Assumes, "execution role", nil)
			}
			if vc := f.VpcConfig; vc != nil && aws.ToString(vc.VpcId) != "" {
				for _, s := range vc.SubnetIds {
					c.G.Link(id, c.arn("ec2", region, "subnet/"+s), graph.InSubnet, "", nil)
				}
				for _, sg := range vc.SecurityGroupIds {
					c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
				}
			}
			if k := aws.ToString(f.KMSKeyArn); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
			lg := "/aws/lambda/" + aws.ToString(f.FunctionName)
			if f.LoggingConfig != nil && aws.ToString(f.LoggingConfig.LogGroup) != "" {
				lg = aws.ToString(f.LoggingConfig.LogGroup)
			}
			c.G.Link(id, fmt.Sprintf("arn:%s:logs:%s:%s:log-group:%s", c.Partition, region, c.Account, lg), graph.LogsTo, "", nil)
			if f.DeadLetterConfig != nil && aws.ToString(f.DeadLetterConfig.TargetArn) != "" {
				c.G.Link(id, aws.ToString(f.DeadLetterConfig.TargetArn), graph.RoutesTo, "dead-letter", nil)
			}
		}
	}

	for p := lambda.NewListEventSourceMappingsPaginator(cli, &lambda.ListEventSourceMappingsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListEventSourceMappings", region) {
			break
		}
		for _, m := range out.EventSourceMappings {
			c.G.Link(aws.ToString(m.EventSourceArn), aws.ToString(m.FunctionArn), graph.Triggers, "event source", map[string]any{"state": aws.ToString(m.State)})
		}
	}

	for _, name := range names {
		fid := c.arn("lambda", region, "function:"+name)
		if out, err := cli.GetPolicy(ctx, &lambda.GetPolicyInput{FunctionName: aws.String(name)}); c.ok(err, "GetPolicy", region) {
			for _, src := range policySources(aws.ToString(out.Policy)) {
				c.G.Link(src, fid, graph.Triggers, "invoke", nil)
			}
		}
		if out, err := cli.ListFunctionUrlConfigs(ctx, &lambda.ListFunctionUrlConfigsInput{FunctionName: aws.String(name)}); c.ok(err, "ListFunctionUrlConfigs", region) {
			for _, u := range out.FunctionUrlConfigs {
				c.G.Add(&graph.Node{ID: fid, Props: map[string]any{"url": aws.ToString(u.FunctionUrl), "urlAuth": string(u.AuthType)}})
				if pu, err := url.Parse(aws.ToString(u.FunctionUrl)); err == nil {
					c.G.Link(c.host(pu.Host), fid, graph.Alias, "function URL", nil)
				}
			}
		}
	}
}

// policySources returns the source ARNs (or service principals) allowed to invoke a function.
func policySources(doc string) []string {
	var p struct {
		Statement []struct {
			Principal any            `json:"Principal"`
			Condition map[string]any `json:"Condition"`
		} `json:"Statement"`
	}
	if json.Unmarshal([]byte(doc), &p) != nil {
		return nil
	}
	var out []string
	for _, st := range p.Statement {
		found := false
		for _, cond := range st.Condition {
			m, ok := cond.(map[string]any)
			if !ok {
				continue
			}
			for k, v := range m {
				if !strings.EqualFold(k, "AWS:SourceArn") {
					continue
				}
				if s, ok := v.(string); ok {
					out = append(out, strings.TrimSuffix(strings.SplitN(s, "/*", 2)[0], "*"))
					found = true
				}
			}
		}
		if !found {
			if pm, ok := st.Principal.(map[string]any); ok {
				if svc, ok := pm["Service"].(string); ok {
					out = append(out, "service:"+svc)
				}
			}
		}
	}
	return out
}

func collectAPIGateway(ctx context.Context, c *Ctx, region string) {
	collectRestAPIs(ctx, c, region)
	collectHTTPAPIs(ctx, c, region)
}

func lambdaFromURI(uri string) string {
	// arn:aws:apigateway:region:lambda:path/2015-03-31/functions/<lambda-arn>/invocations
	if i := strings.Index(uri, "/functions/"); i >= 0 {
		rest := uri[i+len("/functions/"):]
		return strings.TrimSuffix(rest, "/invocations")
	}
	if strings.HasPrefix(uri, "arn:") && strings.Contains(uri, ":lambda:") {
		return uri
	}
	return ""
}

func (c *Ctx) linkIntegration(api, uri, connectionID, label string) {
	switch {
	case lambdaFromURI(uri) != "":
		c.G.Link(api, lambdaFromURI(uri), graph.RoutesTo, label, nil)
	case strings.HasPrefix(uri, "arn:") && strings.Contains(uri, ":elasticloadbalancing:"):
		c.G.Link(api, uri, graph.RoutesTo, label, map[string]any{"vpcLink": connectionID})
	case strings.HasPrefix(uri, "http"):
		if u, err := url.Parse(uri); err == nil && u.Host != "" {
			c.G.Link(api, c.host(u.Hostname()), graph.RoutesTo, label, map[string]any{"vpcLink": connectionID})
		}
	}
}

func collectRestAPIs(ctx context.Context, c *Ctx, region string) {
	cli := apigateway.NewFromConfig(c.Cfg(region))
	for p := apigateway.NewGetRestApisPaginator(cli, &apigateway.GetRestApisInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "GetRestApis", region) {
			return
		}
		for _, a := range out.Items {
			apiID := aws.ToString(a.Id)
			id := fmt.Sprintf("arn:%s:apigateway:%s::/restapis/%s", c.Partition, region, apiID)
			var types []string
			if a.EndpointConfiguration != nil {
				for _, t := range a.EndpointConfiguration.Types {
					types = append(types, string(t))
				}
			}
			props := map[string]any{"endpointTypes": types, "apiKind": "REST"}
			if st, err := cli.GetStages(ctx, &apigateway.GetStagesInput{RestApiId: a.Id}); c.ok(err, "GetStages", region) {
				var stages []string
				for _, s := range st.Item {
					stages = append(stages, aws.ToString(s.StageName))
					if w := aws.ToString(s.WebAclArn); w != "" {
						c.G.Link(id, w, graph.ProtectBy, aws.ToString(s.StageName), nil)
					}
				}
				props["stages"] = stages
			}
			routes := 0
			for rp := apigateway.NewGetResourcesPaginator(cli, &apigateway.GetResourcesInput{RestApiId: a.Id, Embed: []string{"methods"}}); rp.HasMorePages(); {
				res, err := rp.NextPage(ctx)
				if !c.ok(err, "GetResources", region) {
					break
				}
				for _, r := range res.Items {
					for verb, m := range r.ResourceMethods {
						routes++
						if m.MethodIntegration != nil {
							c.linkIntegration(id, aws.ToString(m.MethodIntegration.Uri), aws.ToString(m.MethodIntegration.ConnectionId), verb+" "+aws.ToString(r.Path))
						}
					}
				}
			}
			props["routes"] = routes
			c.node(id, "apigateway:rest-api", aws.ToString(a.Name), region, a.Tags, props)
			c.G.Link(c.host(apiID+".execute-api."+region+".amazonaws.com"), id, graph.Alias, "", nil)
		}
	}
	for p := apigateway.NewGetDomainNamesPaginator(cli, &apigateway.GetDomainNamesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "GetDomainNames", region) {
			return
		}
		for _, d := range out.Items {
			dn := aws.ToString(d.DomainName)
			if r := aws.ToString(d.RegionalDomainName); r != "" {
				c.G.Link(c.host(r), c.host(dn), graph.Alias, "", nil)
			}
			if r := aws.ToString(d.DistributionDomainName); r != "" {
				c.G.Link(c.host(r), c.host(dn), graph.Alias, "", nil)
			}
			if m, err := cli.GetBasePathMappings(ctx, &apigateway.GetBasePathMappingsInput{DomainName: d.DomainName}); c.ok(err, "GetBasePathMappings", region) {
				for _, bp := range m.Items {
					api := fmt.Sprintf("arn:%s:apigateway:%s::/restapis/%s", c.Partition, region, aws.ToString(bp.RestApiId))
					c.G.Link(c.host(dn), api, graph.Alias, "/"+strings.TrimPrefix(aws.ToString(bp.BasePath), "(none)"), nil)
				}
			}
			for _, cert := range []string{aws.ToString(d.CertificateArn), aws.ToString(d.RegionalCertificateArn)} {
				if cert != "" {
					c.G.Link(c.host(dn), cert, graph.UsesCert, "", nil)
				}
			}
		}
	}
}

func collectHTTPAPIs(ctx context.Context, c *Ctx, region string) {
	cli := apigatewayv2.NewFromConfig(c.Cfg(region))
	var token *string
	for {
		out, err := cli.GetApis(ctx, &apigatewayv2.GetApisInput{NextToken: token})
		if !c.ok(err, "GetApis", region) {
			return
		}
		for _, a := range out.Items {
			apiID := aws.ToString(a.ApiId)
			id := fmt.Sprintf("arn:%s:apigateway:%s::/apis/%s", c.Partition, region, apiID)
			integrations := map[string][2]string{}
			if in, err := cli.GetIntegrations(ctx, &apigatewayv2.GetIntegrationsInput{ApiId: a.ApiId}); c.ok(err, "GetIntegrations", region) {
				for _, i := range in.Items {
					integrations[aws.ToString(i.IntegrationId)] = [2]string{aws.ToString(i.IntegrationUri), aws.ToString(i.ConnectionId)}
				}
			}
			routes := 0
			if rs, err := cli.GetRoutes(ctx, &apigatewayv2.GetRoutesInput{ApiId: a.ApiId}); c.ok(err, "GetRoutes", region) {
				for _, r := range rs.Items {
					routes++
					if target, ok := strings.CutPrefix(aws.ToString(r.Target), "integrations/"); ok {
						in := integrations[target]
						c.linkIntegration(id, in[0], in[1], aws.ToString(r.RouteKey))
					}
				}
			}
			c.node(id, "apigateway:http-api", aws.ToString(a.Name), region, a.Tags, map[string]any{
				"protocol": string(a.ProtocolType), "endpoint": aws.ToString(a.ApiEndpoint), "routes": routes, "apiKind": "HTTP",
			})
			if u, err := url.Parse(aws.ToString(a.ApiEndpoint)); err == nil && u.Host != "" {
				c.G.Link(c.host(u.Host), id, graph.Alias, "", nil)
			}
		}
		if out.NextToken == nil {
			break
		}
		token = out.NextToken
	}
	if out, err := cli.GetDomainNames(ctx, &apigatewayv2.GetDomainNamesInput{}); c.ok(err, "GetDomainNames (v2)", region) {
		for _, d := range out.Items {
			dn := aws.ToString(d.DomainName)
			for _, cfg := range d.DomainNameConfigurations {
				if r := aws.ToString(cfg.ApiGatewayDomainName); r != "" {
					c.G.Link(c.host(r), c.host(dn), graph.Alias, "", nil)
				}
				if cert := aws.ToString(cfg.CertificateArn); cert != "" {
					c.G.Link(c.host(dn), cert, graph.UsesCert, "", nil)
				}
			}
			if m, err := cli.GetApiMappings(ctx, &apigatewayv2.GetApiMappingsInput{DomainName: d.DomainName}); c.ok(err, "GetApiMappings", region) {
				for _, am := range m.Items {
					api := fmt.Sprintf("arn:%s:apigateway:%s::/apis/%s", c.Partition, region, aws.ToString(am.ApiId))
					c.G.Link(c.host(dn), api, graph.Alias, "/"+aws.ToString(am.ApiMappingKey), nil)
				}
			}
		}
	}
}

func collectAutoScaling(ctx context.Context, c *Ctx, region string) {
	cli := autoscaling.NewFromConfig(c.Cfg(region))
	for p := autoscaling.NewDescribeAutoScalingGroupsPaginator(cli, &autoscaling.DescribeAutoScalingGroupsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeAutoScalingGroups", region) {
			return
		}
		for _, g := range out.AutoScalingGroups {
			id := aws.ToString(g.AutoScalingGroupARN)
			tags := map[string]string{}
			for _, t := range g.Tags {
				tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
			}
			c.node(id, "autoscaling:group", aws.ToString(g.AutoScalingGroupName), region, tags, map[string]any{
				"min": aws.ToInt32(g.MinSize), "max": aws.ToInt32(g.MaxSize), "desired": aws.ToInt32(g.DesiredCapacity), "instances": len(g.Instances),
			})
			for _, tg := range g.TargetGroupARNs {
				c.G.Link(tg, id, graph.Targets, "", nil)
			}
			for _, in := range g.Instances {
				c.G.Link(id, c.arn("ec2", region, "instance/"+aws.ToString(in.InstanceId)), graph.Contains, "", nil)
			}
			for _, s := range strings.Split(aws.ToString(g.VPCZoneIdentifier), ",") {
				if s = strings.TrimSpace(s); s != "" {
					c.G.Link(id, c.arn("ec2", region, "subnet/"+s), graph.InSubnet, "", nil)
				}
			}
		}
	}
}

func collectEKS(ctx context.Context, c *Ctx, region string) {
	cli := eks.NewFromConfig(c.Cfg(region))
	for p := eks.NewListClustersPaginator(cli, &eks.ListClustersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListClusters (EKS)", region) {
			return
		}
		for _, name := range out.Clusters {
			d, err := cli.DescribeCluster(ctx, &eks.DescribeClusterInput{Name: aws.String(name)})
			if !c.ok(err, "DescribeCluster", region) || d.Cluster == nil {
				continue
			}
			cl := d.Cluster
			id := aws.ToString(cl.Arn)
			props := map[string]any{"version": aws.ToString(cl.Version), "status": string(cl.Status)}
			if vc := cl.ResourcesVpcConfig; vc != nil {
				props["publicEndpoint"] = vc.EndpointPublicAccess
				props["privateEndpoint"] = vc.EndpointPrivateAccess
				props["publicCidrs"] = vc.PublicAccessCidrs
				for _, s := range vc.SubnetIds {
					c.G.Link(id, c.arn("ec2", region, "subnet/"+s), graph.InSubnet, "", nil)
				}
				for _, sg := range append(vc.SecurityGroupIds, aws.ToString(vc.ClusterSecurityGroupId)) {
					if sg != "" {
						c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
					}
				}
			}
			c.node(id, "eks:cluster", name, region, cl.Tags, props)
			if r := aws.ToString(cl.RoleArn); r != "" {
				c.useRole(r)
				c.G.Link(id, r, graph.Assumes, "cluster role", nil)
			}
		}
	}
}
