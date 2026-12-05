# Troubleshooting

## Installation and start

**"Docker is required" or "Docker does not answer".** Install Docker, start its service, and make sure your user may run `docker` (or run the installer with `sudo`).

**"ArchAnalyser did not start".** The installer waits 60 seconds for the health check. Read the log: `docker logs archanalyser`. The log is JSON, one event per line. Check that the port is free (`ARCHANALYSER_PORT`) and that the volume is writable.

**The image cannot be pulled.** The installer then builds the image from the sources, which needs `curl` (or a checkout) and a few minutes. To build yourself: `docker build -t archanalyser:local .`, then `ARCHANALYSER_IMAGE=archanalyser:local`.

**Other machines cannot reach it.** By default the port is bound to `127.0.0.1`. Set `ARCHANALYSER_BIND=0.0.0.0` and put a TLS reverse proxy in front: see [Installation](installation.md#tls-and-reverse-proxy).

**Links in e-mails point to the wrong address.** Set the **public URL** in **Configuration → General** (or `ARCHANALYSER_PUBLIC_URL`).

**Behind a proxy, every user seems to come from the same address, or cookies are not `Secure`.** Set `ARCHANALYSER_TRUSTED_PROXIES` to the number of proxies in front, and pass `X-Forwarded-For` and `X-Forwarded-Proto`.

**The database is locked or slow on a network file system (EFS).** Set `ARCHANALYSER_SQLITE_JOURNAL=DELETE` (the ECS template does) and run a single instance.

## Sign-in

**"This setup code is invalid or expired".** Get a new one on the server: `docker exec archanalyser archanalyser admin setup-code`. It works only while no account exists.

**"This instance is already set up", but nobody can sign in.** Accounts exist. An administrator can generate a sign-in link, or on the server: `archanalyser admin reset-link --email person@example.com`.

**"Too many failed attempts: the account is locked for 15 minutes".** Wait, or ask an administrator.

**Lost the phone with the authenticator app.** An administrator or support user opens **Configuration → Users** and resets the person's 2-step verification. The person enrols a new device at the next sign-in. If the only administrator loses the device, the interface cannot reset it and the command line has no command for it: keep a second administrator account.

**Sessions end too early.** The session duration is a setting (12 hours by default) in **Configuration → Security**.

## AWS connections and scans

**The test says *Partial access*.** Some read permissions are refused: the scan will be incomplete. Open the *Missing permissions* table after a scan, or the connection's refused permissions: they give the exact IAM action and the policy to add. Redeploy the role template if the role was created with an older one.

**The test says *Error* with a role connection.** Check, in this order: the role ARN; that the trust policy names the identity that runs ArchAnalyser (`TrustedPrincipal`) and requires the same External ID as the connection; that this identity may call `sts:AssumeRole` on the role; that ArchAnalyser has AWS credentials at all (environment, mounted profile, or the task or instance role).

**"Profiles" or "server identity" is not offered.** Both are off by default. An administrator turns them on in **Configuration → Security**.

**A profile cannot be found in the container.** Mount your AWS configuration read-only: `ARCHANALYSER_DOCKER_ARGS="-v $HOME/.aws:/home/nonroot/.aws:ro"`.

**A scan is stuck in the queue.** Scans wait for a free worker: **Configuration → Scans** sets how many run in parallel (2 by default). Each user may start up to 30 scans per hour.

**Tags are missing from the diagram.** Tags are read through `tag:GetResources` (part of SecurityAudit) in each scanned region and in `us-east-1` for CloudFront and Route 53. A scan made before this collection must be run again.

**Resources are grouped under the wrong program or environment.** See [Classification](classification.md): set the conventions of the space and check the live preview.

**Some resources are drawn as "not collected".** They belong to another account, a service the scan could not read, or need a missing permission.

**The network path says a transit gateway step only "both VPCs are attached".** Transit gateway route tables are not read.

## Costs

**"Not read for the AWS connection".** Costs are opt-in: an architect enables them on the connection.

**"The role may not read costs".** Add `ce:GetCostAndUsage` to the role (the current role template includes it).

**"Cost Explorer is not enabled on this account yet, or has no data".** Enable it once in the Billing console; data appears within 24 hours.

**Everything shows as "without the tag".** Activate the program tag key as a cost allocation tag in the Billing console.

**"Already read today".** Costs are read at most once a day per project.

## Exports, e-mail and sharing

**The e-mail is not sent.** Configure SMTP in **Configuration → E-mail**, enable it, and use the test button. Scheduled-scan e-mails also need the public URL.

**"The browser refused the copy".** Copying to the clipboard needs HTTPS. Download the file instead.

**Printing does nothing.** Allow pop-ups for the site.

**"Share links are turned off in the settings".** An administrator enables them in **Configuration → Share links**.

**A diagram is incomplete ("N of M resources are drawn").** Narrow the scope or choose a lower level of detail.

## API and MCP

**401 `api_key_required` on `/mcp`.** The MCP endpoint accepts personal API keys only (`Authorization: Bearer aak_…`).

**`archanalyser mcp` refuses to start.** The URL must be `https://…` (or `http://` to this machine), and `ARCHANALYSER_API_KEY` must hold a key starting with `aak_`.

**A key stopped working.** Keys expire after 30 to 365 days; create a new one in **My profile → API keys**. A key acts with its owner's rights, so a deactivated user's keys stop working with them.

**429 or "too many attempts".** Sign-in, scans, tests, exports, e-mails and assistant calls are rate limited. Wait and retry.

## Assistant

**"No answer".** Use **Test the assistant** in **Configuration → Assistant**. Check the model (required), the endpoint URL, the key, and for Bedrock the region and the IAM permission to call the model. Link-local and instance metadata addresses are refused as endpoints.

## Data and keys

**"Master key" errors, or stored secrets unreadable after a restore.** `secret.key` (or `ARCHANALYSER_SECRET_KEY`) must be the key that encrypted the data. Restore both together. Without the key, connections with access keys, SMTP and assistant credentials must be entered again.

**A new master key was generated at start.** The log says so (`a new master key was generated`). Back it up: see [Installation](installation.md#backup).

## Still stuck

Open an issue on [GitHub](https://github.com/drslid/ArchAnalyser/issues) with the version (`archanalyser version`), what you did and what you expected, after removing account numbers, IP addresses and keys. For a vulnerability, follow the [security policy](https://github.com/drslid/ArchAnalyser/blob/main/SECURITY.md).
