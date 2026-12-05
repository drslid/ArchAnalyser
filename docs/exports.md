# Exports

Every export covers the **scope on screen** in the explorer (the whole account, a program and environment, an entry point, VPCs, a tag or keywords). Open the **Export and share** menu.

![The Export and share menu of the explorer.](assets/screenshots/16-export-menu.webp)

*The **Export and share** menu.*

| Export | Format | Notes |
|---|---|---|
| Excel workbook | `.xlsx` | Summary, one sheet per table, security group matrix |
| Document | HTML | Self-contained: diagram as drawn and tables; no script, no external resource. Download it, print it, or save it as PDF |
| Architecture dossier | Word (`.docx`) or HTML | See below |
| draw.io diagram | `.drawio` | Native AWS shapes, containers and notes |
| Image | PNG | The diagram as drawn |
| Markdown | `.md` | With a Mermaid diagram, for GitLab, GitHub or Confluence |
| Data | JSON | The scoped scan data |
| Share link | read-only web page | For people without an account |
| E-mail | attachments | Needs SMTP settings |

## Excel, HTML document, Markdown and JSON

Choose them from the menu. The HTML document shows the diagram as drawn when the diagram is open in the explorer (*Open the diagram to include it* otherwise). **Print or save as PDF** opens the document in the browser's print dialog (allow pop-ups for the site).

The same files come from the command line, for a CI pipeline:

```bash
archanalyser scan --profile my-profile --formats json,xlsx,md,doc --program shop --env PROD --title "Shop"
```

`--formats` takes `json` (`scan.json`), `html` (`report.html`), `xlsx` (`architecture.xlsx`), `md` (`architecture.md`) and `doc` (`architecture.html`).

## Architecture dossier

The **architecture dossier** of a scope (usually a program) is a Word document or a self-contained HTML page (printable as PDF) with:

- the context;
- the diagram as drawn;
- the flows;
- the security: flow matrix and IAM roles;
- the findings.

It is written in the language of the interface. API: `POST /api/scans/{id}/dossier`.

## draw.io and PNG

The draw.io file uses the native AWS shapes, containers and notes, so you can keep editing the diagram. The PNG image is the diagram as drawn. Both come from the web explorer, which lays the diagram out; the command line does not produce them.

## Markdown and Mermaid

The Markdown file holds key figures, a Mermaid diagram and the main tables. Paste it into GitLab, GitHub or Confluence (with a Mermaid macro).

## Confluence paste

**Copy the diagram** copies an image, and **Copy the tables for Confluence** copies rich text: paste either into a Confluence page or any document. If the browser refuses the copy (clipboard access needs HTTPS), download the file instead.

## Share links

**Share a link…** creates a read-only document of the scope (diagram and tables) that anyone with the link can open without an account.

- Valid from 1 day up to the maximum set by the administrator (30 days by default, up to 365).
- Shown once at creation: copy it then.
- Revocable at any time, with a view counter, listed on the project.
- Can be turned off in **Configuration → Share links**.
- The page is served with a strict content security policy and no referrer.

## E-mail

**Send by e-mail…** sends the workbook, the document and/or the Markdown as attachments to up to 10 addresses, with an optional message. SMTP must be configured in **Configuration → E-mail** (see [Configuration](configuration.md#e-mail-smtp)).
