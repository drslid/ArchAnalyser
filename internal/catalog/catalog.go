// Package catalog maps AWS SDK operations to IAM actions and explains, for each action,
// what it lets ArchAnalyser show. It also builds the minimal read-only policy.
package catalog

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
)

//go:embed managed.json
var managedJSON []byte

// Info explains one IAM action.
type Info struct {
	Feature string            `json:"feature"`
	Text    map[string]string `json:"text"` // language -> what the permission lets the tool show
}

// SDK service IDs (aws-sdk-go-v2 ServiceID) to IAM action prefixes.
var prefixes = map[string]string{
	"EC2": "ec2", "Elastic Load Balancing v2": "elasticloadbalancing", "Elastic Load Balancing": "elasticloadbalancing",
	"ECS": "ecs", "ECR": "ecr", "Lambda": "lambda", "API Gateway": "apigateway", "ApiGatewayV2": "apigateway",
	"CloudFront": "cloudfront", "WAFV2": "wafv2", "ACM": "acm", "Route 53": "route53", "RDS": "rds",
	"DynamoDB": "dynamodb", "S3": "s3", "SQS": "sqs", "SNS": "sns", "ElastiCache": "elasticache",
	"EFS": "elasticfilesystem", "KMS": "kms", "Secrets Manager": "secretsmanager", "SSM": "ssm", "IAM": "iam",
	"CloudWatch Logs": "logs", "CloudWatch": "cloudwatch", "EventBridge": "events", "Backup": "backup",
	"CloudTrail": "cloudtrail", "Auto Scaling": "autoscaling", "Application Auto Scaling": "application-autoscaling",
	"EKS": "eks", "STS": "sts", "Resource Groups Tagging API": "tag",
}

// Operations whose IAM action name differs from the API operation name.
var exceptions = map[string]string{
	"S3/ListBuckets":                        "s3:ListAllMyBuckets",
	"S3/GetBucketEncryption":                "s3:GetEncryptionConfiguration",
	"S3/GetPublicAccessBlock":               "s3:GetBucketPublicAccessBlock",
	"S3/GetBucketNotificationConfiguration": "s3:GetBucketNotification",
}

// ActionFor returns the IAM action checked by AWS for an SDK operation.
func ActionFor(service, op string) string {
	if a, ok := exceptions[service+"/"+op]; ok {
		return a
	}
	p, ok := prefixes[service]
	if !ok {
		p = strings.ToLower(strings.ReplaceAll(service, " ", ""))
	}
	if p == "apigateway" {
		return "apigateway:GET" // every read of API Gateway (v1 and v2) is authorised as GET
	}
	return p + ":" + op
}

// IsGlobal tells whether an action targets a global service (no region).
func IsGlobal(action string) bool {
	for _, p := range []string{"iam:", "cloudfront:", "route53:", "s3:ListAllMyBuckets", "sts:"} {
		if strings.HasPrefix(action, p) {
			return true
		}
	}
	return false
}

func t(feature, en, fr string) Info {
	return Info{Feature: feature, Text: map[string]string{"en": en, "fr": fr}}
}

// Actions lists every action the collectors use, with what it shows.
var Actions = map[string]Info{
	"sts:GetCallerIdentity":                               t("identity", "Identify the scanned account and the identity used.", "Identifier le compte analysé et l'identité utilisée."),
	"iam:ListAccountAliases":                              t("identity", "Show the account alias next to its number.", "Afficher l'alias du compte à côté de son numéro."),
	"ec2:DescribeRegions":                                 t("network", "List the regions enabled in the account.", "Lister les régions activées dans le compte."),
	"ec2:DescribeVpcs":                                    t("network", "Draw the VPCs and their address ranges.", "Dessiner les VPC et leurs plages d'adresses."),
	"ec2:DescribeSubnets":                                 t("network", "Place resources in their subnets and availability zones.", "Placer les ressources dans leurs sous-réseaux et zones de disponibilité."),
	"ec2:DescribeRouteTables":                             t("network", "Tell public from private subnets and show where traffic leaves the VPC.", "Distinguer sous-réseaux publics et privés, et voir par où le trafic sort du VPC."),
	"ec2:DescribeInternetGateways":                        t("network", "Show the Internet gateways of each VPC.", "Afficher les passerelles Internet de chaque VPC."),
	"ec2:DescribeNatGateways":                             t("network", "Show NAT gateways used by private subnets to reach the Internet.", "Afficher les passerelles NAT utilisées par les sous-réseaux privés pour sortir sur Internet."),
	"ec2:DescribeVpcEndpoints":                            t("network", "Show private access to AWS services (VPC endpoints).", "Afficher les accès privés aux services AWS (endpoints de VPC)."),
	"ec2:DescribeVpcPeeringConnections":                   t("network", "Show links between VPCs and to other accounts (peering).", "Afficher les liaisons entre VPC et vers d'autres comptes (peering)."),
	"ec2:DescribeTransitGatewayAttachments":               t("network", "Show attachments to a Transit Gateway.", "Afficher les rattachements à un Transit Gateway."),
	"ec2:DescribeVpnConnections":                          t("network", "Show site-to-site VPN connections.", "Afficher les VPN site à site."),
	"ec2:DescribeSecurityGroups":                          t("security-groups", "Read security group rules to build the network flow matrix.", "Lire les règles des security groups pour construire la matrice des flux réseau."),
	"ec2:DescribeManagedPrefixLists":                      t("security-groups", "Name the prefix lists used in rules (e.g. CloudFront origin-facing).", "Nommer les listes de préfixes utilisées dans les règles (ex. CloudFront vers origine)."),
	"ec2:DescribeNetworkAcls":                             t("security-groups", "Read network ACLs of subnets.", "Lire les ACL réseau des sous-réseaux."),
	"ec2:DescribeNetworkInterfaces":                       t("network", "Link IP addresses and security groups to the resources that use them.", "Relier adresses IP et security groups aux ressources qui les utilisent."),
	"ec2:DescribeInstances":                               t("compute", "List EC2 instances, their network and role.", "Lister les instances EC2, leur réseau et leur rôle."),
	"ec2:DescribeAddresses":                               t("network", "List Elastic IPs and spot unused ones.", "Lister les IP élastiques et repérer celles qui ne servent pas."),
	"elasticloadbalancing:DescribeLoadBalancers":          t("load-balancing", "List load balancers (ALB, NLB, classic).", "Lister les load balancers (ALB, NLB, classiques)."),
	"elasticloadbalancing:DescribeListeners":              t("load-balancing", "Show ports and certificates of each load balancer.", "Afficher les ports et certificats de chaque load balancer."),
	"elasticloadbalancing:DescribeRules":                  t("load-balancing", "Show which host or path goes to which target group.", "Voir quelle adresse ou quel chemin mène à quel target group."),
	"elasticloadbalancing:DescribeTargetGroups":           t("load-balancing", "List target groups and their health checks.", "Lister les target groups et leurs contrôles de santé."),
	"elasticloadbalancing:DescribeTargetHealth":           t("load-balancing", "Show the targets behind each target group and whether they are healthy.", "Voir les cibles de chaque target group et si elles sont saines."),
	"elasticloadbalancing:DescribeTags":                   t("load-balancing", "Read load balancer tags (program, environment).", "Lire les tags des load balancers (programme, environnement)."),
	"ecs:ListClusters":                                    t("containers", "List ECS clusters.", "Lister les clusters ECS."),
	"ecs:DescribeClusters":                                t("containers", "Read ECS cluster details and tags.", "Lire le détail et les tags des clusters ECS."),
	"ecs:ListServices":                                    t("containers", "List ECS services.", "Lister les services ECS."),
	"ecs:DescribeServices":                                t("containers", "Read services: load balancers, network, counts.", "Lire les services : load balancers, réseau, nombre de tâches."),
	"ecs:DescribeTaskDefinition":                          t("containers", "Read containers: images, ports, roles, variable names, secret references, logs.", "Lire les conteneurs : images, ports, rôles, noms des variables, références de secrets, logs."),
	"ecs:ListTasks":                                       t("containers", "List running tasks.", "Lister les tâches en cours."),
	"ecs:DescribeTasks":                                   t("containers", "Link running tasks to their IP addresses and target groups.", "Relier les tâches en cours à leurs adresses IP et à leurs target groups."),
	"ecr:DescribeRepositories":                            t("containers", "List image repositories used by containers.", "Lister les dépôts d'images utilisés par les conteneurs."),
	"lambda:ListFunctions":                                t("functions", "List Lambda functions, their network and role.", "Lister les fonctions Lambda, leur réseau et leur rôle."),
	"lambda:GetPolicy":                                    t("functions", "See what triggers each function (API, bucket, schedule…).", "Voir ce qui déclenche chaque fonction (API, bucket, planification…)."),
	"lambda:ListEventSourceMappings":                      t("functions", "See queues and streams read by functions.", "Voir les files et flux lus par les fonctions."),
	"lambda:ListFunctionUrlConfigs":                       t("functions", "Spot functions exposed by a public URL.", "Repérer les fonctions exposées par une URL publique."),
	"apigateway:GET":                                      t("apis", "Read API Gateway APIs, stages, routes, integrations and domains.", "Lire les API Gateway : étapes, routes, intégrations et domaines."),
	"cloudfront:ListDistributions":                        t("edge", "Read CloudFront distributions: domains, origins, WAF, certificate.", "Lire les distributions CloudFront : domaines, origines, WAF, certificat."),
	"wafv2:ListWebACLs":                                   t("waf", "List WAF web ACLs.", "Lister les ACL WAF."),
	"wafv2:GetWebACL":                                     t("waf", "Read WAF rules (managed rules, rate limits, IP lists).", "Lire les règles WAF (règles gérées, limites de débit, listes d'IP)."),
	"wafv2:ListResourcesForWebACL":                        t("waf", "See which load balancers and APIs a WAF protects.", "Voir quels load balancers et quelles API un WAF protège."),
	"acm:ListCertificates":                                t("certificates", "List TLS certificates.", "Lister les certificats TLS."),
	"acm:DescribeCertificate":                             t("certificates", "Read certificate domains, expiry date and usage.", "Lire les domaines, la date d'expiration et l'usage des certificats."),
	"route53:ListHostedZones":                             t("dns", "List DNS zones hosted in the account.", "Lister les zones DNS hébergées dans le compte."),
	"route53:ListResourceRecordSets":                      t("dns", "Link DNS names to CloudFront, load balancers and APIs.", "Relier les noms DNS à CloudFront, aux load balancers et aux API."),
	"rds:DescribeDBInstances":                             t("databases", "List databases, engines, versions, network and encryption.", "Lister les bases, moteurs, versions, réseau et chiffrement."),
	"rds:DescribeDBClusters":                              t("databases", "List Aurora clusters.", "Lister les clusters Aurora."),
	"dynamodb:ListTables":                                 t("databases", "List DynamoDB tables.", "Lister les tables DynamoDB."),
	"dynamodb:DescribeTable":                              t("databases", "Read table settings (billing, encryption, streams) without reading data.", "Lire les réglages des tables (facturation, chiffrement, flux) sans lire les données."),
	"s3:ListAllMyBuckets":                                 t("storage", "List S3 buckets.", "Lister les buckets S3."),
	"s3:GetBucketLocation":                                t("storage", "Find each bucket's region.", "Trouver la région de chaque bucket."),
	"s3:GetEncryptionConfiguration":                       t("storage", "Check bucket encryption.", "Vérifier le chiffrement des buckets."),
	"s3:GetBucketPublicAccessBlock":                       t("storage", "Check that public access is blocked.", "Vérifier que l'accès public est bloqué."),
	"s3:GetBucketPolicyStatus":                            t("storage", "Detect public buckets.", "Détecter les buckets publics."),
	"s3:GetBucketNotification":                            t("storage", "See what a bucket triggers (Lambda, queue, topic).", "Voir ce qu'un bucket déclenche (Lambda, file, sujet)."),
	"s3:GetBucketTagging":                                 t("storage", "Read bucket tags (program, environment).", "Lire les tags des buckets (programme, environnement)."),
	"sqs:ListQueues":                                      t("messaging", "List SQS queues.", "Lister les files SQS."),
	"sqs:GetQueueAttributes":                              t("messaging", "Read queue settings (dead-letter queue, encryption) without reading messages.", "Lire les réglages des files (file d'erreurs, chiffrement) sans lire les messages."),
	"sns:ListTopics":                                      t("messaging", "List SNS topics.", "Lister les sujets SNS."),
	"sns:ListSubscriptions":                               t("messaging", "See who receives each topic (queue, function, e-mail, URL).", "Voir qui reçoit chaque sujet (file, fonction, e-mail, URL)."),
	"elasticache:DescribeCacheClusters":                   t("databases", "List ElastiCache clusters.", "Lister les clusters ElastiCache."),
	"elasticfilesystem:DescribeFileSystems":               t("storage", "List EFS file systems.", "Lister les systèmes de fichiers EFS."),
	"elasticfilesystem:DescribeMountTargets":              t("storage", "Place EFS mount points in subnets.", "Placer les points de montage EFS dans les sous-réseaux."),
	"elasticfilesystem:DescribeMountTargetSecurityGroups": t("storage", "Read security groups of EFS mount points.", "Lire les security groups des points de montage EFS."),
	"kms:ListKeys":                                        t("encryption", "List encryption keys.", "Lister les clés de chiffrement."),
	"kms:ListAliases":                                     t("encryption", "Show key aliases.", "Afficher les alias des clés."),
	"kms:DescribeKey":                                     t("encryption", "Read key type and manager (AWS or customer).", "Lire le type de clé et qui la gère (AWS ou client)."),
	"kms:GetKeyRotationStatus":                            t("encryption", "Check automatic key rotation.", "Vérifier la rotation automatique des clés."),
	"secretsmanager:ListSecrets":                          t("secrets", "List secret names, rotation and key (never their values).", "Lister les noms des secrets, leur rotation et leur clé (jamais leur valeur)."),
	"ssm:DescribeParameters":                              t("secrets", "List parameter names (never their values).", "Lister les noms des paramètres (jamais leur valeur)."),
	"iam:GetRole":                                         t("identities", "Read roles used by services and who can assume them.", "Lire les rôles utilisés par les services et qui peut les assumer."),
	"iam:ListAttachedRolePolicies":                        t("identities", "List policies attached to service roles.", "Lister les politiques attachées aux rôles des services."),
	"iam:ListRolePolicies":                                t("identities", "List inline policies of service roles.", "Lister les politiques intégrées des rôles des services."),
	"iam:GetRolePolicy":                                   t("identities", "Read inline policies to know what each service may access.", "Lire les politiques intégrées pour savoir à quoi chaque service a accès."),
	"iam:GetPolicy":                                       t("identities", "Read managed policies attached to roles.", "Lire les politiques gérées attachées aux rôles."),
	"iam:GetPolicyVersion":                                t("identities", "Read the content of managed policies.", "Lire le contenu des politiques gérées."),
	"logs:DescribeLogGroups":                              t("logs", "List log groups, retention and encryption.", "Lister les groupes de logs, leur rétention et leur chiffrement."),
	"cloudwatch:DescribeAlarms":                           t("alarms", "List alarms and the resources they watch.", "Lister les alarmes et les ressources surveillées."),
	"events:ListRules":                                    t("events", "List EventBridge rules and schedules.", "Lister les règles et planifications EventBridge."),
	"events:ListTargetsByRule":                            t("events", "See what each rule triggers.", "Voir ce que déclenche chaque règle."),
	"backup:ListBackupPlans":                              t("backup", "List AWS Backup plans.", "Lister les plans AWS Backup."),
	"backup:ListBackupSelections":                         t("backup", "List what each backup plan protects.", "Lister ce que protège chaque plan de sauvegarde."),
	"backup:GetBackupSelection":                           t("backup", "Read the resources selected by a backup plan.", "Lire les ressources sélectionnées par un plan de sauvegarde."),
	"cloudtrail:DescribeTrails":                           t("audit", "Check that API activity is recorded (CloudTrail).", "Vérifier que l'activité des API est journalisée (CloudTrail)."),
	"autoscaling:DescribeAutoScalingGroups":               t("compute", "List Auto Scaling groups and their target groups.", "Lister les groupes Auto Scaling et leurs target groups."),
	"application-autoscaling:DescribeScalableTargets":     t("containers", "Read minimum and maximum task counts of services.", "Lire le nombre minimal et maximal de tâches des services."),
	"eks:ListClusters":                                    t("kubernetes", "List EKS clusters.", "Lister les clusters EKS."),
	"eks:DescribeCluster":                                 t("kubernetes", "Read EKS cluster network, version and endpoint exposure.", "Lire le réseau, la version et l'exposition des clusters EKS."),
	"tag:GetResources":                                    t("tags", "Read the tags of every resource (program, environment, owner) and spot untagged ones.", "Lire les tags de toutes les ressources (programme, environnement, propriétaire) et repérer celles qui n'en ont pas."),
	"ce:GetCostAndUsage":                                  t("costs", "Show the monthly cost by program and service, only on connections where costs are enabled (Cost Explorer bills 0.01 USD per request).", "Afficher le coût mensuel par programme et par service, seulement sur les connexions où les coûts sont activés (Cost Explorer facture 0,01 $ par requête)."),
}

type managedPolicy struct {
	ARN     string   `json:"arn"`
	Version string   `json:"version"`
	Actions []string `json:"actions"`
}

var managed = func() map[string]managedPolicy {
	m := map[string]managedPolicy{}
	if err := json.Unmarshal(managedJSON, &m); err != nil {
		panic(err)
	}
	return m
}()

// CoveredBy lists the recommended managed policies that allow the action.
func CoveredBy(action string) []string {
	var out []string
	for name, p := range managed {
		for _, pat := range p.Actions {
			if match(strings.ToLower(pat), strings.ToLower(action)) {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// match implements IAM wildcard matching ('*' and '?').
func match(pat, s string) bool {
	if pat == "" {
		return s == ""
	}
	switch pat[0] {
	case '*':
		for i := 0; i <= len(s); i++ {
			if match(pat[1:], s[i:]) {
				return true
			}
		}
		return false
	case '?':
		return s != "" && match(pat[1:], s[1:])
	default:
		return s != "" && pat[0] == s[0] && match(pat[1:], s[1:])
	}
}

// ManagedPolicyARNs returns the recommended managed policies (SecurityAudit + ViewOnlyAccess).
func ManagedPolicyARNs() []string {
	var out []string
	for _, p := range managed {
		out = append(out, p.ARN)
	}
	sort.Strings(out)
	return out
}

// Describe returns the explanation of an action in a language (English fallback).
func Describe(action, lang string) (feature, text string) {
	info, ok := Actions[action]
	if !ok {
		return "other", action
	}
	if s, ok := info.Text[lang]; ok {
		return info.Feature, s
	}
	return info.Feature, info.Text["en"]
}

// AllActions returns every action the collectors may call, sorted.
func AllActions() []string {
	out := make([]string, 0, len(Actions))
	for a := range Actions {
		if a == "sts:GetCallerIdentity" {
			continue // always allowed, no policy needed
		}
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// PolicyJSON returns an IAM policy document allowing the given actions on all resources.
func PolicyJSON(actions []string) string {
	sorted := append([]string(nil), actions...)
	sort.Strings(sorted)
	doc := map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Sid": "ArchAnalyserReadOnly", "Effect": "Allow", "Action": sorted, "Resource": "*",
		}},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}
