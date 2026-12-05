# ArchAnalyser

**Map and review your AWS architecture, read-only.**

ArchAnalyser connects to an AWS account **read-only**, inventories everything the granted permissions allow, rebuilds the architecture (entry points, routing, network, security groups, IAM roles, data stores) and reports it. It is one self-hosted program: a Go backend with the React web interface embedded in a single binary, shipped as a Docker image.

## What you get

- The **scan engine** works from the command line and in CI. It writes `scan.json` (the full architecture graph) and `report.html` (a readable summary), and can also write an Excel workbook, Markdown with a Mermaid diagram and an HTML document.
- The **web application** adds accounts, spaces, projects, AWS connections, scans in the background, an **explorer** that draws interactive architecture diagrams, **exports**, **comparisons** between scans and environments, an optional **assistant**, a REST API and an **MCP server** for AI tools.

A scan reports:

- the programs and environments detected (from tags, names and links, on any account);
- end-to-end flows, from public name to compute: DNS name → CloudFront → load balancer → listener rule → target group → service → database, bucket, secrets;
- automatic checks: ports open to the Internet, unhealthy target groups, entry points without WAF, expiring certificates, orphan resources, public databases and buckets;
- **missing permissions, one by one**: the exact IAM action, what it lets the tool show, which managed policy contains it, and the minimal policy to request.

## Read-only, by design

Only metadata is read. ArchAnalyser never reads S3 objects, table items or queue messages, never reads secret or parameter values, keeps only the names of environment variables, and hides header values in load balancer rules. The recommended access is a role with the AWS managed policies **SecurityAudit** and **ViewOnlyAccess**. See [Security](security.md).

## Quick start

You need a machine with Docker and `curl`.

```bash
curl -fsSL https://raw.githubusercontent.com/drslid/ArchAnalyser/main/install.sh | sh
```

1. The installer starts one container with a data volume and prints the address and a **setup code** (valid 24 hours).
2. Open the address, enter the code, create the administrator account and enrol an authenticator app. See [First sign-in](first-sign-in.md).
3. Create a space, then add an AWS connection: deploy the read-only role with the template the interface gives you, and test it. See [Connect an AWS account](connect-aws.md).
4. Create a project on this connection and run a scan. A scan takes from a few seconds to a few minutes.
5. Open the result in the [explorer](using-the-explorer.md), then [export or share it](exports.md).

Prefer the terminal? `archanalyser scan --profile my-profile` produces the report without the web application. See [Installation](installation.md#command-line-only).

## Where to go next

| I want to… | Read |
|---|---|
| See the interface first | [A tour of the interface](tour.md) |
| Install or update ArchAnalyser | [Installation](installation.md) |
| Sign in for the first time | [First sign-in](first-sign-in.md) |
| Give ArchAnalyser access to AWS | [Connect an AWS account](connect-aws.md) |
| Understand the diagrams and tables | [Using the explorer](using-the-explorer.md) |
| Produce documents for others | [Exports](exports.md) |
| Rescan automatically, see costs | [Scheduled scans and costs](scheduled-scans-and-costs.md) |
| Fix how programs and environments are detected | [Classification](classification.md) |
| Ask questions about a scan | [Assistant](assistant.md) |
| Script it or plug in an AI tool | [API and MCP](api-and-mcp.md) |
| Look up a setting | [Configuration](configuration.md) |
| Check what is stored and protected | [Security](security.md) |
| Fix a problem | [Troubleshooting](troubleshooting.md) |
| Build and change the code | [Development](development.md) |

Release notes are in the [changelog](https://github.com/drslid/ArchAnalyser/blob/main/CHANGELOG.md) and, in the application, on the **What's new** page.
