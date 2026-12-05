package view

import (
	"net/url"
	"strings"

	"archanalyser/internal/graph"
)

// ConsoleURL returns the AWS console page of a resource, when known.
func ConsoleURL(n *graph.Node, t string) string {
	if !strings.HasPrefix(n.ID, "arn:aws:") || n.Props["stub"] == true {
		return ""
	}
	parts := strings.SplitN(n.ID, ":", 6)
	if len(parts) != 6 {
		return ""
	}
	r, acct, res := parts[3], parts[4], parts[5]
	after := func(sep string) string {
		if i := strings.LastIndex(res, sep); i >= 0 {
			return res[i+len(sep):]
		}
		return res
	}
	host := "https://" + r + ".console.aws.amazon.com"
	q := "?region=" + r
	esc := url.PathEscape
	switch t {
	case "ecs:service":
		p := strings.Split(strings.TrimPrefix(res, "service/"), "/")
		if len(p) == 2 {
			return host + "/ecs/v2/clusters/" + esc(p[0]) + "/services/" + esc(p[1]) + "/health" + q
		}
	case "ecs:cluster":
		return host + "/ecs/v2/clusters/" + esc(after("/")) + "/services" + q
	case "lambda:function":
		return host + "/lambda/home" + q + "#/functions/" + esc(strings.Split(strings.TrimPrefix(res, "function:"), ":")[0])
	case "elbv2:load-balancer":
		return host + "/ec2/home" + q + "#LoadBalancer:loadBalancerArn=" + url.QueryEscape(n.ID)
	case "elbv2:target-group":
		return host + "/ec2/home" + q + "#TargetGroup:targetGroupArn=" + url.QueryEscape(n.ID)
	case "ec2:security-group":
		return host + "/ec2/home" + q + "#SecurityGroup:groupId=" + esc(after("/"))
	case "ec2:instance":
		return host + "/ec2/home" + q + "#InstanceDetails:instanceId=" + esc(after("/"))
	case "ec2:vpc":
		return "https://" + r + ".console.aws.amazon.com/vpcconsole/home" + q + "#VpcDetails:VpcId=" + esc(after("/"))
	case "ec2:subnet":
		return "https://" + r + ".console.aws.amazon.com/vpcconsole/home" + q + "#SubnetDetails:subnetId=" + esc(after("/"))
	case "ec2:nat-gateway":
		return "https://" + r + ".console.aws.amazon.com/vpcconsole/home" + q + "#NatGatewayDetails:natGatewayId=" + esc(after("/"))
	case "ec2:vpc-endpoint":
		return "https://" + r + ".console.aws.amazon.com/vpcconsole/home" + q + "#EndpointDetails:vpcEndpointId=" + esc(after("/"))
	case "rds:instance":
		return host + "/rds/home" + q + "#database:id=" + esc(after(":")) + ";is-cluster=false"
	case "rds:cluster":
		return host + "/rds/home" + q + "#database:id=" + esc(after(":")) + ";is-cluster=true"
	case "dynamodb:table":
		return host + "/dynamodbv2/home" + q + "#table?name=" + url.QueryEscape(after("/"))
	case "s3:bucket":
		return "https://s3.console.aws.amazon.com/s3/buckets/" + esc(res)
	case "sqs:queue":
		return host + "/sqs/v3/home" + q + "#/queues/" + url.QueryEscape("https://sqs."+r+".amazonaws.com/"+acct+"/"+res)
	case "sns:topic":
		return host + "/sns/v3/home" + q + "#/topic/" + n.ID
	case "cloudfront:distribution":
		return "https://us-east-1.console.aws.amazon.com/cloudfront/v4/home#/distributions/" + esc(after("/"))
	case "iam:role":
		return "https://us-east-1.console.aws.amazon.com/iam/home#/roles/details/" + esc(after("/"))
	case "kms:key":
		return host + "/kms/home" + q + "#/kms/keys/" + esc(after("/"))
	case "secretsmanager:secret":
		return host + "/secretsmanager/secret?name=" + url.QueryEscape(n.Name) + "&region=" + r
	case "ssm:parameter":
		return host + "/systems-manager/parameters/" + esc(strings.TrimPrefix(res, "parameter/")) + "/description" + q
	case "logs:log-group":
		return host + "/cloudwatch/home" + q + "#logsV2:log-groups/log-group/" + strings.ReplaceAll(url.QueryEscape(strings.TrimSuffix(strings.TrimPrefix(res, "log-group:"), ":*")), "%", "$25")
	case "cloudwatch:alarm":
		return host + "/cloudwatch/home" + q + "#alarmsV2:alarm/" + esc(after(":"))
	case "route53:hosted-zone":
		return "https://us-east-1.console.aws.amazon.com/route53/v2/hostedzones#ListRecordSets/" + esc(after("/"))
	case "acm:certificate":
		return host + "/acm/home" + q + "#/certificates/" + esc(after("/"))
	case "apigateway:rest-api":
		id := after("/")
		return host + "/apigateway/main/apis/" + esc(id) + "/resources?api=" + esc(id) + "&region=" + r
	case "events:rule":
		p := strings.Split(strings.TrimPrefix(res, "rule/"), "/")
		bus, name := "default", p[len(p)-1]
		if len(p) == 2 {
			bus = p[0]
		}
		return host + "/events/home" + q + "#/eventbus/" + esc(bus) + "/rules/" + esc(name)
	case "ecr:repository":
		return host + "/ecr/repositories/private/" + acct + "/" + esc(strings.TrimPrefix(res, "repository/")) + q
	case "wafv2:web-acl":
		return host + "/wafv2/homev2/web-acls" + q
	}
	return ""
}
