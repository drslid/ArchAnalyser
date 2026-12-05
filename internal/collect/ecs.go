package collect

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	aas "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	aast "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling/types"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecst "github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"archanalyser/internal/graph"
)

func ecsTags(ts []ecst.Tag) map[string]string {
	if len(ts) == 0 {
		return nil
	}
	m := map[string]string{}
	for _, t := range ts {
		m[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	return m
}

func collectECS(ctx context.Context, c *Ctx, region string) {
	cli := ecs.NewFromConfig(c.Cfg(region))
	var clusters []string
	for p := ecs.NewListClustersPaginator(cli, &ecs.ListClustersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListClusters", region) {
			return
		}
		clusters = append(clusters, out.ClusterArns...)
	}
	for i := 0; i < len(clusters); i += 100 {
		out, err := cli.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: clusters[i:min(i+100, len(clusters))], Include: []ecst.ClusterField{ecst.ClusterFieldTags}})
		if !c.ok(err, "DescribeClusters", region) {
			break
		}
		for _, cl := range out.Clusters {
			c.node(aws.ToString(cl.ClusterArn), "ecs:cluster", aws.ToString(cl.ClusterName), region, ecsTags(cl.Tags), map[string]any{
				"status": aws.ToString(cl.Status), "runningTasks": cl.RunningTasksCount, "services": cl.ActiveServicesCount, "capacityProviders": cl.CapacityProviders,
			})
		}
	}

	scaling := ecsScaling(ctx, c, region)
	taskDefs := map[string]bool{}
	for _, cl := range clusters {
		var svcArns []string
		for p := ecs.NewListServicesPaginator(cli, &ecs.ListServicesInput{Cluster: aws.String(cl)}); p.HasMorePages(); {
			out, err := p.NextPage(ctx)
			if !c.ok(err, "ListServices", region) {
				break
			}
			svcArns = append(svcArns, out.ServiceArns...)
		}
		for i := 0; i < len(svcArns); i += 10 {
			out, err := cli.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: aws.String(cl), Services: svcArns[i:min(i+10, len(svcArns))], Include: []ecst.ServiceField{ecst.ServiceFieldTags}})
			if !c.ok(err, "DescribeServices", region) {
				break
			}
			for _, s := range out.Services {
				id := aws.ToString(s.ServiceArn)
				props := map[string]any{
					"desired": s.DesiredCount, "running": s.RunningCount, "pending": s.PendingCount, "launchType": string(s.LaunchType),
					"platformVersion": aws.ToString(s.PlatformVersion), "execCommand": s.EnableExecuteCommand, "status": aws.ToString(s.Status),
					"taskDefinition": aws.ToString(s.TaskDefinition),
				}
				if len(s.CapacityProviderStrategy) > 0 {
					var cps []string
					for _, cp := range s.CapacityProviderStrategy {
						cps = append(cps, aws.ToString(cp.CapacityProvider))
					}
					props["capacityProviders"] = cps
				}
				if sc, ok := scaling["service/"+lastPart(cl, "/")+"/"+aws.ToString(s.ServiceName)]; ok {
					props["minTasks"], props["maxTasks"] = sc[0], sc[1]
				}
				if nc := s.NetworkConfiguration; nc != nil && nc.AwsvpcConfiguration != nil {
					props["assignPublicIp"] = string(nc.AwsvpcConfiguration.AssignPublicIp)
					for _, sn := range nc.AwsvpcConfiguration.Subnets {
						c.G.Link(id, c.arn("ec2", region, "subnet/"+sn), graph.InSubnet, "", nil)
					}
					for _, sg := range nc.AwsvpcConfiguration.SecurityGroups {
						c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
					}
				}
				c.node(id, "ecs:service", aws.ToString(s.ServiceName), region, ecsTags(s.Tags), props)
				c.G.Link(cl, id, graph.Contains, "", nil)
				if td := aws.ToString(s.TaskDefinition); td != "" {
					taskDefs[td] = true
					c.G.Link(id, td, graph.Runs, "", nil)
				}
				for _, lb := range s.LoadBalancers {
					label := fmt.Sprintf("%s:%d", aws.ToString(lb.ContainerName), aws.ToInt32(lb.ContainerPort))
					if lb.TargetGroupArn != nil {
						c.G.Link(aws.ToString(lb.TargetGroupArn), id, graph.Targets, label, nil)
					}
					if lb.LoadBalancerName != nil {
						c.G.Link(c.arn("elasticloadbalancing", region, "loadbalancer/"+aws.ToString(lb.LoadBalancerName)), id, graph.Targets, label, nil)
					}
				}
			}
		}
		collectTasks(ctx, c, cli, region, cl)
	}
	for td := range taskDefs {
		describeTaskDefinition(ctx, c, cli, region, td)
	}
}

func ecsScaling(ctx context.Context, c *Ctx, region string) map[string][2]int32 {
	out := map[string][2]int32{}
	cli := aas.NewFromConfig(c.Cfg(region))
	for p := aas.NewDescribeScalableTargetsPaginator(cli, &aas.DescribeScalableTargetsInput{ServiceNamespace: aast.ServiceNamespaceEcs}); p.HasMorePages(); {
		page, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeScalableTargets", region) {
			break
		}
		for _, t := range page.ScalableTargets {
			out[aws.ToString(t.ResourceId)] = [2]int32{aws.ToInt32(t.MinCapacity), aws.ToInt32(t.MaxCapacity)}
		}
	}
	return out
}

func collectTasks(ctx context.Context, c *Ctx, cli *ecs.Client, region, cluster string) {
	var arns []string
	for p := ecs.NewListTasksPaginator(cli, &ecs.ListTasksInput{Cluster: aws.String(cluster), DesiredStatus: ecst.DesiredStatusRunning}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListTasks", region) {
			return
		}
		arns = append(arns, out.TaskArns...)
	}
	for i := 0; i < len(arns); i += 100 {
		out, err := cli.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: aws.String(cluster), Tasks: arns[i:min(i+100, len(arns))]})
		if !c.ok(err, "DescribeTasks", region) {
			return
		}
		for _, t := range out.Tasks {
			id := aws.ToString(t.TaskArn)
			var ips []string
			eni := ""
			for _, a := range t.Attachments {
				for _, d := range a.Details {
					switch aws.ToString(d.Name) {
					case "privateIPv4Address":
						ips = append(ips, aws.ToString(d.Value))
					case "networkInterfaceId":
						eni = aws.ToString(d.Value)
					}
				}
			}
			c.node(id, "ecs:task", lastPart(id, "/"), region, ecsTags(t.Tags), map[string]any{
				"ips": ips, "az": aws.ToString(t.AvailabilityZone), "status": aws.ToString(t.LastStatus),
				"taskDefinition": aws.ToString(t.TaskDefinitionArn), "group": aws.ToString(t.Group), "launchType": string(t.LaunchType),
			})
			if svc, ok := strings.CutPrefix(aws.ToString(t.Group), "service:"); ok {
				c.G.Link(strings.Replace(cluster, ":cluster/", ":service/", 1)+"/"+svc, id, graph.Contains, "", nil)
			}
			if eni != "" {
				c.G.Link(c.arn("ec2", region, "network-interface/"+eni), id, graph.AttachedTo, "", nil)
			}
		}
	}
}

func describeTaskDefinition(ctx context.Context, c *Ctx, cli *ecs.Client, region, arn string) {
	out, err := cli.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: aws.String(arn), Include: []ecst.TaskDefinitionField{ecst.TaskDefinitionFieldTags}})
	if !c.ok(err, "DescribeTaskDefinition", region) || out.TaskDefinition == nil {
		return
	}
	td := out.TaskDefinition
	var containers []map[string]any
	for _, cd := range td.ContainerDefinitions {
		var ports []string
		for _, pm := range cd.PortMappings {
			ports = append(ports, fmt.Sprintf("%d/%s", aws.ToInt32(pm.ContainerPort), pm.Protocol))
		}
		// Only variable NAMES are kept: values may hold credentials.
		var envNames []string
		for _, e := range cd.Environment {
			envNames = append(envNames, aws.ToString(e.Name))
		}
		var secrets []map[string]string
		for _, s := range cd.Secrets {
			secrets = append(secrets, map[string]string{"name": aws.ToString(s.Name), "from": aws.ToString(s.ValueFrom)})
			c.G.Link(arn, secretTarget(c, region, aws.ToString(s.ValueFrom)), graph.SecretRef, aws.ToString(s.Name), nil)
		}
		logGroup := ""
		if lc := cd.LogConfiguration; lc != nil {
			logGroup = lc.Options["awslogs-group"]
			if logGroup != "" {
				lr := firstNonEmpty(lc.Options["awslogs-region"], region)
				c.G.Link(arn, fmt.Sprintf("arn:%s:logs:%s:%s:log-group:%s", c.Partition, lr, c.Account, logGroup), graph.LogsTo, aws.ToString(cd.Name), nil)
			}
		}
		image := aws.ToString(cd.Image)
		if repo := ecrRepoARN(c, image); repo != "" {
			c.G.Link(arn, repo, graph.UsesImage, aws.ToString(cd.Name), nil)
		}
		containers = append(containers, map[string]any{
			"name": aws.ToString(cd.Name), "image": image, "ports": ports, "env": envNames, "secrets": secrets,
			"cpu": cd.Cpu, "memory": aws.ToInt32(cd.Memory), "essential": aws.ToBool(cd.Essential), "logGroup": logGroup,
		})
	}
	name := fmt.Sprintf("%s:%d", aws.ToString(td.Family), td.Revision)
	c.node(arn, "ecs:task-definition", name, region, ecsTags(out.Tags), map[string]any{
		"family": aws.ToString(td.Family), "revision": td.Revision, "cpu": aws.ToString(td.Cpu), "memory": aws.ToString(td.Memory),
		"networkMode": string(td.NetworkMode), "containers": containers,
	})
	if r := aws.ToString(td.TaskRoleArn); r != "" {
		c.useRole(r)
		c.G.Link(arn, r, graph.Assumes, "task role", nil)
	}
	if r := aws.ToString(td.ExecutionRoleArn); r != "" {
		c.useRole(r)
		c.G.Link(arn, r, graph.Assumes, "execution role", nil)
	}
}

// secretTarget turns a container secret reference into the ARN of the secret or parameter.
func secretTarget(c *Ctx, region, from string) string {
	switch {
	case strings.HasPrefix(from, "arn:") && strings.Contains(from, ":secretsmanager:"):
		// arn:aws:secretsmanager:region:acct:secret:name-AbCdEf[:json-key:stage:version]
		parts := strings.Split(from, ":")
		if len(parts) >= 7 {
			return strings.Join(parts[:7], ":")
		}
		return from
	case strings.HasPrefix(from, "arn:"):
		return from
	default: // plain SSM parameter name
		return fmt.Sprintf("arn:%s:ssm:%s:%s:parameter/%s", c.Partition, region, c.Account, strings.TrimPrefix(from, "/"))
	}
}

// ecrRepoARN maps an ECR image URI to its repository ARN ("" for other registries).
func ecrRepoARN(c *Ctx, image string) string {
	host, path, ok := strings.Cut(image, "/")
	if !ok || !strings.Contains(host, ".dkr.ecr.") {
		return ""
	}
	acct := strings.Split(host, ".")[0]
	region := strings.Split(host, ".")[3]
	repo := path
	if i := strings.IndexAny(repo, ":@"); i >= 0 {
		repo = repo[:i]
	}
	return fmt.Sprintf("arn:%s:ecr:%s:%s:repository/%s", c.Partition, region, acct, repo)
}

func collectECR(ctx context.Context, c *Ctx, region string) {
	cli := ecr.NewFromConfig(c.Cfg(region))
	for p := ecr.NewDescribeRepositoriesPaginator(cli, &ecr.DescribeRepositoriesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeRepositories", region) {
			return
		}
		for _, r := range out.Repositories {
			props := map[string]any{"uri": aws.ToString(r.RepositoryUri), "tagMutability": string(r.ImageTagMutability)}
			if r.ImageScanningConfiguration != nil {
				props["scanOnPush"] = r.ImageScanningConfiguration.ScanOnPush
			}
			if r.EncryptionConfiguration != nil {
				props["encryption"] = string(r.EncryptionConfiguration.EncryptionType)
			}
			c.node(aws.ToString(r.RepositoryArn), "ecr:repository", aws.ToString(r.RepositoryName), region, nil, props)
		}
	}
}
