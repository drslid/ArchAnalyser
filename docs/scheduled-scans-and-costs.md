# Scheduled scans and costs

## Scheduled scans

A project can be scanned automatically so that you see changes without asking.

On the project page, choose **Schedule** and set:

- **Frequency**: every day or every week (and the day of the week);
- **Time**: the hour of the day;
- **Time zone**;
- **E-mail what changed to**: the members of the space who should be told;
- **Only when something changed**: skip the e-mail when nothing differs.

When the scan ends, the chosen members receive what changed since the previous scan: resources added, removed or changed, and new and resolved findings (or why the scan failed). E-mail needs SMTP and the public address to be set in **Configuration**; without them the schedule still scans but no e-mail is sent.

Scans run **on behalf of the person who set the schedule**, with the connection of the project, as long as that person may still start scans in the space. Changes to schedules appear in the [audit log](security.md#audit-log). **Stop** removes the schedule.

For pipelines, the command line can also scan on a schedule: see the examples in [`deploy/ci/`](https://github.com/drslid/ArchAnalyser/tree/main/deploy/ci) (GitLab CI and GitHub Actions, with an OIDC role and no stored AWS key).

Scan results are kept for **180 days** by default and then purged (**Configuration → Scans**; `0` keeps them). Up to 2 scans run in parallel by default (1 to 16).

## Costs

Costs are **opt-in per AWS connection**. They show on the project page: the monthly cost of the last three months, by program and AWS service, read from AWS Cost Explorer.

- **Enable** costs on the connection (an architect of the space can). The role template grants `ce:GetCostAndUsage`; a role deployed with an older template needs the action added to its policy.
- ArchAnalyser calls Cost Explorer **only** for connections where costs are enabled, when an architect asks for them on the project page (**Read the costs**), and **at most once a day per project**.
- Each Cost Explorer request is billed **0.01 USD** by AWS. A report needs one request, more for accounts with many programs and services, never more than 10.
- The report covers the last three months of the connection's account; the current month is up to yesterday and estimated by AWS.
- Programs come from the program tag key most used in the last scan. Cost Explorer groups by a tag only once it is **activated as a cost allocation tag** in the Billing console, and by one tag key at a time, so resources that carry the program under another key show as *without the tag*. Without a program tag, costs are shown by AWS service only.
- If Cost Explorer is not enabled on the account, enable it once in the Billing console; data appears within 24 hours.

Via the API: `GET` and `POST /api/projects/{id}/costs`. The MCP tool `archanalyser_get_costs` returns the last report without calling Cost Explorer.
