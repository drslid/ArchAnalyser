package catalog

import (
	"fmt"
	"strings"
)

// ExtraActions lists the actions used by ArchAnalyser that the managed policies do not grant.
func ExtraActions() []string {
	extra := []string{}
	for _, a := range AllActions() {
		if len(CoveredBy(a)) == 0 {
			extra = append(extra, a)
		}
	}
	return extra
}

// RoleName is the name of the read-only role created by the template, in every account.
const RoleName = "ArchAnalyserReadOnly"

// RoleTemplate returns a CloudFormation template creating the read-only role.
// Empty arguments are left as parameters to fill in at deployment.
func RoleTemplate(trustedPrincipal, externalID string) string {
	var b strings.Builder
	b.WriteString(`AWSTemplateFormatVersion: "2010-09-09"
Description: Read-only role for ArchAnalyser (metadata only, no data and no secret values)
Parameters:
  TrustedPrincipal:
    Type: String
    Description: ARN of the identity that runs ArchAnalyser (role or user)
`)
	if trustedPrincipal != "" {
		fmt.Fprintf(&b, "    Default: %s\n", trustedPrincipal)
	}
	b.WriteString(`  ExternalId:
    Type: String
    NoEcho: true
    Description: Shared secret given by ArchAnalyser for this connection
`)
	if externalID != "" {
		fmt.Fprintf(&b, "    Default: %s\n", externalID)
	}
	b.WriteString(`Resources:
  ArchAnalyserReadOnly:
    Type: AWS::IAM::Role
    Properties:
      RoleName: ` + RoleName + `
      MaxSessionDuration: 3600
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
        Statement:
          - Effect: Allow
            Principal:
              AWS: !Ref TrustedPrincipal
            Action: sts:AssumeRole
            Condition:
              StringEquals:
                sts:ExternalId: !Ref ExternalId
      ManagedPolicyArns:
`)
	for _, arn := range ManagedPolicyARNs() {
		fmt.Fprintf(&b, "        - %s\n", arn)
	}
	if extra := ExtraActions(); len(extra) > 0 {
		b.WriteString("      Policies:\n        - PolicyName: ArchAnalyserExtraReadOnly\n          PolicyDocument:\n            Version: \"2012-10-17\"\n            Statement:\n              - Effect: Allow\n                Resource: \"*\"\n                Action:\n")
		for _, a := range extra {
			fmt.Fprintf(&b, "                  - %s\n", a)
		}
	}
	b.WriteString("Outputs:\n  RoleArn:\n    Value: !GetAtt ArchAnalyserReadOnly.Arn\n")
	return b.String()
}

// TrustPolicy returns the trust policy of the role for a principal and an External ID.
func TrustPolicy(trustedPrincipal, externalID string) string {
	if trustedPrincipal == "" {
		trustedPrincipal = "<ARN of the identity running ArchAnalyser>"
	}
	return fmt.Sprintf(`{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {"AWS": %q},
    "Action": "sts:AssumeRole",
    "Condition": {"StringEquals": {"sts:ExternalId": %q}}
  }]
}`, trustedPrincipal, externalID)
}
