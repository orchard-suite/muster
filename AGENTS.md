# Muster

Where the code is and what state it is in: the forges' door into Orrery,
and the door a machine's own report comes in by. Read `README.md` first.

This repository is public and estate-neutral. Every name in a test, an
example, or a doc comes from the fixture world:
https://github.com/orchard-suite/hedge/blob/main/docs/fixtures.md.

## Shape

- A headless Go service. Orrery is the board and the math; Muster watches
  the forges and writes facts. It never stores what Orrery stores and never
  computes what Orrery can compute when a page is read.
- `cmd/muster` is the command: `serve`, `setup github`, `setup gitlab`, and
  `import-history`. Nothing else lives there but wiring.
- `internal/provider` is the neutral model (`model.go`) and the `Provider`
  interface. One package per forge under it (`github`, `gitlab`,
  `azuredevops`). Nothing outside a forge's package knows its JSON. Adding a
  forge means adding a package and listing it in `cmd/muster/serve.go`.
- Every forge read goes through `provider.Get`, the conditional request: it
  sends back the ETag, and a 304 reuses the facts kept from the first answer.
  `provider.Once` is for an answer never asked for again, such as a tree at
  one commit: it keeps nothing. Never call a forge around them.
- `internal/state` is the SQLite file (pure Go, `modernc.org/sqlite`). It
  keeps facts, never raw bodies: per URL the ETag and the normalised facts,
  webhook delivery ids, runs for 60 days, forge deployments and the commits
  each carried for 200 days, open issues, services per repository, and a
  hash of what was last written. Losing it costs one sweep.
- `internal/broker` puts each push on the estate's broker as a CloudEvent,
  from an outbox in the state, so a broker that is away never holds up a
  webhook. Muster's door is the one way forge events reach the broker, and
  an event is made only from a delivery the door checked.
- `internal/catalog` is what Orrery gets. `blueprints.go` offers the
  blueprints; `expressions.go` holds every calculation and is the only place
  one is written; `health.go` works out what only the runs can tell (a
  failing streak, a missed schedule, a failed release build, a flaky
  commit); `entities.go` maps a read onto entities. A field written must be
  defined in its blueprint, and a calculation reads only fields before it
  (`blueprints_test.go` checks both).
- `internal/outcomes` works out each deployment's lead time, commit count,
  fix-only flag, failed change, and restore time. Orrery aggregates them per
  service and per team. A forge job another source already reports with its
  job address (`Reported`, `HandOver`) is that source's deployment: Muster
  enriches it, deletes every copy the hub holds under its own name, and
  writes none. A deployment another source reports that no forge job of
  Muster's covers (a Terraform apply, a pipeline job Muster never read) is
  judged from the hub (`MapReports`): on the service it names, in that
  service's stream. An incident opens at its `opened_at`, else the
  `started_at` of a source that keeps alert episodes, and makes a failed
  change when its severity is among the top two of either scale a hub uses
  (critical and warning, or critical and high). An entity another source owns is enriched without any
  relation the hub decides its access from (`Decides`): only its owner may
  write one, and the hub refuses the whole entity when another sends it. `attribute.go` is the only place a deployment is placed on a
  service (`Attribute` for forge deployments, `MapSyncs` for Argo CD syncs);
  it runs on every pass over the deployments kept for the window, so a rule
  change places old deployments too. An Argo CD app is placed first by what
  someone says: the service the hub names for it (its `service` relation,
  which a catalog file writes) wins over a service's `deploys.argocd`. A
  service's repository never names an estate's GitOps repository; the
  estate's catalog does. A deployment of several services is
  one record per service, keyed `<key>@<service folder>` past the first; a
  pipeline deployment is keyed `<service>@run-<id>`. Muster deletes a key
  of its own shape that it no longer makes. `orrery.go` reads Argo CD syncs,
  apps, workloads, `it_incident`, and the services a hub link or a
  reported deployment may name, back from Orrery with `ORRERY_READ_TOKEN`; a workload's `repo`
  URL, read by `repourl.go`, places a sync or an incident in a repository
  and folder, and an incident's `service` relation places it on that
  service. A link may name a service only the hub holds: its syncs carry no
  commits, so Muster never guesses their lead time. Each page of a hub list goes through `provider.Get` like a forge
  read, so an unchanged page is a 304. A question must read the same from one
  cycle to the next, or its tag never matches: a time in a filter is asked by
  the day (`since`) and trimmed to the moment in Go.
- `internal/services` finds services from the files that build them. `Detect`
  is the only place a service is recognised. Bump `Rules` with any change to
  a rule, so every repository is read again. `Read` reads every
  `orrery.yaml` before it detects: a folder one names is a bound, read by
  the rules as a repository of its own, so a described folder is always one
  service. `infra.go` reads every `infra.yaml` and makes a Terraform root of
  each that is an infra project (`InfraProject`: what infra has asked of
  every project file), never by its path; another tool's file of the name is
  no root, and one that cannot be read keeps the root it was. A root names
  its service by infra's own variable rules; `Rooted` in `detect.go`
  makes the service a root names when no other rule found one.
- `internal/jobs` follows CI jobs, from GitHub's `workflow_job` webhook and
  from each GitLab and Azure DevOps sync (`provider.JobReader`), for
  telemetry only: jobs waiting and running, wait and run times. Nothing in
  it reaches Orrery.
- `internal/sync` is the engine: the sweep, the workers, webhooks, and the
  writes. `internal/services/descriptor.go` reads a repository's
  `orrery.yaml`; it is the only reader of one. An app never writes its own
  description: Muster reads its own file from its repository like any
  other. `connections.go` and `endpoints.go` read the config files beside
  each service and keep host and database names only; no value ever leaves
  them.
  `internal/telemetry` is logs, traces, and metrics.
- `internal/server` is the one port, behind platformkit's `guard`: every
  route is refused until it is on the public list there, with why, and
  `shut_test.go` holds it. Never serve a route around it. What a delivery may
  set off is checked against the allowed accounts in its forge's package.
- `internal/tender` is the two calls Tender makes, behind platformkit's
  `device` door. It holds a post
  to the reader's report version 1, refusing any field version 1 lacks, and
  keeps it whole in `internal/state` in place of the device's last one.
  `internal/machines` is what is kept of a device and its report.
  `internal/sync/checkouts.go` writes each device's checkouts as a snapshot
  in its own scope, and `internal/catalog/checkouts.go` shapes them.

## Rules

- Health and DORA are Orrery calculations and aggregations. Never compute a
  status, a rate, or a band in Go; push the fact and let the blueprint say
  what it means. Run `scripts/check-expressions.mts` after changing one.
- A blueprint offered to a hub that already has it only adds what it lacks.
  A changed field definition or a new `status.field` does not reach that hub;
  say so in the commit.
- Health and push run on goroutines. `/healthz` never touches the state or a
  forge.
- Logs are JSON lines on stdout. Log both branches of any decision that
  changes what Orrery shows.
- Accounts sync only when allowed: `GITHUB_ALLOWED_ACCOUNTS`,
  `GITLAB_ALLOWED_ACCOUNTS`, or the organisations `AZURE_DEVOPS_ORGANIZATIONS`
  names. Keep that gate; the GitHub App is public so it installs on several
  orgs.
- Forge tokens are renewed inside their provider and never cached elsewhere.
  GitLab replaces its refresh token on every use, so the newest is kept in
  the state, sealed with `SECRET_KEY`.
- A service is written with what the files say: its folder, kind, language,
  README, Dockerfile, tests, and icon. What people decide about it is never
  pushed; a pushed value would fight their edits.
- Never write a checkout while `sw_checkout` has no access rule on the hub,
  or while Muster cannot read whether it has one. A hub drops a rule a
  source offers, so the estate sets it; until then the reports wait in the
  state.
- `VERSION` is the version of record.
- `reader/` is a module of its own (`github.com/orchard-suite/muster/reader`)
  that Tender imports: the standard library only, and `git` on the path. Its
  exported surface (`Name`, `Version`, `Config`, `Read`, the report types) is
  a wire contract with Tender and Muster's door; a change to the report's
  shape is a new report version, never an edit of version 1. It only reads:
  never fetch, and keep `GIT_OPTIONAL_LOCKS=0` on every git call. A report
  never carries a file's name, a path above the checkout's folder, a commit
  message, or a file's contents. Commit its changes scoped `reader`; they
  release as `reader/v<version>`.

## Delivery

Agents push to main and land with `make land` (`make land BRANCH=<branch>`
from a worktree): `release-damnit land` runs the config's check, `make
check`, on the tree that lands and signs a landing proof the release
verifies. CI runs the same check on every pull request and before every release, then
versions every `feat` and `fix` since each package's last release tag, tags
it, and builds the service's image from its bare `v<version>` tag, `ghcr.io/orchard-suite/muster:<version>` for
`linux/amd64`, signed with cosign. Never edit `VERSION`, the manifest, or
`CHANGELOG.md` by hand. The reader package tags `reader/v<version>` and
builds nothing.

Last, the release moves the branch `released` to its commit, fast-forward
only, once everything it publishes is signed (`released.yml`). An estate
deploys the version `VERSION` names at that branch.

## Checks

```bash
make check
```

It runs the security scan, gofmt, `go vet`, `go test` for the service and the reader module,
and the expression check, which proves
every calculation with Orrery's own code. That last step needs an Orrery
checkout with its dependencies installed, `../orrery` by default
(`make check ORRERY=<path>` for another). CI checks out the Orrery commit
`go.mod` requires. Run it before every commit; `make land` runs it again and
signs its proof.
