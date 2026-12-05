# Connect an AWS account

An **AWS connection** tells ArchAnalyser how to reach one AWS account. Every connection is read-only. A connection belongs to a space; projects use it to scan.

## Choose a method

| Method | What it is | When to use it |
|---|---|---|
| **Assume a role** (recommended) | ArchAnalyser assumes a read-only role in the account, protected by an External ID. No key is stored. | Almost always |
| **Access keys** | Keys of an IAM user, encrypted at rest. | When no role can be assumed. Keys must be rotated: prefer a role |
| **Server profile** | A named profile of the AWS configuration of the server. Off by default | Local installations |
| **Server identity** | The own role of the server (instance or task role). Off by default | When ArchAnalyser runs in the account to scan |

Profiles and the server identity are off by default because their rights then apply to every space. An administrator turns them on in **Configuration → Security** (or sets `ARCHANALYSER_ALLOW_PROFILES=true` / `ARCHANALYSER_ALLOW_SERVER_IDENTITY=true` as defaults).

## Assume a role with an External ID

1. In a space, choose **New connection** and the method **Assume a role**. Give it a name, the regions (`all`, or a list such as `eu-central-1,eu-west-1`) and an External ID (generated for you if left empty). You may leave the **Role ARN** empty and create the role first.
2. Open **Role setup**. The interface gives:
   - a CloudFormation template to download and deploy in the account to analyse (it creates the role `ArchAnalyserReadOnly`);
   - the AWS CLI command to deploy it;
   - the trust policy, for creating the role by hand.
3. Ask an administrator of that AWS account to deploy the template. It asks for two parameters: `TrustedPrincipal` (the ARN of the identity that runs ArchAnalyser: a role or user) and `ExternalId` (the shared secret of this connection). The interface fills them in when it knows them.
4. Copy the `RoleArn` output of the stack, paste it into the connection and press **Test**.

The test shows the identity used and checks sample read permissions. The status is one of *Connected*, *Partial access* (some permissions are refused: the scan will be incomplete), *Error*, *Not tested* or *Role to create*. Its outcome is kept on the connection and listed in **Resources → AWS connections**.

The same template is available from the command line:

```bash
archanalyser permissions --format cloudformation > archanalyser-role.yaml
aws cloudformation deploy --stack-name archanalyser-readonly --template-file archanalyser-role.yaml \
  --capabilities CAPABILITY_NAMED_IAM --parameter-overrides TrustedPrincipal=arn:aws:iam::123456789012:role/… ExternalId=…
```

The trust policy requires `sts:ExternalId`, so only a caller that knows the External ID can assume the role.

## Access keys

Choose **Access keys** and enter the access key ID and the secret access key of an IAM user that has the permissions below. The secret is encrypted with the master key; leave the field empty when editing to keep the saved secret.

## Profile or server identity

With **Server profile**, enter the name of a profile of the server's AWS configuration. In a container, mount the configuration read-only (`-v $HOME/.aws:/home/nonroot/.aws:ro`, see [Installation](installation.md#docker-one-liner)). With **Server identity**, ArchAnalyser uses its own AWS credentials (environment, instance or task role).

The AWS identity of the server also assumes the roles of "role" connections: it needs `sts:AssumeRole` on them and nothing else.

## AWS Organizations

For an organization, connect the **management account** (or a delegated administrator) first. That identity lists the member accounts with `organizations:ListAccounts` and `organizations:DescribeOrganization` (both in SecurityAudit).

From the connection menu, ArchAnalyser:

1. lists the member accounts;
2. gives the **CloudFormation StackSet** that deploys the read-only role in all of them, new accounts included (service-managed permissions), with one External ID shared by the organization;
3. connects the accounts you choose in one click, with a project each, then tests them.

The member roles are assumed directly by the identity of ArchAnalyser (the server's, or the named profile of the organization connection).

## Permissions

The recommended access is a role with the AWS managed policies **SecurityAudit** and **ViewOnlyAccess** (metadata only). `ReadOnlyAccess` is not needed and should not be used, because it can read data. The role template adds, in an inline policy `ArchAnalyserExtraReadOnly`, the few read actions that the managed policies do not include.

Tags are read for every service through the Resource Groups Tagging API (`tag:GetResources`, part of SecurityAudit), in each scanned region and in `us-east-1` for CloudFront and Route 53.

To see exactly what the scanner may call:

```bash
archanalyser permissions --format policy    # JSON policy of every IAM action the scanner may call
```

If some permissions are refused, **the scan still completes**. Open the **Missing permissions** table of the explorer (or the missing-permissions section of `report.html`): for each refused action it gives the IAM action, what it lets the tool show, which managed policy contains it and the minimal policy to request.

Optional permissions:

- **Costs**: the role template grants `ce:GetCostAndUsage`. Cost Explorer is called only for connections where costs are enabled. A role deployed with an older template needs the action added. See [Scheduled scans and costs](scheduled-scans-and-costs.md).
- **Amazon Bedrock**: only for the assistant, and only on the identity of the server (not on scanned accounts). See [Assistant](assistant.md).

## Regions

A connection lists the regions to scan: `all` (every enabled region) or a comma-separated list. **Configuration → Scans** also holds a *default regions* setting (`all` by default).
