# A tour of the interface

Every screenshot on this page comes from a demo instance that holds only invented data: the fictional company *Acme Cloud*, its three AWS accounts (`acme-shop-prod`, `acme-shop-dev` and `acme-platform-shared`) and the `shop` program. Nothing was scanned from a real account.

For each screen, the page that explains it is linked below the picture.

## Get started

![The first-run page asks for the setup code before anything else.](assets/screenshots/01-setup.webp)

*First start: the page asks for the setup code printed by the installer. Then you create the administrator and enrol two-step verification. See [First sign-in](first-sign-in.md).*

![The home page lists the latest scans with their findings, and the favourite projects.](assets/screenshots/02-dashboard.webp)

*Home: the latest scans with resources, regions and findings by severity, the totals by severity, and your favourite projects.*

![A project page shows the last scan, the AWS connection, the scan history and the setup cards.](assets/screenshots/03-project.webp)

*A project: the last scan, the AWS connection and the scope it draws, the scan history (with the explorer and the exports of each scan) and the setup cards for classification, scheduled scans and costs. See [Scheduled scans and costs](scheduled-scans-and-costs.md) and [Classification](classification.md).*

## Explore a scan

![The explorer draws the shop program as an AWS diagram, with a service selected and its details panel open.](assets/screenshots/04-explorer-diagram.webp)

*The explorer: the `shop` program at the *Services and network* level, in the Region and VPC it runs in. Selecting a block (here the `shop-api` service) highlights its relations and opens the details panel: properties, linked decisions and relations grouped by kind. See [Using the explorer](using-the-explorer.md).*

![The network path of a connection from an ECS service to a database, checked step by step.](assets/screenshots/05-network-path.webp)

*Network path: pick a destination and a port in the details panel to check, step by step, the security groups, network ACLs and routes. Here the connection is blocked at the inbound security group of the database, and the steps after it are not reached. See [Network path](using-the-explorer.md#network-path).*

![The flow matrix lists which source may reach which resource, on which ports and through which security group.](assets/screenshots/06-tables-flow-matrix.webp)

*Tables: the *Flow matrix* lists who may open a connection to which resource, on which ports, and the security group rule that allows it. The other tables cover services, load balancer rules, target groups, IAM roles, flows, resources, findings and missing permissions; each has a filter and a CSV download.*

![The inbound security group matrix, with ports open to the Internet in red.](assets/screenshots/07-security-groups.webp)

*Security groups: the inbound matrix shows who may reach which group, on which ports. Ports open to the Internet are in red.*

## Findings and reviews

![The recommendations tab shows tag coverage and the tags to add.](assets/screenshots/08-recommendations.webp)

*Recommendations: tag coverage for the program and environment keys, and the tags to add to each resource, exportable as CSV or as an AWS CLI script that you review and run yourself. See [Recommendations](using-the-explorer.md#recommendations).*

![The compliance tab lists the CIS controls as failed or passed, with the findings of one failed control.](assets/screenshots/09-compliance.webp)

*Compliance: the controls of CIS AWS Foundations, ISO/IEC 27001 and DORA that a read-only scan can check, as failed, passed or not applicable. Here a CIS control is open and shows the finding behind it. See [Compliance](using-the-explorer.md#compliance).*

![The IaC tab shows the share of resources per infrastructure-as-code tool.](assets/screenshots/10-iac.webp)

*IaC: the tool that the tags of each resource point to (here CloudFormation and Terraform, plus the resources with no marker), by program and environment. See [IaC coverage](using-the-explorer.md#iac-coverage).*

![The resilience tab lists the single points of failure and the redundant components.](assets/screenshots/11-resilience.webp)

*Resilience: whether each component survives the loss of a zone (redundant, single point of failure or not enough data), with a summary per program and environment. See [Resilience](using-the-explorer.md#resilience).*

## Document the architecture

![A C4 containers diagram of the shop program.](assets/screenshots/12-architecture-c4.webp)

*Architecture: the C4 *containers* view generated from the scan: entry points, compute, data stores and messaging, with the relations between them and the other programs and accounts they talk to. See [Architecture: C4 views and decisions](using-the-explorer.md#architecture-c4-views-and-decisions).*

![The decisions section lists architecture decision records with their status.](assets/screenshots/13-decisions.webp)

*Decisions: architecture decision records written by people, with a status (here superseded, accepted and proposed), a date and the resources they concern. One record is open and shows its context and decision.*

![The accounts map draws three AWS accounts and the links between them, with one account selected.](assets/screenshots/14-accounts-map.webp)

*Accounts map: the AWS accounts of a space and the links between them, from the latest scan of each project. The selected account lists its projects, its links to other accounts and example relations. See [Accounts map](using-the-explorer.md#accounts-map).*

![The compare tab lists what was added, removed and changed since an earlier scan.](assets/screenshots/15-compare.webp)

*Compare: what changed since an earlier scan of the project: resources added, removed or changed. See [Compare](using-the-explorer.md#compare).*

## Export, themes and small screens

![The export and share menu of the explorer.](assets/screenshots/16-export-menu.webp)

*Export and share: Excel workbook, HTML document, architecture dossier (Word or HTML), print or PDF, draw.io, PNG, Markdown with Mermaid, JSON, copy the diagram or the tables, share link and e-mail. See [Exports](exports.md).*

![The explorer diagram in the dark theme.](assets/screenshots/17-dark.webp)

*The dark theme: the same diagram. The theme button at the top of the page offers system, light and dark.*

![The home page on a phone.](assets/screenshots/18-mobile.webp)

*On a phone the interface adapts: the home page shows the latest scans and the findings.*
