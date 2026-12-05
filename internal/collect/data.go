package collect

import (
	"context"
	"encoding/json"
	"net/url"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/efs"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdst "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqst "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"archanalyser/internal/graph"
)

func rdsTags(ts []rdst.Tag) map[string]string {
	if len(ts) == 0 {
		return nil
	}
	m := map[string]string{}
	for _, t := range ts {
		m[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	return m
}

func collectRDS(ctx context.Context, c *Ctx, region string) {
	cli := rds.NewFromConfig(c.Cfg(region))
	for p := rds.NewDescribeDBClustersPaginator(cli, &rds.DescribeDBClustersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeDBClusters", region) {
			break
		}
		for _, cl := range out.DBClusters {
			id := aws.ToString(cl.DBClusterArn)
			c.node(id, "rds:cluster", aws.ToString(cl.DBClusterIdentifier), region, rdsTags(cl.TagList), map[string]any{
				"engine": aws.ToString(cl.Engine), "version": aws.ToString(cl.EngineVersion), "multiAz": aws.ToBool(cl.MultiAZ),
				"encrypted": aws.ToBool(cl.StorageEncrypted), "endpoint": aws.ToString(cl.Endpoint), "port": aws.ToInt32(cl.Port),
				"backupRetention": aws.ToInt32(cl.BackupRetentionPeriod), "deletionProtection": aws.ToBool(cl.DeletionProtection),
			})
			for _, sg := range cl.VpcSecurityGroups {
				c.G.Link(id, c.sgARN(region, "", aws.ToString(sg.VpcSecurityGroupId)), graph.HasSG, "", nil)
			}
			if k := aws.ToString(cl.KmsKeyId); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
			for _, ep := range []string{aws.ToString(cl.Endpoint), aws.ToString(cl.ReaderEndpoint)} {
				if ep != "" {
					c.G.Link(c.host(ep), id, graph.Alias, "", nil)
				}
			}
		}
	}
	for p := rds.NewDescribeDBInstancesPaginator(cli, &rds.DescribeDBInstancesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeDBInstances", region) {
			return
		}
		for _, db := range out.DBInstances {
			id := aws.ToString(db.DBInstanceArn)
			props := map[string]any{
				"engine": aws.ToString(db.Engine), "version": aws.ToString(db.EngineVersion), "class": aws.ToString(db.DBInstanceClass),
				"multiAz": aws.ToBool(db.MultiAZ), "public": aws.ToBool(db.PubliclyAccessible), "encrypted": aws.ToBool(db.StorageEncrypted),
				"backupRetention": aws.ToInt32(db.BackupRetentionPeriod), "deletionProtection": aws.ToBool(db.DeletionProtection),
				"status": aws.ToString(db.DBInstanceStatus),
			}
			if db.Endpoint != nil {
				props["endpoint"] = aws.ToString(db.Endpoint.Address)
				props["port"] = aws.ToInt32(db.Endpoint.Port)
				c.G.Link(c.host(aws.ToString(db.Endpoint.Address)), id, graph.Alias, "", nil)
			}
			c.node(id, "rds:instance", aws.ToString(db.DBInstanceIdentifier), region, rdsTags(db.TagList), props)
			if db.DBSubnetGroup != nil {
				for _, s := range db.DBSubnetGroup.Subnets {
					c.G.Link(id, c.arn("ec2", region, "subnet/"+aws.ToString(s.SubnetIdentifier)), graph.InSubnet, "", nil)
				}
			}
			for _, sg := range db.VpcSecurityGroups {
				c.G.Link(id, c.sgARN(region, "", aws.ToString(sg.VpcSecurityGroupId)), graph.HasSG, "", nil)
			}
			if k := aws.ToString(db.KmsKeyId); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
			if cl := aws.ToString(db.DBClusterIdentifier); cl != "" {
				c.G.Link(c.arn("rds", region, "cluster:"+cl), id, graph.Contains, "", nil)
			}
		}
	}
}

func collectDynamoDB(ctx context.Context, c *Ctx, region string) {
	cli := dynamodb.NewFromConfig(c.Cfg(region))
	for p := dynamodb.NewListTablesPaginator(cli, &dynamodb.ListTablesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListTables", region) {
			return
		}
		for _, name := range out.TableNames {
			d, err := cli.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(name)})
			if !c.ok(err, "DescribeTable", region) || d.Table == nil {
				continue
			}
			t := d.Table
			id := aws.ToString(t.TableArn)
			props := map[string]any{"items": aws.ToInt64(t.ItemCount), "sizeBytes": aws.ToInt64(t.TableSizeBytes), "deletionProtection": aws.ToBool(t.DeletionProtectionEnabled)}
			if t.BillingModeSummary != nil {
				props["billing"] = string(t.BillingModeSummary.BillingMode)
			}
			if t.SSEDescription != nil {
				props["sse"] = string(t.SSEDescription.SSEType)
				if k := aws.ToString(t.SSEDescription.KMSMasterKeyArn); k != "" {
					c.G.Link(id, k, graph.EncryptBy, "", nil)
				}
			}
			c.node(id, "dynamodb:table", name, region, nil, props)
			if s := aws.ToString(t.LatestStreamArn); s != "" {
				c.G.Add(&graph.Node{ID: s, Type: "dynamodb:stream", Name: name + " stream", Account: c.Account, Region: region})
				c.G.Link(id, s, graph.Contains, "", nil)
			}
		}
	}
}

func collectS3(ctx context.Context, c *Ctx, region string) {
	cli := s3.NewFromConfig(c.Cfg(region))
	var buckets []struct{ name, region string }
	for p := s3.NewListBucketsPaginator(cli, &s3.ListBucketsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListBuckets", region) {
			return
		}
		for _, b := range out.Buckets {
			buckets = append(buckets, struct{ name, region string }{aws.ToString(b.Name), aws.ToString(b.BucketRegion)})
		}
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, b := range buckets {
		wg.Add(1)
		sem <- struct{}{}
		go func(name, br string) {
			defer wg.Done()
			defer func() { <-sem }()
			describeBucket(ctx, c, cli, name, br)
		}(b.name, b.region)
	}
	wg.Wait()
}

func describeBucket(ctx context.Context, c *Ctx, home *s3.Client, name, br string) {
	if br == "" {
		if loc, err := home.GetBucketLocation(ctx, &s3.GetBucketLocationInput{Bucket: aws.String(name)}); c.ok(err, "GetBucketLocation", c.Home) {
			br = string(loc.LocationConstraint)
		}
		if br == "" {
			br = "us-east-1"
		}
	}
	cli := s3.NewFromConfig(c.Cfg(br))
	id := "arn:" + c.Partition + ":s3:::" + name
	props := map[string]any{}
	if e, err := cli.GetBucketEncryption(ctx, &s3.GetBucketEncryptionInput{Bucket: aws.String(name)}); c.ok(err, "GetBucketEncryption", br) &&
		e.ServerSideEncryptionConfiguration != nil && len(e.ServerSideEncryptionConfiguration.Rules) > 0 {
		if d := e.ServerSideEncryptionConfiguration.Rules[0].ApplyServerSideEncryptionByDefault; d != nil {
			props["encryption"] = string(d.SSEAlgorithm)
			if k := aws.ToString(d.KMSMasterKeyID); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
		}
	}
	if pab, err := cli.GetPublicAccessBlock(ctx, &s3.GetPublicAccessBlockInput{Bucket: aws.String(name)}); c.ok(err, "GetPublicAccessBlock", br) && pab.PublicAccessBlockConfiguration != nil {
		b := pab.PublicAccessBlockConfiguration
		props["publicAccessBlocked"] = aws.ToBool(b.BlockPublicAcls) && aws.ToBool(b.BlockPublicPolicy) && aws.ToBool(b.IgnorePublicAcls) && aws.ToBool(b.RestrictPublicBuckets)
	} else {
		props["publicAccessBlocked"] = false
	}
	if ps, err := cli.GetBucketPolicyStatus(ctx, &s3.GetBucketPolicyStatusInput{Bucket: aws.String(name)}); c.ok(err, "GetBucketPolicyStatus", br) && ps.PolicyStatus != nil {
		props["public"] = aws.ToBool(ps.PolicyStatus.IsPublic)
	}
	if n, err := cli.GetBucketNotificationConfiguration(ctx, &s3.GetBucketNotificationConfigurationInput{Bucket: aws.String(name)}); c.ok(err, "GetBucketNotificationConfiguration", br) {
		for _, l := range n.LambdaFunctionConfigurations {
			c.G.Link(id, aws.ToString(l.LambdaFunctionArn), graph.Triggers, "object event", nil)
		}
		for _, q := range n.QueueConfigurations {
			c.G.Link(id, aws.ToString(q.QueueArn), graph.Triggers, "object event", nil)
		}
		for _, t := range n.TopicConfigurations {
			c.G.Link(id, aws.ToString(t.TopicArn), graph.Triggers, "object event", nil)
		}
		if n.EventBridgeConfiguration != nil {
			props["eventBridge"] = true
		}
	}
	var tags map[string]string
	if tg, err := cli.GetBucketTagging(ctx, &s3.GetBucketTaggingInput{Bucket: aws.String(name)}); c.ok(err, "GetBucketTagging", br) {
		tags = map[string]string{}
		for _, t := range tg.TagSet {
			tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
	}
	c.node(id, "s3:bucket", name, br, tags, props)
	for _, h := range []string{name + ".s3.amazonaws.com", name + ".s3." + br + ".amazonaws.com", name + ".s3-" + br + ".amazonaws.com",
		name + ".s3-website-" + br + ".amazonaws.com", name + ".s3-website." + br + ".amazonaws.com"} {
		c.G.Link(c.host(h), id, graph.Alias, "", nil)
	}
}

func collectSQS(ctx context.Context, c *Ctx, region string) {
	cli := sqs.NewFromConfig(c.Cfg(region))
	for p := sqs.NewListQueuesPaginator(cli, &sqs.ListQueuesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListQueues", region) {
			return
		}
		for _, qurl := range out.QueueUrls {
			a, err := cli.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{QueueUrl: aws.String(qurl), AttributeNames: []sqst.QueueAttributeName{sqst.QueueAttributeNameAll}})
			if !c.ok(err, "GetQueueAttributes", region) {
				continue
			}
			at := a.Attributes
			id := at["QueueArn"]
			if id == "" {
				continue
			}
			props := map[string]any{"fifo": at["FifoQueue"] == "true", "sqsManagedSse": at["SqsManagedSseEnabled"] == "true", "messages": at["ApproximateNumberOfMessages"]}
			if k := at["KmsMasterKeyId"]; k != "" {
				props["kms"] = k
			}
			if rp := at["RedrivePolicy"]; rp != "" {
				var r struct {
					DeadLetterTargetArn string `json:"deadLetterTargetArn"`
				}
				if json.Unmarshal([]byte(rp), &r) == nil && r.DeadLetterTargetArn != "" {
					c.G.Link(id, r.DeadLetterTargetArn, graph.RoutesTo, "dead-letter", nil)
				}
			}
			c.node(id, "sqs:queue", lastPart(qurl, "/"), region, nil, props)
		}
	}
}

func collectSNS(ctx context.Context, c *Ctx, region string) {
	cli := sns.NewFromConfig(c.Cfg(region))
	for p := sns.NewListTopicsPaginator(cli, &sns.ListTopicsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListTopics", region) {
			return
		}
		for _, t := range out.Topics {
			id := aws.ToString(t.TopicArn)
			c.node(id, "sns:topic", lastPart(id, ":"), region, nil, nil)
		}
	}
	counts := map[string]map[string]int{}
	for p := sns.NewListSubscriptionsPaginator(cli, &sns.ListSubscriptionsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListSubscriptions", region) {
			return
		}
		for _, s := range out.Subscriptions {
			topic, proto, ep := aws.ToString(s.TopicArn), aws.ToString(s.Protocol), aws.ToString(s.Endpoint)
			switch proto {
			case "sqs", "lambda", "firehose":
				c.G.Link(topic, ep, graph.Triggers, proto, nil)
			case "http", "https":
				if u, err := url.Parse(ep); err == nil {
					c.G.Link(topic, c.host(u.Hostname()), graph.Triggers, proto, nil)
				}
			default: // e-mail, SMS…: personal data, only counted
				if counts[topic] == nil {
					counts[topic] = map[string]int{}
				}
				counts[topic][proto]++
			}
		}
	}
	for topic, m := range counts {
		c.G.Add(&graph.Node{ID: topic, Props: map[string]any{"otherSubscriptions": m}})
	}
}

func collectElastiCache(ctx context.Context, c *Ctx, region string) {
	cli := elasticache.NewFromConfig(c.Cfg(region))
	for p := elasticache.NewDescribeCacheClustersPaginator(cli, &elasticache.DescribeCacheClustersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeCacheClusters", region) {
			return
		}
		for _, cc := range out.CacheClusters {
			id := aws.ToString(cc.ARN)
			c.node(id, "elasticache:cluster", aws.ToString(cc.CacheClusterId), region, nil, map[string]any{
				"engine": aws.ToString(cc.Engine), "version": aws.ToString(cc.EngineVersion), "nodeType": aws.ToString(cc.CacheNodeType),
				"nodes": aws.ToInt32(cc.NumCacheNodes), "atRestEncryption": aws.ToBool(cc.AtRestEncryptionEnabled), "transitEncryption": aws.ToBool(cc.TransitEncryptionEnabled),
				"replicationGroup": aws.ToString(cc.ReplicationGroupId),
			})
			for _, sg := range cc.SecurityGroups {
				c.G.Link(id, c.sgARN(region, "", aws.ToString(sg.SecurityGroupId)), graph.HasSG, "", nil)
			}
		}
	}
}

func collectEFS(ctx context.Context, c *Ctx, region string) {
	cli := efs.NewFromConfig(c.Cfg(region))
	for p := efs.NewDescribeFileSystemsPaginator(cli, &efs.DescribeFileSystemsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeFileSystems", region) {
			return
		}
		for _, fs := range out.FileSystems {
			id := aws.ToString(fs.FileSystemArn)
			tags := map[string]string{}
			for _, t := range fs.Tags {
				tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
			}
			c.node(id, "efs:file-system", firstNonEmpty(aws.ToString(fs.Name), aws.ToString(fs.FileSystemId)), region, tags, map[string]any{
				"encrypted": aws.ToBool(fs.Encrypted), "performance": string(fs.PerformanceMode),
			})
			if k := aws.ToString(fs.KmsKeyId); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
			mts, err := cli.DescribeMountTargets(ctx, &efs.DescribeMountTargetsInput{FileSystemId: fs.FileSystemId})
			if !c.ok(err, "DescribeMountTargets", region) {
				continue
			}
			for _, mt := range mts.MountTargets {
				c.G.Link(id, c.arn("ec2", region, "subnet/"+aws.ToString(mt.SubnetId)), graph.InSubnet, "", nil)
				if sgs, err := cli.DescribeMountTargetSecurityGroups(ctx, &efs.DescribeMountTargetSecurityGroupsInput{MountTargetId: mt.MountTargetId}); c.ok(err, "DescribeMountTargetSecurityGroups", region) {
					for _, sg := range sgs.SecurityGroups {
						c.G.Link(id, c.sgARN(region, "", sg), graph.HasSG, "", nil)
					}
				}
			}
		}
	}
}
