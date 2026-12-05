# First sign-in

A new ArchAnalyser instance has no account. The first administrator is created with a one-time **setup code**.

## 1. Get the setup code

The installer prints it at the end:

```text
  Setup code: XXXX-XXXX-XXXX   (valid 24 hours)
```

The code is 12 symbols written in three groups. Case, spaces and dashes do not matter when you type it.

If you lost it or it expired, create a new one on the server. This works only while no account exists:

```bash
docker exec archanalyser archanalyser admin setup-code            # one-line installer
docker compose exec archanalyser archanalyser admin setup-code    # Docker Compose
./archanalyser admin setup-code --data ./data                     # binary
```

Without the installer, the first start of `archanalyser serve` also writes the code in its log.

## 2. Create the administrator

![The first-run page asks for the setup code.](assets/screenshots/01-setup.webp)

*The page that opens on a new instance.*

1. Open the address the installer printed (by default `http://localhost:8080`).
2. Enter the setup code.
3. Fill in the organisation name, your name, your e-mail and a password. The password must have at least 12 characters by default (an administrator can change the minimum, between 8 and 128, in **Configuration → Security**) and must not contain your e-mail.
4. Create the account.

## 3. Enrol 2-step verification

Right after the account is created, ArchAnalyser shows a QR code. Scan it with an authenticator app (any app that supports time-based one-time codes), then enter the six-digit code it shows to confirm. This step **cannot be skipped** for the first administrator, whatever the policy.

From then on, signing in asks for the password, then a code from the app.

By default 2-step verification is required for administrators; an administrator can require it for everybody or for nobody (**Configuration → Security**). Each person manages it in **My profile → Security**; it cannot be turned off when the role requires it. If someone loses their phone, an administrator or support user can reset their 2-step verification from the **Users** page.

## 4. Create a space and a project

The interface is organised around three ideas:

- a **space** groups projects, AWS connections and members (a team or an entity). Architects and administrators create spaces. Members see the projects of their spaces; administrators and support see every space;
- an **AWS connection** says how ArchAnalyser reaches one AWS account (see [Connect an AWS account](connect-aws.md));
- a **project** draws one AWS connection, optionally narrowed to a default scope, and keeps its scans, layouts and share links.

To get your first diagram:

1. Open **Spaces** and create a space. Add the people who should see it as members.
2. In the space, add an **AWS connection** and follow the guided steps: space, form, role setup, automatic test.
3. Create a **project** on that connection. Leave the scope on *Whole account*: after the first scan you can narrow it to a program, an entry point or a VPC.
4. Click **Run a scan**. The scan queues, then reads the resources and analyses flows and programs. If you ticked **E-mail me when my scans finish** in your profile (and SMTP is configured), you get an e-mail when it ends.
5. Open the result: the [explorer](using-the-explorer.md) draws it.

![The home page shows the latest scans, the findings by severity and the favourite projects.](assets/screenshots/02-dashboard.webp)

*Home, once projects have been scanned.*

After a scan, the project page also invites you to check how resources are grouped into programs and environments: see [Classification](classification.md).

## Add more people

Administrators create accounts in **Configuration → Users**. The new person receives an invitation link valid 72 hours (sent by e-mail when SMTP is configured; the link is always shown to the administrator). Roles:

| Role | Can |
|---|---|
| Administrator | Everything, including users and settings |
| Architect | Create spaces, connections and projects, run scans and exports |
| Reader | View the projects of their spaces and download reports |
| Support | Help users (sign-in links, 2-step verification reset) and read the audit log; read-only elsewhere |

A forgotten password is recovered from the sign-in page by e-mail. If e-mail is not configured, an administrator can generate a sign-in link, or run on the server:

```bash
archanalyser admin reset-link --email person@example.com --data ./data
```
