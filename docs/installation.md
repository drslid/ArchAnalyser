# Installation

ArchAnalyser runs as one container (or one binary) with a data directory. Pick the route that suits you.

| Route | Use it when |
|---|---|
| [Docker one-liner](#docker-one-liner) | One machine with Docker: the fastest start |
| [Docker Compose](#docker-compose) | You prefer a compose file you can edit |
| [Binary](#command-line-only) | Scans from a terminal or a CI pipeline, or running the server without Docker |
| [AWS ECS Fargate](#aws-ecs-fargate) | A shared instance on AWS behind an HTTPS load balancer |

## Docker one-liner

On a machine with Docker and `curl`:

```bash
curl -fsSL https://raw.githubusercontent.com/drslid/ArchAnalyser/main/install.sh | sh
```

The script:

1. checks that Docker is installed and answers;
2. pulls the published image `ghcr.io/drslid/archanalyser:latest` (amd64 and arm64). If no image can be pulled, it builds one from this checkout or from the GitHub archive of the sources (a few minutes the first time);
3. replaces an existing container of the same name, keeping the data volume;
4. starts the container with a named volume `archanalyser-data` mounted on `/data`, `--restart unless-stopped`, a read-only root file system, a `/tmp` tmpfs, all Linux capabilities dropped and `no-new-privileges`;
5. waits up to 60 seconds for `archanalyser healthcheck` to succeed;
6. prints the address and a **setup code**, valid 24 hours.

The port is published on `127.0.0.1:8080` by default. Settings come from the environment of the command, for example:

```bash
curl -fsSL https://raw.githubusercontent.com/drslid/ArchAnalyser/main/install.sh | ARCHANALYSER_PORT=9000 sh
```

| Variable | Default | Purpose |
|---|---|---|
| `ARCHANALYSER_PORT` | `8080` | Port published on the host |
| `ARCHANALYSER_BIND` | `127.0.0.1` | Address to bind. `0.0.0.0` serves other machines: put TLS in front |
| `ARCHANALYSER_URL` | `http://localhost:PORT` | The address people open (given to the container as its public URL) |
| `ARCHANALYSER_NAME` | `archanalyser` | Container name |
| `ARCHANALYSER_VOLUME` | `archanalyser-data` | Data volume name |
| `ARCHANALYSER_IMAGE` | `ghcr.io/drslid/archanalyser:latest` | Image to run |
| `ARCHANALYSER_REPO` | `drslid/archanalyser` | GitHub repository whose sources are built when no image can be pulled |
| `ARCHANALYSER_DOCKER_ARGS` | empty | Extra `docker run` arguments, for example `-v $HOME/.aws:/home/nonroot/.aws:ro` to use local AWS profiles |

To scan with a local AWS profile from the container, mount your AWS configuration read-only as shown above and allow named profiles in **Configuration → Security** (or start with `ARCHANALYSER_ALLOW_PROFILES=true`).

## Docker Compose

```bash
git clone https://github.com/drslid/ArchAnalyser.git
cd ArchAnalyser
docker compose up -d
docker compose exec archanalyser archanalyser admin setup-code
```

`compose.yaml` builds the image from the sources, binds the port to `127.0.0.1:8080`, keeps the data in the named volume `archanalyser-data` and applies the same hardening as the installer (read-only root, no capabilities, `no-new-privileges`). Useful variables: `ARCHANALYSER_PUBLIC_URL`, `ARCHANALYSER_TRUSTED_PROXIES`, `ARCHANALYSER_SECRET_KEY`, `ARCHANALYSER_VERSION`. The file also shows, commented, how to pass an AWS profile.

To build the image yourself:

```bash
docker build --build-arg VERSION=1.0.0 -t archanalyser:1.0.0 .
```

The image holds the static binary only (distroless, no shell), runs as user 65532 and writes only to `/data` and `/tmp`. Docker checks its health with `archanalyser healthcheck`, which calls `/api/health` on the local port.

## Command line only

You need Go (the version in `go.mod`) and, to embed the web interface, Node.js.

```bash
cd web && npm ci && npm run build && cd ..
go build -o archanalyser ./cmd/archanalyser
```

Run the server without Docker:

```bash
./archanalyser serve --addr :8080 --data ./data
```

The first start logs a setup code. Or scan without the server at all:

```bash
./archanalyser scan --profile my-profile --out ./report
```

Scan options:

| Option | Purpose |
|---|---|
| `--profile P` | AWS shared configuration profile |
| `--role-arn ARN --external-id ID` | Assume a read-only role in the scanned account |
| `--regions eu-central-1,eu-west-1` | Regions to scan (default `all`: every enabled region) |
| `--out DIR` | Output directory (default `archanalyser-report`) |
| `--lang en` | Report language |
| `--formats json,html,xlsx,md,doc` | Files to write: `scan.json`, `report.html`, `architecture.xlsx`, `architecture.md`, `architecture.html` (default `json,html`) |
| `--program NAME [--env ENV]` | Limit the Excel, Markdown and document files to one program (and environment) |
| `--title TITLE` | Title of the documents (default: the account alias or ID) |
| `--parallel N` | Concurrent collectors (default 8) |
| `-v` | Verbose progress |

The draw.io file and the diagram image come from the web explorer, which lays the diagram out. The output folder contains account numbers, IP addresses and network rules: keep it private.

Other commands: `archanalyser permissions`, `archanalyser admin`, `archanalyser mcp`, `archanalyser healthcheck` and `archanalyser version`. Example CI pipelines for GitLab and GitHub, with an OIDC role and no stored AWS key, are in [`deploy/ci/`](https://github.com/drslid/ArchAnalyser/tree/main/deploy/ci); they build the command line, scan on a schedule and keep the reports as job artifacts.

## AWS ECS Fargate

[`deploy/aws/archanalyser.yaml`](https://github.com/drslid/ArchAnalyser/blob/main/deploy/aws/archanalyser.yaml) runs the image pushed to Amazon ECR as one Fargate task behind an HTTPS Application Load Balancer.

- Data on an encrypted EFS file system (access point, TLS and IAM authorization, AWS Backup enabled, kept when the stack is deleted). SQLite runs in `DELETE` journal mode (`ARCHANALYSER_SQLITE_JOURNAL`).
- One writer: a deployment stops the running task before starting the new one (a short interruption), with automatic rollback.
- The load balancer is reachable from `AllowedCidr` only, internal by default, with a TLS 1.2+ policy, HTTP redirected to HTTPS and a 300-second idle timeout for the assistant.
- The task role is limited to `sts:AssumeRole` on `ScanRoleArnPattern`. Options: `AllowServerIdentity` (gives the task role SecurityAudit and ViewOnlyAccess, so connections may scan the account itself) and `AllowBedrock` (assistant with IAM authentication).
- The master key lives on the file system, or in Secrets Manager with `SecretKeyArn`.

```bash
aws cloudformation deploy --stack-name archanalyser --template-file deploy/aws/archanalyser.yaml \
  --capabilities CAPABILITY_IAM --parameter-overrides \
  ImageUri=123456789012.dkr.ecr.eu-central-1.amazonaws.com/archanalyser:1.0.0 \
  PublicUrl=https://archanalyser.example.com CertificateArn=arn:aws:acm:eu-central-1:123456789012:certificate/… \
  VpcId=vpc-… LoadBalancerSubnetIds=subnet-a,subnet-b PrivateSubnetIds=subnet-c,subnet-d AllowedCidr=10.0.0.0/8
```

Then:

1. point the host name of `PublicUrl` to the `LoadBalancerDnsName` output (CNAME or alias);
2. read the setup code in the CloudWatch log group (`LogGroupName` output);
3. trust the `TaskRoleArn` output in the read-only roles of the scanned accounts (it is the identity that assumes them).

The private subnets need a route to the AWS APIs (NAT gateway or VPC endpoints). The template parameters are `ImageUri`, `PublicUrl`, `CertificateArn`, `TaskCpu`, `TaskMemory`, `SecretKeyArn`, `VpcId`, `LoadBalancerScheme`, `LoadBalancerSubnetIds`, `AllowedCidr`, `PrivateSubnetIds`, `ScanRoleArnPattern`, `AllowServerIdentity`, `AllowBedrock` and `LogRetentionDays`.

## TLS and reverse proxy

ArchAnalyser serves plain HTTP. For anyone but you on the same machine, put a TLS reverse proxy in front (nginx, Caddy, Traefik, an AWS load balancer) and:

- bind the container to the proxy's network (`ARCHANALYSER_BIND`, or the `ports` entry of `compose.yaml`);
- set `ARCHANALYSER_PUBLIC_URL` (and `ARCHANALYSER_URL` for the installer) to the HTTPS address people open: it is used in e-mails and links;
- set `ARCHANALYSER_TRUSTED_PROXIES` to the number of reverse proxies in front (for example `1`), so that `X-Forwarded-For` and `X-Forwarded-Proto` are trusted for the client address and the secure flag of cookies. Leave it at `0` when nothing sits in front: the headers could otherwise be forged;
- allow long requests: the assistant can take a while to answer (the ECS template sets a 300-second load balancer idle timeout for it).

With an `https://` public URL, cookies are marked `Secure` and the `Strict-Transport-Security` header is sent.

## Updating

- **One-liner:** run the same command again. The container is replaced; the data stays in the volume.
- **Compose:** `git pull && docker compose up -d --build`.
- **Binary:** rebuild and restart. The database migrates itself at start.
- **ECS:** push the new image and run `aws cloudformation deploy` with the new `ImageUri`.

Read the [changelog](https://github.com/drslid/ArchAnalyser/blob/main/CHANGELOG.md) first. A role deployed with an older template may need new read actions: the explorer's missing-permissions table says so after the next scan.

## Backup

Everything lives in the data directory (`/data` in the container, `./data` for the binary):

- `archanalyser.db`: the SQLite database (users, spaces, projects, connections, settings, audit log);
- `scans/`: the compressed scan results;
- `secret.key`: the **master key** that encrypts stored secrets (access keys, SMTP and assistant credentials, authenticator seeds).

Back up the volume **and** the master key together. Without the key the stored secrets cannot be read. You can also provide the key yourself with `ARCHANALYSER_SECRET_KEY` (32 bytes in base64, `openssl rand -base64 32`) and keep it in your own secret store.

```bash
# archive the volume while the container is stopped
docker stop archanalyser
docker run --rm -v archanalyser-data:/data:ro -v "$PWD":/backup alpine tar czf /backup/archanalyser-data.tgz -C /data .
docker start archanalyser
```

The archive holds scan results and the master key: store it as carefully as the AWS accounts it describes.

## Uninstall

```bash
docker rm -f archanalyser
docker volume rm archanalyser-data     # deletes all data, the master key included
```

Use the container and volume names you chose if you changed `ARCHANALYSER_NAME` or `ARCHANALYSER_VOLUME`. In AWS, remove the read-only roles you deployed in the scanned accounts (the `ArchAnalyserReadOnly` role and its stack), and delete the ECS stack if you used it (the EFS file system is kept: delete it separately).
