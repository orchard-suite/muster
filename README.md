# Muster

Muster answers where the code is and what state it is in. It watches
GitHub, GitLab, and Azure DevOps and writes what it finds into an
[Orrery](https://github.com/orchard-suite/orrery) catalog: repositories,
pipelines, services, deployments, and issues. It also takes what each
machine reports, through Tender, the suite's device agent, about work that
has not left it, and writes it as checkouts beside the repositories. Orrery
is the board and the
math. Health and the four DORA measures are calculations and aggregations in
the blueprints Muster offers, so Orrery works them out when a page is read,
and changing a rule never needs a resync.

Muster has no web interface. It is one Go binary with a small SQLite state
that one sweep, and each machine's next report, rebuild.

## What it writes

| Blueprint | Kind | What it carries |
| --- | --- | --- |
| `sw_repository` | inventory | forge, account, default branch, archived, visibility, language, last push, branch protection, alert counts, pull requests failing checks, days idle, which `PROBE_PATHS` exist (`paths_present`), the health rules, a calculated `status` with `status_reason`, and `machines_with_unseen_work`, the machines whose checkout of it holds commits no remote has or files not committed |
| `sw_forge_project` | inventory | each project of an Azure DevOps organisation, one with no repository too: name, address, description, and visibility. Each repository and pipeline in it links to it as `forge_project`. GitHub and GitLab have none. |
| `sw_pipeline` | inventory | one per workflow, build definition, or schedule: the latest default-branch run, schedule state, newest release build, 30-day success rate, median duration, a 60-day success trend, and a flaky flag. Runs stay on the forge. |
| `sw_service` | inventory | each service found from the files that build it (folder, kind, language, icon, last human change, README, Dockerfile, tests, whether an `infra.yaml` names it a Terraform root), and its DORA measures. Every service of an archived repository is written `lifecycle: retired`, over what its `orrery.yaml` or a person says, and shows `archived` from its repository; a live repository's services keep the lifecycle a person or their file gives them. The one a repository's `orrery.yaml` describes also carries its logo, the APIs it calls (`consumes`, `will_consume`), and the fields and relations that place it in the estate's scheme. |
| `sw_api` | inventory | each API a repository's `orrery.yaml` says its service provides: kind, description, and where its definition is read |
| `sw_domain` | inventory | each domain a repository's `orrery.yaml` declares: one slice of its program's product, a named group of features that may come from several of the program's services, with its documentation and the team that owns it (its program's, unless the file names one). Under its program where the file names one, else under its service. It was `sw_product_area`, and an offer renames that blueprint. |
| `sw_feature` | inventory | each feature a repository's `orrery.yaml` declares: one thing its service lets people and agents do, with its status, the release it arrived in, its documentation, and its surfaces as `kind: value`, in its domain and under its service |
| `sw_deployment` | history, kept 180 days | each deployment a forge recorded, one per service it rolled out, and each one a service's pipeline made where its orrery.yaml says so, with lead time, commits carried, fix only, failed change, and restore time. Argo CD syncs another source writes get the same fields and their service added, and so does a forge job another source already reports by its address: that source's entity is the deployment, and Muster keeps no copy of its own. |
| `sw_issue` | record, kept 90 days after closing | open issues and pull requests on every forge, linked to their repository |
| `sw_connection` | inventory | each host a service's config files name, per environment: host, resource name, database, kind, and the setting names, with evidence `code`. Names only, never a value. |
| `sw_checkout` | inventory, one snapshot per device | one repository on one machine, from the machine's last report: its remote and folder, file counts, stashes, worktrees, unpushed commits, and each branch against its upstream; the device, its person, and its certificate's expiry with a status that turns amber 14 days before it runs out. Linked to its repository when Muster watches it, to the machine's record, and to the person as `owner`. Written only once the estate gives it an access rule. See "What a machine reports". |
| `team` | fields only | the same DORA measures over a team's services, through the standard's `sw_service.team` |

### What a repository says about itself

A repository describes the service it builds in an `orrery.yaml`: at its
root, or beside the service in a repository that builds several. It holds
the service's key, its logo, the APIs it provides and calls, and, for one
estate, its place in that estate's scheme; paths in it are from the
repository root. Muster reads the files with the services, at the same
commit, so an estate lists exactly the services of the repositories it
reads, and nothing it does not. The key must be the repository's own, or a
folder in it; a file in a folder names a service at or under that folder.
Muster reads every `orrery.yaml` in the tree, outside vendored and build
output folders. A folder a file names is a service of its own: the build
files in it are read as if it were a repository, and the one service they
find there is that folder's. Several found there stand under it. A folder a
file names stands even where its name, such as `test`, would make the build
files in it be skipped. The rest of the repository is read around those
folders, and makes no catch-all service at its root when they hold the
services. A file without a `service` key, in a folder that is no service,
belongs to another tool and is left alone. The place (`fields` and `relations`) is the estate's own
words: it travels on the service in every write, push and sweep alike,
because each write replaces what Muster wrote before. Where the hub lacks
one of its names, the service is written again without its place and stands
without it. A file that cannot be used is logged and left
out; the services still stand.

The file's `program`, `domains`, and `features` say what the service lets
people and agents do, and where that sits in its product (Orchard decisions
1011 and 1030). `program` is the key of the program the service is part of;
the service is written in it. A domain is keyed `<program>/<id>`, so every
service of one program that names the same domain names one domain, the
first file read giving its title; with no `program`, it is keyed
`<service key>/<id>`. A domain may name its `owner`, a team's key; with none
it is its program's team's. A feature is keyed `<service key>/<id>`, like an
API, in one domain of its file. Each is written with the service on every
read, so one taken out of the file goes missing on the next. A file written
before domains still says `areas` and `area`: Muster reads them as
`domains` and `domain`, and refuses a file that says both. Muster refuses
the whole file, as the hub would, for an id that is not a lowercase slug or
is listed twice, a program that is no slug, a feature whose domain the file
does not list, a status other than `planned`, `preview`, `released` (the
default), or `retiring`, or a surface kind other than `api`, `pages`,
`tools`, `commands`, `jobs`, or `events`. A domain may have no feature yet:
a new product names its domains first, and each feature joins in the commit
that ships it. A planned feature is named before it ships, so work can name
it. A hub whose
source may not write `sw_domain`, `sw_feature`, or `sw_forge_project`
refuses them at the offer; Muster logs it and writes the rest.

A folder's infra project file with Terraform under it is one Terraform project:
two or more of them, or of Terraform roots that declare a backend, are one
infrastructure service each, at the project's folder.

Every `infra.yaml` on the default branch, at any depth outside a `.infra/`
or `.terraform/` folder, that is an infra project is a Terraform root, and
its service carries `infra_root: true`. A project is told by what infra has
asked of every project file since its first release: `version: 1`, at least
one entry under `environments`, and `config.terraform.build_context`.
Another tool's file of the same name is no root, and its folder is no
service for it. A file that cannot be read, is not YAML, or has variables
that do not resolve keeps the root it was at the last read, or is no root
when it was none, and Muster logs it. The service is the one its `config.orrery.service`
names, with its `${var.*}` resolved as infra resolves them, when that key is
the repository's or a folder in it; otherwise the one in the `infra.yaml`'s
folder. Where no service is at that key, Muster makes one: infrastructure,
written in Terraform, in the folder its key names, or in the `infra.yaml`'s
folder where the tree has no such folder. Every other service carries no
`infra_root` value, so a page of roots counts one per infra project, less any
two that name one service.

### How a service says it deploys

A service whose deployments the forge does not tie to it says so in its
`orrery.yaml`, under `deploys`:

```yaml
service: gitlab/acme/jobs/pusher
deploys:
  pipeline: .gitlab-ci.yml       # its successful default-branch or tag runs are its deployments
  environment: production        # where they deploy; production when left out
  argocd:                        # the sources of the Argo CD apps that deploy it
  - https://gitlab.example.com/ops/gitops/-/tree/main/apps/pusher
```

- `pipeline` is for a service whose pipeline deploys it without a forge
  environment: a scheduled job's code, a data pusher, an infrastructure
  project. Each revision's first run of that pipeline file that succeeded on
  the default branch, or for a tag or a release, is one deployment, keyed
  `<service>@run-<run id>`. A scheduled run, a pull request's, another
  branch's, a rerun, and a failed run are none: a scheduled run ships no
  change, and a failed run is a broken build more often than a broken
  environment. Runs are kept 60 days, so the deployments start from there,
  and are kept like the forge's own after that. Leave it out for a service
  whose forge records its deployments, or each counts twice.
- `argocd` names, by browser URL, the repository and folder an Argo CD app
  reads its manifests from. An app whose source is that folder or under it
  is this service's. The longest source named wins; two services naming the
  same one place neither.

### How an estate says what an Argo CD app deploys

A service's repository cannot always name the apps that deploy it. A tool
someone else wrote, or one whose source lives on another forge, may run
from the estate's own GitOps repository, and naming that repository in the
tool's source would tie the tool to one estate. The estate says it in its
own catalog instead: an `argocd_app`'s `service` relation, which a catalog
file in the estate's repository writes, names the service the app deploys.

- The service is any service the hub holds: one Muster found in a
  repository it watches, or one another source wrote. A service no watched
  repository holds gets its syncs with their status, time, revision, and
  failed change, from the sync's status and the incidents on the service.
  Muster reads no commits for it, so its syncs count for deploy frequency
  and change failure rate, and its lead time, commit counts, fix-only flags,
  and the restores a fix would give stay empty. One info line per pass names
  those services. A link to a service the hub does not hold is logged as a
  warning on every pass and places nothing. It never stops a sweep.
- The hub's link ranks with `deploys.argocd`, ahead of the workload and the
  folder. Where the two place one app on different services, the hub wins
  and the conflict is logged: the estate's catalog says what its apps
  deploy, and a service's file is written once for every estate that runs
  it.

### What a service's config files say it reaches

Muster reads the config files in each service's own folder, at the same
commit as the services: `appsettings*.json`, `local.settings.json`,
`web*.config` with its transforms (`Web.Prod.config`),
`ApplicationInsights.config`, and `*.env.example`. It reads connection
strings, URLs, Key Vault references, Redis configuration strings, and Azure
host names, and keeps the host, the database, and the names of the settings
that named them. Every value, password, and key is dropped while the file
is read. An App Insights instrumentation key is kept, as `app_insights_key`
on a connection of kind `appinsights`: it is an identifier, not a secret.

The environment is the word in the file name: Production or Prod, Staging,
Test, Dev, Preprod, Uat, or Qa, written as `Prod`, `Staging`, `Test`, `Dev`,
`Preprod`, `Uat`, or `Qa`. A file that names none, such as `appsettings.json`
or `Web.config`, is `unknown`. Each record is keyed
`<service key>@<environment>><host>[/<database>]@code` and linked to its
service; the estate's hub links the environment, the app, and the resource
by its own rules. Muster offers `sw_connection` with only the fields it
writes, each as an estate defines it, so a hub that already has the
blueprint gains nothing from the offer. A config file that cannot be parsed
is logged and left out.

### Health

Each rule is a field. Its severity is a field too, with a blueprint default
for the whole estate, and a person can change it on one entity: `red`,
`amber`, `info` (shown, colours nothing), or `off`. `muted` greys out a
repository or a pipeline.

| Rule | On | Default |
| --- | --- | --- |
| `default_branch_failing`: the latest automatic run on the default branch failed | pipeline | red |
| `schedule_stale`: two expected scheduled runs did not come, or the forge switched the schedule off | pipeline | amber |
| `release_build_failed`: the run for the newest release or tag failed | pipeline | red |
| `flaky`: one commit both passed and failed in the recent runs, and too few runs have passed since | pipeline | amber |
| `critical_alerts`: open critical dependency or code scanning alerts | repository | red |
| `pr_checks_failing`: an open, ready pull request has failing checks | repository | red |
| `archive_candidate`: idle 90 days or more, and red | repository | amber |

`flaky` counts runs, not days, so it follows how often a pipeline runs. It
reads the newest 20 finished runs of any branch. The evidence is a run whose
result differs from the run before it on the same commit. The flag clears
once the newest 5 runs have all passed with no such evidence after the first
of them, and `status_reason` says how many more green runs that takes
(`flaky_clears_in_runs`). An hourly pipeline clears in 5 hours and a nightly
one in 5 nights. Evidence older than 180 days is dropped, so a pipeline that
runs a few times a year is not held amber by one bad day for years; without
that bound it would wait more than a year for 5 runs. `FLAKY_WINDOW_RUNS`,
`FLAKY_CLEAR_RUNS`, and `FLAKY_MAX_AGE_DAYS` change the three numbers. A
forge lists at most 30 runs of a pipeline and Muster keeps runs for 60
days, so a wider window reaches no further for a pipeline that runs seldom.

A repository's status is the worst of its own rules and its pipelines'
statuses, read through `<-sw_pipeline:repository`. Muted and disabled
pipelines count for nothing. A repository with no active pipeline and no
rule that holds is grey.

### DORA

On `sw_service` and `team`, over the deployments of the last 30 days and the
30 before them: deploys per day, lead time (median and 90th percentile of
`lead_time_hours`), change failure rate (failed changes over changes), and
time to restore (median of `restore_hours`), each with a band (elite, high,
medium, low) and `dora_grade`, the worst band.

Muster works out per deployment only what needs a forge call or the
deployments around it:

- `lead_time_hours`: the median hours from each carried commit's authoring to
  the end of the deployment. The commits come from the forge's compare, from
  the last good deployment of the same stream (repository, service folder,
  environment), read once, and again when that last good deployment changes,
  as when a deployment is placed on its service after it was read.
- `fix_only`: every carried commit is a `fix`, a `revert`, or a forge's revert.
- `failed_change`: it failed, a fix-only deployment followed within a day, or
  a critical or warning `it_incident` opened on its service within a day: the
  service the incident names, else its workload's repository and folder.
- `restore_hours`: to the next good deployment, the fix, or the incident's
  `mitigated_at`, else its `resolved_at`.

A deployment is placed on the service it rolled out from the strongest
signal there is, on every pass over the deployments kept for the window, so
one kept before a rule could place it is placed by the next pass:

1. The repository holds one service: that one.
2. The environment or the job names a service's component: the value of
   one of the `DEPLOY_COMPONENT_FIELDS` in the service's orrery.yaml
   `fields`, as a whole word (`deploy:orders`, `orders-production`). A
   component inside a longer one that also matched is the longer one's.
3. The files changed since the environment last took another revision sit
   in services' folders, each file held by the deepest folder it is in. A
   forge that runs one job per service for one revision does not say which
   job is whose, so that revision's unnamed deployments to one environment
   are taken together: the first carries every service its changes touched
   that no named job claimed, failed if any of them failed; the rest stay
   unplaced.

A deployment of several services is one record per service, so each
service's DORA counts its own deliveries and each service's stream has its
own previous deployment, failures, and restores. The first service by key
keeps the forge deployment's key; each other is keyed `<key>@<service
folder>`, and deleted when the deployment no longer reaches it. What nothing
places stays without a service. A repository with several services no
longer gives every deployment to its root service: the root gets the ones
whose name or changed files point at it.

An Argo CD sync is placed by the service the hub links its app to, or the
source a service's orrery.yaml names (`deploys.argocd`), the hub winning
where they disagree; else by its app's workload; else by its app's source
when that sits inside a service's own folder in a watched repository. A
repository's root holds every folder, so a source at a root is no evidence:
a root service is placed only by naming the source. A new link places the
syncs of the last 200 days on the next pass.

A deployment is what a forge records against an environment. On GitHub and
GitLab that is a deployment. On Azure DevOps it is each job a pipeline ran
against an environment (Pipelines, Environments), with the commit of the
build it ran in; a build the forge no longer keeps takes its deployments
with it. Azure DevOps shows an environment's deployments only to an identity
with the Reader role on it. Give the application that role on each project's
environments (Pipelines, Environments, Security), or the project's
deployments are not read.

## What a machine reports

Tender, the suite's device agent, runs on each person's machine and carries
Muster's reader (below). Muster serves the two calls Tender makes, behind the
device door from platformkit's `device` package:

- `GET /tender/v1/readers/muster` answers `{"accept": true, "version": 1,
  "every": "15m"}`: the report version Muster takes and how often to send.
- `POST /tender/v1/readers/muster` takes `{"reader": "muster", "version": 1,
  "at": ..., "report": {...}}`. It answers `204` and keeps the report in place
  of the device's last one, whole, so a post sent twice is kept once and a
  late one never undoes a newer one. Another version is answered `409` with
  `{"version": 1}`. A report that is not version 1, carries a field version 1
  does not have, names a path, or holds a string longer than 512 bytes is
  answered `400` and kept nowhere.

The door lets a request in only with a fresh assertion the device signed
with its certificate's key, for this address, method, and body, from a
certificate the estate's device authority issued for client authentication
and has not revoked. It names the device (the certificate's common name by
default) and its person (the first email name, else the UPN). The door is
off until the estate sets both `TENDER_AUDIENCE` and `DEVICE_CA_FILE`.

Each kept report is written at once as that device's checkouts, one
`sw_checkout` a repository, in a snapshot scoped `devices/<device id>`: a
checkout gone from the report leaves the catalog. Every sweep writes every
device's again, so a link that could not be made at a post is made then. Two
clones of one remote on one machine are one checkout, their counts summed.
A checkout links to:

- `repository`, the `sw_repository` its remote names, when Muster watches
  it. A remote on a forge Muster does not read, and a repository with no
  remote, link to none.
- `machine`, the record on `MACHINE_BLUEPRINT` (`it_workstation`) whose
  `MACHINE_MATCH_FIELD` (`hostname`) is the device's name or id, or the part
  of either before the first dot, ignoring case. A machine the catalog does
  not hold leaves the checkout unlinked, with the device id in `device`.
- `owner`, the record on `PERSON_BLUEPRINT` (`person`) whose
  `PERSON_MATCH_FIELD` (`emails`, a list or one address) holds the device's
  person.

Each link is offered on its own, so a hub without the blueprint it points at
refuses only that link, and the checkouts are written without it. Muster
reads machines and people with `ORRERY_READ_TOKEN`.

### Who reads a checkout

A checkout says what sits on a person's machine, so only that person and
the estate's admins read it. A hub drops an access rule a source offers,
since who sees what is an admin's to say, so the estate sets it, and Muster
writes no checkout until it has: on every pass it reads `sw_checkout` with
`ORRERY_READ_TOKEN`, and while the blueprint has no access rule, or the
token is not set, it keeps the reports and logs `checkouts held`. Reports
taken meanwhile are written on the first pass after the rule is set.

The rule that gives each checkout to its person alone, set by an admin on
the hub, in two parts:

1. The person setting's ownership paths include `<-owner` (as `owner`), so
   a person owns what names them as its owner.
2. `sw_checkout`'s access rule names nobody, and opens each entity to its
   owners:

   ```yaml
   access:
     grants: []
     owners: { roles: [owner], fields: all }
   ```

An estate that wants wider readers adds grants or audiences to that rule
before it turns the door on. The count on `sw_repository` reads checkouts a
person may not see, so it is hidden from them unless an admin marks it a
summary (`summary: true`), which shows the number and nothing it counts.

## The machine reader

`reader/` is a Go module of its own, `github.com/orchard-suite/muster/reader`,
with nothing beyond the standard library and `git` on the path. Tender, the
suite's device agent, carries it: it walks a machine's folders for git
checkouts and reports the work that has not left the machine.

```go
r, err := reader.Read(ctx, reader.Config{Roots: []string{"~/source"}, Ignore: []string{"vendor"}})
```

It only reads: it never fetches, and every git call runs with
`GIT_OPTIONAL_LOCKS=0`, so it never takes the index lock from a commit
running at the same moment. It walks every root, hidden folders included,
follows no links, and skips each folder an `Ignore` glob matches by its
name or the end of its path, and `node_modules`, unless one is named as a
root. A folder holding `.git` is a checkout, and nothing in it is walked. A
linked worktree, wherever it sits, counts under the repository it belongs
to.

The report, version 1 (`reader.Version`), has one entry per repository:

| Field | What it holds |
| --- | --- |
| `remote` | The fetch URL of `origin`, else of the first remote, as `host/owner/name` in lower case, with no scheme, user, port, or `.git`. Azure DevOps is written `dev.azure.com/<org>/<project>/_git/<repo>` however it was cloned. Empty when the repository has no remote on a host. |
| `folder` | The main worktree's folder name, and nothing above it. |
| `worktrees` | Its worktrees on disk. |
| `staged`, `modified`, `untracked`, `conflicted` | Files in each state, summed over its worktrees. |
| `stashes` | Its stashes. |
| `branches` | Each local branch: `name`, `ahead` and `behind` its upstream, `unpushed` (commits no remote-tracking ref holds), `upstream` (such as `origin/main`, empty when none is set), and `upstream_gone`. |

It never holds a file's name, a path above the folder, a commit message, or
a file's contents.

The module is versioned on its own. A `feat` or `fix` scoped `reader`
releases it, tagged `reader/v<version>` by the release workflow, so Go
takes it as `go get github.com/orchard-suite/muster/reader@v<version>`.

## Running it

```bash
muster serve
```

| Variable | What it does |
| --- | --- |
| `PORT` | HTTP port, 8080. |
| `DATA_DIR` | Where `state.sqlite` lives, `./data`. |
| `PUBLIC_URL` | Where forges reach the webhooks. |
| `CLIENT_ADDRESS_HEADER` | The header the proxy in front writes the caller's address to, such as `Cf-Connecting-Ip`, for logs and for telling callers apart. Set it only where the proxy replaces what a caller sent; unset, the connection's own address. |
| `SYNC_INTERVAL_MINUTES` | Minutes between sweeps, 5. |
| `SYNC_CONCURRENCY` | Repositories read at once, 4. |
| `BOT_AUTHORS` | More commit authors that count as automation, comma separated. |
| `DEPLOY_COMPONENT_FIELDS` | The orrery.yaml `fields` whose value names a service in its deployments' environments and job names, comma separated: `deploy_component`. |
| `PROBE_PATHS` | Files or folders to look for in every repository, from its root, comma separated: `docs/notes,docs/guides`. Each repository's `paths_present` lists the ones its default branch holds, empty when it holds none, and stays unset when this is empty. It reads the file tree Muster already lists for services, so it costs no extra calls. A tree GitHub cuts short leaves `paths_present` unset, since a missing path may still be there. |
| `FLAKY_WINDOW_RUNS`, `FLAKY_CLEAR_RUNS`, `FLAKY_MAX_AGE_DAYS` | The flaky rule: finished runs read, 20; passes in a row that clear it, 5; days evidence counts, 180. |
| `ORRERY_URL` | The hub's machine surface. |
| `ORRERY_TOKEN` | A source token, registered for the blueprints above, with a delete grant on `sw_deployment` so it can remove its copy of a job another source reports. |
| `ORRERY_READ_TOKEN` | An access token that may read: Argo CD syncs, apps, workloads, incidents, and services, for an app the hub links to a service, or a deployment another source reports, on a service no watched repository holds; with the door open, the `sw_checkout` blueprint, machines, and people. |
| `TENDER_AUDIENCE` | Muster's own origin as machines call it, such as `https://muster.example.com`. With `DEVICE_CA_FILE`, opens the device door; neither set, it stays shut. |
| `DEVICE_CA_FILE` | A PEM file of the estate's device authority: the root, or roots, a device certificate must chain to. |
| `DEVICE_ID_FROM`, `DEVICE_PERSON_FROM` | Where the door reads the device and its person from the certificate, as platformkit's `device` package names them: `cn`, `email`, `upn`, `dns`, `uri`, or `uri:<scheme>`, comma separated, the first present winning. Default `cn`, and `email,upn`. |
| `TENDER_EVERY_MINUTES` | How often a machine is asked to report, 15. |
| `MACHINE_BLUEPRINT`, `MACHINE_MATCH_FIELD` | Where a checkout's machine is found: the blueprint, `it_workstation`, and the field that names the device, `hostname`. An empty blueprint links no machine. |
| `PERSON_BLUEPRINT`, `PERSON_MATCH_FIELD` | Where a checkout's owner is found: the blueprint, `person`, and the field holding the device's person, `emails`. An empty blueprint links no owner. |
| `BROKER_NAMESPACE`, `BROKER_TOPIC` | The estate's broker: an Azure Service Bus namespace and the topic each push goes on (see [Events](#events)). Set both, or neither for no events. Muster signs in with its own Azure identity (`AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, and `AZURE_FEDERATED_TOKEN_FILE` in a cluster), which needs the Azure Service Bus Data Sender role on that topic. |
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME` | OTLP traces and metrics; off when unset. |
| `LOG_LEVEL` | `debug`, `info`, `warn`, or `error`. |
| `GITHUB_APP_ID`, `GITHUB_APP_PRIVATE_KEY`, `GITHUB_APP_WEBHOOK_SECRET` | The GitHub App. |
| `GITHUB_ALLOWED_ACCOUNTS` | Logins whose installations sync. Anyone else's is logged and left alone. |
| `GITHUB_TOKEN`, `GITHUB_TOKEN_ACCOUNTS` | A personal token instead, for a local run. No webhooks. |
| `GITLAB_URL` | The GitLab instance, `https://gitlab.com`. |
| `GITLAB_CLIENT_ID`, `GITLAB_CLIENT_SECRET`, `GITLAB_REFRESH_TOKEN` | The OAuth application and the refresh token `muster setup gitlab` printed. |
| `GITLAB_ALLOWED_ACCOUNTS` | Group and user paths that sync. |
| `GITLAB_WEBHOOK_SECRET` | The secret token GitLab webhooks carry. |
| `GITLAB_TOKEN`, `GITLAB_TOKEN_ACCOUNTS` | An access token instead, and the namespaces it reads. |
| `SECRET_KEY` | Base64 of 32 bytes. Seals the GitLab tokens kept in the state. |
| `AZURE_DEVOPS_TENANT_ID`, `AZURE_DEVOPS_CLIENT_ID`, `AZURE_DEVOPS_CLIENT_SECRET` | An Entra application added to each organisation as a user. |
| `AZURE_DEVOPS_ORGANIZATIONS` | The organisations it reads, by name or URL. |

### Endpoints

- `GET /healthz` answers at once; it never waits on a sweep.
- `POST /api/webhooks/github`, checked by its HMAC signature.
- `POST /api/webhooks/gitlab`, checked by its secret token.
- `GET` and `POST /tender/v1/readers/muster`, with the door open, checked by
  the device door.

Every other route is refused before it runs, and so is a new one until it is
on the public list in `internal/server`. A delivery from an account nobody
allowed changes nothing.

A webhook reads its repository again ahead of the sweep and writes it.
Azure DevOps sends none; the sweep covers it, and reads GitLab's and Azure
DevOps's CI jobs too. GitHub's `workflow_job` reads nothing again: it is measured as telemetry, below. An App made
before Muster asked for that event needs it ticked under the App's
"Subscribe to events" (it needs no new permission).

### Events

With a broker set, each branch or tag a forge says was pushed becomes one
CloudEvents 1.0 event on the topic, once the webhook's sender is checked:

- `type` is `muster.repository.pushed`, `source` is `PUBLIC_URL`, `subject`
  is the repository as `host/owner/name`, and `id` is the forge's delivery.
- `data` holds `repository`, `branch` or `tag`, and `commit`.

An event is a hint: a reader reads the repository again before it acts. A
deleted branch or tag sends none, nor does an account that is not allowed.
An event is saved in the state before the webhook is answered and sent from
there, tried again while the broker is away, and dropped after a day.

### One-time setup

On your own machine:

```bash
PUBLIC_URL=https://muster.example.org muster setup github [--org <org>]
GITLAB_URL=... GITLAB_CLIENT_ID=... GITLAB_CLIENT_SECRET=... muster setup gitlab
```

Each opens a page on `127.0.0.1:8765`, sends you to the forge, takes the
answer back, and prints what goes into the secret store. `setup github
--from-store <old sqlite>` reads the GitHub App the old web app created,
with that app's `SECRET_KEY`. For GitLab, register the OAuth application
with the redirect URI `http://127.0.0.1:8765/callback` and the `read_api`
scope.

### Carrying history over

```bash
ORRERY_URL=... ORRERY_TOKEN=... ORRERY_READ_TOKEN=... muster import-history <old sqlite>
```

Reads the old web app's `deployments` table and writes each one with its
worked-out fields: forge deployments as `sw_deployment`, Argo CD syncs as
fields added to the entity the cluster pusher owns. It prints how many it
read, created, updated, left unchanged, and skipped, and how many the hub
rejected.

## Telemetry

JSON lines on stdout with `trace_id`. With OTLP on: a span per request, per
sweep, per repository read, and per outbound call, and these metrics:

- `muster.build_info` with `version`
- `muster.sync.duration` by provider and outcome
- `muster.quota.remaining` and `muster.quota.limit` by provider
- `muster.webhook.lag`, from a delivery to its repository written
- `muster.webhooks` by provider and outcome
- `muster.auth` by `door` and `outcome`: `ok`, `refused` (nobody known), or
  `denied`; and `muster.abuse.suspected` by `kind`, which rises when somebody
  keeps trying keys or doors. Alert on any rise of it.
- `muster.push.entities` by blueprint and outcome
- `muster.broker.events`, the events for the broker, by outcome: `sent`,
  `failed` (tried again), `expired` (not taken in a day), or `unsaved`
- `muster.device.reports`, the posts machines made, by outcome: `kept`,
  `late` (a newer one was already kept), `invalid`, or `version`
- `muster.sweep.last_success`, the time of the last sweep that reached every forge
- `muster.actions.jobs` (finished), `muster.actions.job.wait` (queued
  to a runner taking it), and `muster.actions.job.duration` (on the
  runner), by `repository`, `runner` (`hosted` or `self-hosted`), and `os`,
  the finished ones by `conclusion` too; and `muster.actions.jobs.active`,
  the jobs `queued` and `in_progress` now, for tracked repositories.
  - GitHub: from the `workflow_job` webhook. A job is hosted when GitHub's
    own runner group took it, or before one does, when it asks only for
    GitHub's images (`ubuntu-*`, `windows-*`, `macos-*`).
  - GitLab: each sync reads the project's 50 newest jobs. The wait is
    GitLab's `queued_duration`; a job waiting on an earlier stage, a person,
    or a schedule is left out until it waits for a runner. Only gitlab.com's
    shared runners are hosted; on a self-managed instance every runner is
    the estate's.
  - Azure DevOps: each sync reads the timelines of the builds queued in the
    last three hours, a finished one once. A job is hosted when a Microsoft
    agent (`Hosted Agent`, `Azure Pipelines n`) took it. Only a build's first
    job has a known wait, from the build's queue time; the OS is `unknown`.
  Polled states are only as fresh as the sweep. A restart forgets the jobs
  in flight and never counts a job that had started before it again.
- `http.server.request.duration`, `process.cpu.time`, `process.memory.usage`

## Upgrade notes

### From redgreen 2.x to Muster 3

redgreen is Muster now. The program does the same work under the new name;
nothing it writes changed shape. An estate changes these, in this order:

1. **Image.** `ghcr.io/orchard-suite/redgreen:<version>` is
   `ghcr.io/orchard-suite/muster:<version>`, signed by
   `https://github.com/orchard-suite/muster/`. A cosign policy that names the
   old identity names the new one.
2. **Command.** The binary is `/app/muster`, run as `muster serve` (the
   image's entrypoint and command already say so). A manifest that names
   `/app/redgreen` or `redgreen serve` names `/app/muster` and `muster serve`.
   `setup` and `import-history` are `muster setup ...` and
   `muster import-history`.
3. **Settings.** No variable carries the name, so every setting stays as it
   is. `OTEL_SERVICE_NAME` defaults to `muster`; set it only to keep another
   name. The state file, `DATA_DIR/state.sqlite`, is read as it is; keep the
   volume.
4. **Catalog source.** Register a pusher source named `muster` for the same
   blueprints as `redgreen` (`sw_repository`, `sw_pipeline`, `sw_service`,
   `sw_api`, `sw_connection`, `sw_deployment` with its delete grant,
   `sw_issue`, `team`) and the new `sw_checkout`, issue it a token, and give that token to Muster as
   `ORRERY_TOKEN`. Then hand the old source's entities over before Muster's
   first run, so it writes on top of them and its next run keeps or deletes
   them as its own. Without a `scope`, each entity keeps its scope: the
   scopes are `<forge>/<account>` and the parts under it (`/pipelines`,
   `/services`, `/apis`, `/connections`, `/issues`, `/deployments`), and
   `argo-outcomes`, none of which names the program, so Muster takes them
   up as they are.

   ```bash
   curl -X POST https://orrery.example.com/v1/sources/redgreen/hand-over \
     -H "Authorization: Bearer $ADMIN_TOKEN" -d '{"to": "muster"}'
   ```

   The definitions redgreen offered stay marked as redgreen's, and a field
   marked as another source's is never replaced by Muster's offer. Hand each
   one over too, as an admin:

   ```bash
   for bp in sw_repository sw_pipeline sw_service sw_api sw_connection sw_deployment sw_issue team; do
     def=$(curl -s -H "Authorization: Bearer $ADMIN_TOKEN" https://orrery.example.com/v1/blueprints/$bp)
     body=$(jq -c '{source: "muster", fields: [.fields | to_entries[] | select(.value.offered.source == "redgreen") | .key], status: (.status.offered.source == "redgreen")}' <<<"$def")
     [ "$(jq '(.fields | length) + (if .status then 1 else 0 end)' <<<"$body")" = 0 ] && continue
     curl -s -X POST -H "Authorization: Bearer $ADMIN_TOKEN" https://orrery.example.com/v1/blueprints/$bp/hand-over -d "$body"
   done
   ```

   Once both answer, the `redgreen` source owns nothing: delete it
   (`DELETE /v1/sources/redgreen`) and revoke its token.
5. **Metrics.** Every metric and span name starts with `muster.` where it
   started with `redgreen.`: `muster.build_info`, `muster.sync.duration`,
   `muster.quota.remaining`, `muster.quota.limit`, `muster.webhook.lag`,
   `muster.webhooks`, `muster.push.entities`, `muster.sweep.last_success`,
   `muster.actions.jobs`, `muster.actions.job.wait`,
   `muster.actions.job.duration`, and `muster.actions.jobs.active`. In
   Prometheus, `redgreen_*` series are `muster_*`, and the OpenTelemetry
   `service.name` is `muster`. Dashboards and alerts that name the old
   series name the new ones; the old series stop at the upgrade.
6. **Logs.** The `component` of the service's own lines is `muster`, and
   every forge sees the `User-Agent` `muster`.
7. **The service's own record.** Muster's `orrery.yaml` names
   `github/orchard-suite/muster`, with the icon `muster`. An estate that reads
   the repository gets the new service on the next sweep. Nothing writes
   the `github/orchard-suite/redgreen` service any more; an admin deletes
   it, or hands its edits to the new key first.
8. **The GitHub App** keeps its name and keeps working. `muster setup github`
   names a new one `muster` unless `--name` says otherwise.

## Development

```bash
make check
```

It runs the security scan, gofmt, `go vet`, `go test`, and `scripts/check-expressions.mts`,
which compiles every calculation with Orrery's own expression code and
checks the health rules and the DORA fields on sample entities through
Orrery's `aggregate`. It needs an Orrery checkout with its dependencies
installed, `../orrery` by default (`make check ORRERY=<path>` for another).

A local run against GitHub with a personal token:

```bash
GITHUB_TOKEN=$(gh auth token) GITHUB_TOKEN_ACCOUNTS=<owner> go run ./cmd/muster serve
```

The image, for `linux/amd64`:

```bash
make docker
```
