package collect

import (
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	kmst "github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"archanalyser/internal/graph"
)

func collectKMS(ctx context.Context, c *Ctx, region string) {
	cli := kms.NewFromConfig(c.Cfg(region))
	aliases := map[string][]string{}
	for p := kms.NewListAliasesPaginator(cli, &kms.ListAliasesInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListAliases", region) {
			break
		}
		for _, a := range out.Aliases {
			if k := aws.ToString(a.TargetKeyId); k != "" {
				aliases[k] = append(aliases[k], aws.ToString(a.AliasName))
			}
		}
	}
	for p := kms.NewListKeysPaginator(cli, &kms.ListKeysInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListKeys", region) {
			return
		}
		for _, k := range out.Keys {
			id := aws.ToString(k.KeyArn)
			keyID := aws.ToString(k.KeyId)
			props := map[string]any{"keyId": keyID, "aliases": aliases[keyID]}
			name := keyID
			if len(aliases[keyID]) > 0 {
				name = aliases[keyID][0]
			}
			if d, err := cli.DescribeKey(ctx, &kms.DescribeKeyInput{KeyId: k.KeyId}); c.ok(err, "DescribeKey", region) && d.KeyMetadata != nil {
				m := d.KeyMetadata
				props["manager"] = string(m.KeyManager)
				props["state"] = string(m.KeyState)
				props["spec"] = string(m.KeySpec)
				props["usage"] = string(m.KeyUsage)
				props["description"] = aws.ToString(m.Description)
				if m.KeyManager == kmst.KeyManagerTypeCustomer && m.KeySpec == kmst.KeySpecSymmetricDefault && m.KeyState == kmst.KeyStateEnabled {
					if r, err := cli.GetKeyRotationStatus(ctx, &kms.GetKeyRotationStatusInput{KeyId: k.KeyId}); c.ok(err, "GetKeyRotationStatus", region) {
						props["rotation"] = r.KeyRotationEnabled
					}
				}
			}
			c.node(id, "kms:key", name, region, nil, props)
		}
	}
}

func collectSecrets(ctx context.Context, c *Ctx, region string) {
	sm := secretsmanager.NewFromConfig(c.Cfg(region))
	for p := secretsmanager.NewListSecretsPaginator(sm, &secretsmanager.ListSecretsInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "ListSecrets", region) {
			break
		}
		for _, s := range out.SecretList {
			id := aws.ToString(s.ARN)
			tags := map[string]string{}
			for _, t := range s.Tags {
				tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
			}
			props := map[string]any{"rotation": aws.ToBool(s.RotationEnabled)}
			if s.LastAccessedDate != nil {
				props["lastAccessed"] = s.LastAccessedDate.UTC().Format(time.DateOnly)
			}
			c.node(id, "secretsmanager:secret", aws.ToString(s.Name), region, tags, props)
			if k := aws.ToString(s.KmsKeyId); k != "" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
		}
	}
	ps := ssm.NewFromConfig(c.Cfg(region))
	for p := ssm.NewDescribeParametersPaginator(ps, &ssm.DescribeParametersInput{}); p.HasMorePages(); {
		out, err := p.NextPage(ctx)
		if !c.ok(err, "DescribeParameters", region) {
			return
		}
		for _, prm := range out.Parameters {
			name := aws.ToString(prm.Name)
			id := c.arn("ssm", region, "parameter/"+strings.TrimPrefix(name, "/"))
			c.node(id, "ssm:parameter", name, region, nil, map[string]any{"paramType": string(prm.Type), "tier": string(prm.Tier)})
			if k := aws.ToString(prm.KeyId); k != "" && prm.Type == "SecureString" {
				c.G.Link(id, k, graph.EncryptBy, "", nil)
			}
		}
	}
}

// Statement is a simplified IAM policy statement kept on role nodes.
type Statement struct {
	Effect    string   `json:"effect"`
	Actions   []string `json:"actions"`
	Resources []string `json:"resources"`
	Source    string   `json:"source"`
}

func asList(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// parsePolicy decodes a (possibly URL-encoded) policy document.
func parsePolicy(doc, source string) []Statement {
	if d, err := url.QueryUnescape(doc); err == nil {
		doc = d
	}
	var p struct {
		Statement any `json:"Statement"`
	}
	if json.Unmarshal([]byte(doc), &p) != nil {
		return nil
	}
	var raw []map[string]any
	switch s := p.Statement.(type) {
	case []any:
		for _, e := range s {
			if m, ok := e.(map[string]any); ok {
				raw = append(raw, m)
			}
		}
	case map[string]any:
		raw = append(raw, s)
	}
	var out []Statement
	for _, st := range raw {
		eff, _ := st["Effect"].(string)
		out = append(out, Statement{Effect: eff, Actions: asList(st["Action"]), Resources: asList(st["Resource"]), Source: source})
	}
	return out
}

func trustedBy(doc string) []string {
	if d, err := url.QueryUnescape(doc); err == nil {
		doc = d
	}
	var p struct {
		Statement []struct {
			Principal any `json:"Principal"`
		} `json:"Statement"`
	}
	if json.Unmarshal([]byte(doc), &p) != nil {
		return nil
	}
	var out []string
	for _, st := range p.Statement {
		switch pr := st.Principal.(type) {
		case string:
			out = append(out, pr)
		case map[string]any:
			for _, v := range pr {
				out = append(out, asList(v)...)
			}
		}
	}
	sort.Strings(out)
	return out
}

// collectIAMRoles reads the roles used by the collected resources and what their policies allow.
func collectIAMRoles(ctx context.Context, c *Ctx) {
	cli := iam.NewFromConfig(c.Cfg(c.Home))
	if out, err := cli.ListAccountAliases(ctx, &iam.ListAccountAliasesInput{}); c.ok(err, "ListAccountAliases", "") && len(out.AccountAliases) > 0 {
		c.G.Add(&graph.Node{ID: "account:" + c.Account, Type: "aws:account", Name: out.AccountAliases[0], Account: c.Account})
	}
	for _, arn := range c.usedRoles() {
		parts := strings.Split(arn, ":")
		if len(parts) < 6 || parts[4] != c.Account {
			continue // role in another account: cannot be read from here
		}
		name := lastPart(arn, "/")
		r, err := cli.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(name)})
		if !c.ok(err, "GetRole", "") || r.Role == nil {
			c.node(arn, "iam:role", name, "", nil, nil)
			continue
		}
		props := map[string]any{"trustedBy": trustedBy(aws.ToString(r.Role.AssumeRolePolicyDocument)), "path": aws.ToString(r.Role.Path)}
		if r.Role.RoleLastUsed != nil && r.Role.RoleLastUsed.LastUsedDate != nil {
			props["lastUsed"] = r.Role.RoleLastUsed.LastUsedDate.UTC().Format(time.DateOnly)
		}
		tags := map[string]string{}
		for _, t := range r.Role.Tags {
			tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
		var statements []Statement
		var managedNames []string
		if ap, err := cli.ListAttachedRolePolicies(ctx, &iam.ListAttachedRolePoliciesInput{RoleName: aws.String(name)}); c.ok(err, "ListAttachedRolePolicies", "") {
			for _, p := range ap.AttachedPolicies {
				pa := aws.ToString(p.PolicyArn)
				managedNames = append(managedNames, aws.ToString(p.PolicyName))
				if strings.HasPrefix(pa, "arn:"+c.Partition+":iam::aws:policy/") {
					continue // AWS managed policies are known by name
				}
				gp, err := cli.GetPolicy(ctx, &iam.GetPolicyInput{PolicyArn: aws.String(pa)})
				if !c.ok(err, "GetPolicy", "") || gp.Policy == nil {
					continue
				}
				pv, err := cli.GetPolicyVersion(ctx, &iam.GetPolicyVersionInput{PolicyArn: aws.String(pa), VersionId: gp.Policy.DefaultVersionId})
				if c.ok(err, "GetPolicyVersion", "") && pv.PolicyVersion != nil {
					statements = append(statements, parsePolicy(aws.ToString(pv.PolicyVersion.Document), aws.ToString(p.PolicyName))...)
				}
			}
		}
		if ip, err := cli.ListRolePolicies(ctx, &iam.ListRolePoliciesInput{RoleName: aws.String(name)}); c.ok(err, "ListRolePolicies", "") {
			for _, pn := range ip.PolicyNames {
				if rp, err := cli.GetRolePolicy(ctx, &iam.GetRolePolicyInput{RoleName: aws.String(name), PolicyName: aws.String(pn)}); c.ok(err, "GetRolePolicy", "") {
					statements = append(statements, parsePolicy(aws.ToString(rp.PolicyDocument), pn+" (inline)")...)
				}
			}
		}
		props["managedPolicies"] = managedNames
		props["statements"] = statements
		c.node(arn, "iam:role", name, "", tags, props)
		for _, st := range statements {
			if st.Effect != "Allow" {
				continue
			}
			label := strings.Join(st.Actions, ", ")
			if len(label) > 120 {
				label = label[:117] + "..."
			}
			for _, res := range st.Resources {
				if res == "*" {
					continue
				}
				c.G.Link(arn, "pattern:"+res, graph.CanAccess, label, nil)
			}
		}
	}
}
