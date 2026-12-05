package collect

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/backup"
	"github.com/aws/aws-sdk-go-v2/service/cloudtrail"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cwt "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"

	"archanalyser/internal/graph"
)

// LogGroupID is the canonical node id of a log group (without the ":*" suffix AWS sometimes adds).
func LogGroupID(partition, region, account, name string) string {
	return fmt.Sprintf("arn:%s:logs:%s:%s:log-group:%s", partition, region, account, name)
}

func collectLogs(ctx context.Context, c *Ctx, region string) {
	cli := cloudwatchlogs.NewFromConfig(c.Cfg(region))
	for p := cloudwatchlogs.NewDescribeLogGroupsPaginator(cli, &cloudwatchlogs.DescribeLogGroupsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeLogGroups", region) {
			return
		}
		for _, lg := range out.LogGroups {
			name := aws.ToString(lg.LogGroupName)
			id := LogGroupID(c.Partition, region, c.Account, name)
			props := map[string]any{"storedBytes": aws.ToInt64(lg.StoredBytes), "class": string(lg.LogGroupClass)}
			if lg.RetentionInDays != nil {
				props["retentionDays"] = aws.ToInt32(lg.RetentionInDays)
			} else {
				props["retentionDays"] = 0 // never expires
			}
			c.node(id, "logs:log-group", name, region, nil, props)
			if k := aws.ToString(lg.KmsKeyId); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
		}
	}
}

// dimensionTarget maps alarm dimensions to the ARN of the watched resource.
func dimensionTarget(c *Ctx, region string, dims []cwt.Dimension) string {
	m := map[string]string{}
	for _, d := range dims {
		m[aws.ToString(d.Name)] = aws.ToString(d.Value)
	}
	switch {
	case m["TargetGroup"] != "":
		return c.arn("elasticloadbalancing", region, m["TargetGroup"])
	case m["LoadBalancer"] != "":
		return c.arn("elasticloadbalancing", region, "loadbalancer/"+m["LoadBalancer"])
	case m["ServiceName"] != "" && m["ClusterName"] != "":
		return c.arn("ecs", region, "service/"+m["ClusterName"]+"/"+m["ServiceName"])
	case m["ClusterName"] != "":
		return c.arn("ecs", region, "cluster/"+m["ClusterName"])
	case m["DBInstanceIdentifier"] != "":
		return c.arn("rds", region, "db:"+m["DBInstanceIdentifier"])
	case m["DBClusterIdentifier"] != "":
		return c.arn("rds", region, "cluster:"+m["DBClusterIdentifier"])
	case m["FunctionName"] != "":
		return c.arn("lambda", region, "function:"+m["FunctionName"])
	case m["QueueName"] != "":
		return c.arn("sqs", region, m["QueueName"])
	case m["TableName"] != "":
		return c.arn("dynamodb", region, "table/"+m["TableName"])
	case m["DistributionId"] != "":
		return fmt.Sprintf("arn:%s:cloudfront::%s:distribution/%s", c.Partition, c.Account, m["DistributionId"])
	case m["InstanceId"] != "":
		return c.arn("ec2", region, "instance/"+m["InstanceId"])
	}
	return ""
}

func collectAlarms(ctx context.Context, c *Ctx, region string) {
	cli := cloudwatch.NewFromConfig(c.Cfg(region))
	for p := cloudwatch.NewDescribeAlarmsPaginator(cli, &cloudwatch.DescribeAlarmsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeAlarms", region) {
			return
		}
		for _, a := range out.MetricAlarms {
			id := aws.ToString(a.AlarmArn)
			c.node(id, "cloudwatch:alarm", aws.ToString(a.AlarmName), region, nil, map[string]any{
				"metric": aws.ToString(a.Namespace) + "/" + aws.ToString(a.MetricName), "state": string(a.StateValue),
				"threshold": aws.ToFloat64(a.Threshold), "comparison": string(a.ComparisonOperator),
			})
			if t := dimensionTarget(c, region, a.Dimensions); t != "" {
				c.G.Link(id, t, graph.Monitors, aws.ToString(a.MetricName), nil)
			}
			for _, act := range a.AlarmActions {
				if strings.Contains(act, ":sns:") {
					c.G.Link(id, act, graph.Triggers, "alarm", nil)
				}
			}
		}
	}
}

func collectEvents(ctx context.Context, c *Ctx, region string) {
	cli := eventbridge.NewFromConfig(c.Cfg(region))
	var token *string
	for {
		out, err := cli.ListRules(ctx, &eventbridge.ListRulesInput{NextToken: token})
		if !c.ok(err, "ListRules", region) {
			return
		}
		for _, r := range out.Rules {
			id := aws.ToString(r.Arn)
			pattern := aws.ToString(r.EventPattern)
			if len(pattern) > 300 {
				pattern = pattern[:300] + "…"
			}
			c.node(id, "events:rule", aws.ToString(r.Name), region, nil, map[string]any{
				"schedule": aws.ToString(r.ScheduleExpression), "pattern": pattern, "state": string(r.State), "bus": aws.ToString(r.EventBusName),
			})
			t, err := cli.ListTargetsByRule(ctx, &eventbridge.ListTargetsByRuleInput{Rule: r.Name, EventBusName: r.EventBusName})
			if !c.ok(err, "ListTargetsByRule", region) {
				continue
			}
			for _, tg := range t.Targets {
				c.G.Link(id, aws.ToString(tg.Arn), graph.Triggers, aws.ToString(tg.Id), nil)
				if tg.EcsParameters != nil {
					c.G.Link(id, aws.ToString(tg.EcsParameters.TaskDefinitionArn), graph.Triggers, "run task", nil)
				}
			}
		}
		if out.NextToken == nil {
			return
		}
		token = out.NextToken
	}
}

func collectBackup(ctx context.Context, c *Ctx, region string) {
	cli := backup.NewFromConfig(c.Cfg(region))
	for p := backup.NewListBackupPlansPaginator(cli, &backup.ListBackupPlansInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListBackupPlans", region) {
			return
		}
		for _, plan := range out.BackupPlansList {
			id := aws.ToString(plan.BackupPlanArn)
			c.node(id, "backup:plan", aws.ToString(plan.BackupPlanName), region, nil, nil)
			sel, err := cli.ListBackupSelections(ctx, &backup.ListBackupSelectionsInput{BackupPlanId: plan.BackupPlanId})
			if !c.ok(err, "ListBackupSelections", region) {
				continue
			}
			for _, s := range sel.BackupSelectionsList {
				d, err := cli.GetBackupSelection(ctx, &backup.GetBackupSelectionInput{BackupPlanId: plan.BackupPlanId, SelectionId: s.SelectionId})
				if !c.ok(err, "GetBackupSelection", region) || d.BackupSelection == nil {
					continue
				}
				for _, res := range d.BackupSelection.Resources {
					c.G.Link(id, "pattern:"+res, graph.BacksUp, aws.ToString(s.SelectionName), nil)
				}
				if len(d.BackupSelection.ListOfTags) > 0 || d.BackupSelection.Conditions != nil {
					c.G.Add(&graph.Node{ID: id, Props: map[string]any{"selectsByTag": true}})
				}
			}
		}
	}
}

func collectCloudTrail(ctx context.Context, c *Ctx, region string) {
	cli := cloudtrail.NewFromConfig(c.Cfg(region))
	out, err := cli.DescribeTrails(ctx, &cloudtrail.DescribeTrailsInput{})
	if !c.ok(err, "DescribeTrails", region) {
		return
	}
	for _, t := range out.TrailList {
		if aws.ToString(t.HomeRegion) != region {
			continue // multi-region trails are listed in every region: keep their home copy
		}
		id := aws.ToString(t.TrailARN)
		c.node(id, "cloudtrail:trail", aws.ToString(t.Name), region, nil, map[string]any{
			"multiRegion": aws.ToBool(t.IsMultiRegionTrail), "organization": aws.ToBool(t.IsOrganizationTrail),
			"logValidation": aws.ToBool(t.LogFileValidationEnabled), "bucket": aws.ToString(t.S3BucketName),
		})
		if b := aws.ToString(t.S3BucketName); b != "" {
			c.G.Link(id, "arn:"+c.Partition+":s3:::"+b, graph.LogsTo, "", nil)
		}
		if lg := strings.TrimSuffix(aws.ToString(t.CloudWatchLogsLogGroupArn), ":*"); lg != "" {
			c.G.Link(id, lg, graph.LogsTo, "", nil)
		}
	}
}
