# Using the explorer

The explorer draws a finished scan as an AWS architecture diagram (official AWS icons, automatic layout) and gives tables, recommendations and more around it. Open it from a project with **Explore**; if the project has several scans, choose the scan to explore.

![The explorer draws a program as an AWS diagram, with a service selected and its details panel open.](assets/screenshots/04-explorer-diagram.webp)

*The `shop` program at the *Services and network* level, with the `shop-api` service selected.*

## Scopes

A **scope** chooses what is drawn and what every table, export and comparison covers:

- the whole account;
- a program and environment;
- an entry point;
- one or several VPCs;
- a tag;
- keywords: every block whose name, identifier, program or tags contain one of the words (the search box works too).

A VPC or keyword scope brings the whole flows that reach it (DNS names, CloudFront, data stores outside the VPC). **Make default** saves the scope as the default of the project.

## Levels of detail

| Level | Shows |
|---|---|
| **Overview** | The main components and their links |
| **Services and network** | Also the target groups, the security groups and the IAM roles the services run with, as small blocks |
| **Detailed** | Everything in scope |

Hidden resources are summarised on the links that cross them. When a diagram is too large, the explorer says how many resources are drawn and suggests narrowing the scope or choosing a lower level.

## Layout

The diagram is organised in columns, as an architect draws it: external networks with the Internet, then entry points (DNS names, then CloudFront and APIs), then each Region with its VPCs as containers (subnet tiers from the second level), other AWS accounts and global services.

Two layouts:

- **Flow** (default): traffic and events read from left to right; IAM, security group and configuration links never reverse it.
- **By type**: the data stores, security groups and roles also close each container.

DNS names lead the entry points and load balancers lead each VPC in both layouts. Resources without any link are packed in a block apart.

You can drag blocks (a drag anywhere inside a container moves the view; the title of a container moves the container) and add notes. **Save the layout**: it is saved per project and view, and kept from one scan to the next.

## Links

Links have kinds: **traffic**, **allowed by security groups**, **IAM access**, **events** and **configuration**. Traffic can be animated (only the path of the selected block). Ports are always shown on network links; other labels are shown on demand. Clicking a block highlights its whole path, from the Internet to the data it reaches. Use **Focus** to follow the neighbourhood of one resource, with a depth.

## Search

Search in the diagram (**In this diagram**) or **elsewhere in the account**.

## Details panel

Click a block to open its details: properties, tags, relations grouped by kind, open ports (who may connect, through which security group), findings, flows step by step and a link to the AWS console. Badges on the blocks mark public resources, WAF, unhealthy targets and Multi-AZ.

### Network path

From the details panel of a resource in a VPC, pick another resource and a port to see whether the connection can open, step by step:

1. outbound security group;
2. network ACL of the source subnet, outbound;
3. route from the source subnet;
4. VPC peering or transit gateway;
5. route back, and network ACL of the destination subnet, inbound;
6. inbound security group of the destination;
7. replies on ephemeral ports through both network ACLs.

The rule or route that decides is shown at each step. Transit gateway route tables are not read: a transit gateway step only says both VPCs are attached.

![A network path check blocked at the inbound security group of the destination.](assets/screenshots/05-network-path.webp)

*A connection from `shop-web` to the database on port 5432: the outbound security group and both network ACLs allow it, the inbound security group of the database does not.*

## Tables

The **Tables** tab shows, for the scope, with a filter and a **CSV** download on each:

- services with their roles and accounts;
- load balancer rules;
- target groups;
- security group rules;
- the **flow matrix**: who may open a connection to which resource (the Internet, address ranges, prefix lists, the members of other security groups), on which ports, and the security group rule that allows it;
- IAM roles;
- flows;
- resources;
- findings;
- missing permissions.

![The flow matrix table.](assets/screenshots/06-tables-flow-matrix.webp)

*The flow matrix.*

The **Security groups** tab shows the inbound matrix: who may reach which group, on which ports.

![The inbound security group matrix.](assets/screenshots/07-security-groups.webp)

*Ports open to the Internet are in red.*

## Recommendations

For the scope, the **Recommendations** tab helps improve tracking and maintenance:

- **Tag coverage** (program and environment keys, by resource type) and the tags to add to each resource, with the keys and spelling the account already uses. Tick the resources and tag keys to keep, then export them as a CSV file or an AWS CLI script (`resourcegroupstaggingapi tag-resources`, 20 resources per call). The script runs pasted in AWS CloudShell or as a file, stops at once if the CLI is signed in to another account, goes on past a resource it cannot tag (deleted since the scan, permission missing) and lists the failures at the end. ArchAnalyser never applies the tags: you review and run the script with an identity allowed to tag.
- **Naming inconsistencies**: one environment written several ways (`prod` and `prd`), environment tags that contradict names.
- **Findings** grouped by check, most severe first, with what to do.

![The recommendations tab with the tag coverage and the tags to add.](assets/screenshots/08-recommendations.webp)

*Tag coverage and the tags to add.*

## Compliance

The **Compliance** tab lists, for a scope, the controls of three frameworks that a read-only scan can check, as *failed*, *passed* or *not applicable*, with the findings as evidence. It can be exported as CSV.

![The compliance tab with CIS controls failed and passed, and the finding of one control.](assets/screenshots/09-compliance.webp)

*The CIS controls of an account: the open control shows its finding.*

| Framework | Version | Controls checked by the scan (examples) |
|---|---|---|
| CIS AWS Foundations Benchmark | 3.0.0 | Remote administration ports open to the Internet (EC2.53), S3 block public access (S3.1, S3.8), public RDS instances (RDS.2), RDS encryption at rest (RDS.3), KMS key rotation (KMS.4) |
| ISO/IEC 27001 | 2022 (Annex A) | A.8.3 access restriction, A.8.9 configuration management, A.8.13 information backup, A.8.14 redundancy, A.8.20 network security, A.8.21 security of network services, A.8.22 segregation of networks, A.8.24 use of cryptography |
| DORA (Regulation (EU) 2022/2554) | 2022 | Art. 8 inventory of ICT assets, Art. 9 protection (network, access, encryption), Art. 11 continuity, Art. 12 backup |

This is **not** a compliance assessment. Only controls that can be judged from AWS configuration metadata are listed. Controls that need other evidence (identity management, logs, processes, contracts) are not listed, so a framework is never reported as fully met. A passed control means the scan found no matching finding on the resources in scope, not that the requirement is satisfied by your organisation.

## IaC coverage

The **IaC** tab shows, for the resources of a scope that can carry tags, the tool their tags point to: CloudFormation (with the stack name), CDK, Terraform / OpenTofu / Terragrunt, Pulumi, Serverless / SAM / SST, or another tool. It gives the share per source, program and environment, and a CSV export. A resource without a marker is listed as *No IaC marker*, never as hand-made: Terraform without default tags leaves no trace. A resource whose tags were not read is *unknown*. Resources created by AWS itself (default VPC, service-linked roles, service log groups…) are left out.

![The IaC tab with the share of resources per tool.](assets/screenshots/10-iac.webp)

*CloudFormation, Terraform and resources with no marker, by program and environment.*

## Resilience

The **Resilience** tab covers databases, load balancers, ECS services, Auto Scaling groups, instances, VPC functions, EFS and ElastiCache. For each component it says whether it survives the loss of a zone (*redundant*, *single point of failure* or *not enough data*), with its availability zones, backup retention days, Multi-AZ and replicas, a summary per program and environment, the flows that go through a single point of failure and a CSV export. It does not show recovery time or recovery point objectives (RTO, RPO): an AWS account does not hold them.

![The resilience tab with the single points of failure.](assets/screenshots/11-resilience.webp)

*Single points of failure and redundant components.*

## Accounts map

The **Accounts map** tab of a space draws every AWS account of the space, from the latest scan of each project, with the links between them. A scan sees a single account: a link means that a resource of the scanned account refers to a resource of another account (traffic, access, events or configuration, with the number of relations behind it). An account that no project of the space scans is shown as *outside the space*, and only what the scanned side reveals is known about it. Select an account to see its projects, its inbound and outbound links and example relations; the list view is the default on small screens and the links can be downloaded as CSV. Role trust policies are not read, so "who may assume my role" is not shown.

![The accounts map with three accounts and one selected.](assets/screenshots/14-accounts-map.webp)

*Three accounts and the links between them; the selected account lists its projects and links.*

## Architecture: C4 views and decisions

The **Architecture** tab has two parts.

**C4 views** are generated from the scan, for a program or any scope: level 1 (*system context*: the scope as one system, the Internet users, other programs and accounts, the AWS-managed services it uses) and level 2 (*containers*: entry points, compute, data stores, messaging, identity and secrets, with the relations found by following traffic, security group reach, IAM access and events through the network plumbing). Names, technologies and relations come from the resources and their links; nothing is invented, and level 3 (components) is not drawn because AWS metadata does not describe the code inside a container. Copy or download the Mermaid C4 text.

![The C4 containers diagram of a program.](assets/screenshots/12-architecture-c4.webp)

*The C4 containers view of the `shop` program.*

**Decisions** are architecture decision records written by architects and administrators of the space: title, status (proposed, accepted, rejected, deprecated, superseded), date, context, decision, consequences, and the resources they concern. They belong to the project, appear in the resource details panel, are audited, and download as one Markdown file. Readers can read them.

![Architecture decision records with their status.](assets/screenshots/13-decisions.webp)

*Decision records: one superseded, others accepted or proposed.*

## Compare

The **Compare** tab shows:

- what changed **since an earlier scan** of the project: resources added, removed or changed (settings and links), new and resolved findings. Runtime state (task counts, target health, sizes) is ignored;
- how **two environments of a program** differ (INT and PROD, for example): resources are matched by type and by name without the environment word, identifiers are ignored, so what remains is what really differs.

![The compare tab with the resources added, removed and changed since an earlier scan.](assets/screenshots/15-compare.webp)

*A comparison with an earlier scan.*

## Assistant

When an administrator turns it on, the **Assistant** button opens a chat about the scope. See [Assistant](assistant.md).

## Export and share

The export menu produces documents for the scope on screen: see [Exports](exports.md).
