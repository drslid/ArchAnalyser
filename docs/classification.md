# Classification: programs and environments

ArchAnalyser groups resources into **programs** (an application or product) and **environments** (DEV, INT, PROD…) from tags, names and links, on any account. Detection works without configuration; conventions let you tell it how your organisation names things.

## Check the grouping after a scan

After a scan, the project page invites you to check how the resources are grouped. The **review page** lists the programs and environments found, the resources that remain unclassified (grouped by their first meaningful word, to start a rule from) and the words that look like environments but are unknown (for example `hml` where other names use `prd`). It shows where each guess came from.

Conventions are set **per space** and previewed live on the last scan before you save them. Once saved, they apply everywhere: the explorer, exports, comparisons, the assistant and the API. The scans themselves are never rewritten.

## Environments

- **Words per environment.** Each environment has a name and the words that stand for it in resource names and tag values. The built-in list, in lifecycle order, is: DEV, SANDBOX, INT, TEST, QA, REC, UAT, STAGING, PERF, PREPROD, PPROD, DEMO, PROD (for example `prd` and `production` both mean PROD). Edit the words, add environments, change the **lifecycle order**.
- **No environment in names.** When there is one AWS account per environment, tick *no environment in names*; each project can then give the environment of its whole account.
- **Without conventions**, a tag key whose values are environment words (`Lifecycle: prod`) is read as the environment, whatever its name. When almost no resource names an environment, the one found in the account alias or in the project name (the Organizations account name after an import) goes to all of them, and the review page says where it came from.

## Programs

- **Rename or merge**: give several detected programs the same name to merge them.
- **Hide** a program: give it an empty name.
- **Words to leave out** of program names: team or platform prefixes that most resources carry.

## Rules by name

A rule assigns the resources whose name matches to a program and/or an environment. The match is a part of the name or a pattern where `*` stands for any text (`app-*-api`); case is ignored; the first matching rule wins. A rule either **overrides** the detection, or only **fills** what the detection left empty.

## Tag keys

The tag keys read first for the program and the environment. Without your own list, the built-in keys are used:

- program: `application`, `app`, `appname`, `project`, `program`, `product`, `service`, `component`, `workload`, `system`;
- environment: `environment`, `env`, `stage`, `environmentname`.

The review page shows the tag keys found on the account and their coverage, so you can pick the right ones.

## Conventions that help

- Use one spelling per environment, everywhere (names and tags).
- Tag every resource with a program and an environment key. The **Recommendations** tab of the [explorer](using-the-explorer.md#recommendations) lists the tags to add, with the keys and spelling the account already uses.
- Keep one conventions set per space: spaces usually map to a team or entity with its own naming.
