# Multi-product support: design

Date: 2026-12-11
Upstream change: percona/obs-packaging#383

## Intent

obs-packaging#383 adds a second product, `tools`, next to `ppg`. It holds
standalone Percona tools: `percona-release` today, `telemetry-agent` and
`percona-toolkit` later. The dashboard knows only `ppg`: `tools:*` projects
are dropped by the poller and the MQ consumer, and every layer above them
names `ppg` literally.

The team wants to do for `tools`, and for any later product, everything the
dashboard does for PPG: builds, artifacts, releases, QA and CVE. Adding a
product must not need another round of special-casing.

## Upstream shape (obs-packaging#383)

| | ppg | tools |
|---|---|---|
| Unit segment | PostgreSQL major: `ppg:staging:18` | tool name: `tools:staging:percona-release` |
| Tiers today | devel, staging, releases | staging, releases |
| Subprojects | `containers`, `tarballs`, `extras`, `tde`, … | none yet; `containers` is foreseen |
| Release unit | `ppg:staging:18` + members | one per tool, `tools:staging:<tool>` → `tools:releases:<tool>` |
| Release tags | `ppg/18.6-6` | `tools/<tool>-N` |
| Product common | `ppg:common` | none |

`tools:devel` will be created later, and `tools:common` may be. The design
must show them when they exist, with no dashboard change.

"Unit" below means the third segment: a major for PPG, a tool for tools.

## Goals

- `tools` has what PPG has on every tab: Overview, Builds, Artifacts,
  Release, QA, CVEs.
- One product at a time: a product switcher in the header scopes every tab
  except Overview and Settings.
- Products are managed from the Settings tab. Adding one needs no code
  change, no config file edit and no restart.
- A tier or a product common tree appears when its projects exist.
- Existing PPG links (URLs without a product) keep working.

## Non-goals

- No discovery of products from OBS or from obs-packaging.
- No view that mixes the builds or artifacts of two products. Overview is
  the only cross-product page.
- No per-product OBS instance, credentials, Jenkins or GitHub repository:
  all products share what is configured today.
- No per-product access control.
- The legacy project shapes (`ppg:<V>`, `ppgcommon`) stay PPG-only.

## Anti-goals

- A product-specific branch in code (`if product == "tools"`). Differences
  between products come from the product's own fields or from the project
  names themselves.
- Polling projects of a top-level tree that is not in the product list.

## Approaches

1. **Explicit product list kept by the dashboard (chosen).** Predictable,
   a few fields per product, the build board stays independent of GitHub.
2. **Discover products from OBS.** Nothing to maintain, but any experimental
   tree under the root would be polled and shown, and labels would be guessed
   from OBS titles.
3. **Derive products from obs-packaging's `release-units.json`.** One source
   of truth, but Builds and Artifacts would depend on GitHub credentials,
   which are optional, and the file carries no labels.

Ricardo chose 1, and asked for the list to be edited from the Settings tab
in place of `config.yaml`.

## Design

### Product list

A product has three fields:

| Field | Example | Use |
|---|---|---|
| `id` | `tools` | first segment of the project name; cannot be changed later |
| `label` | `Tools` | switcher and context labels |
| `unit_label` | `Tool` | group titles ("PostgreSQL 18") and the context bar badge |

- The list is stored in SQLite, in order. It is the only source: there is
  no `products:` key in `config.yaml`. *(my call: one place to look)*
- An empty list is seeded with `ppg` (PPG, PostgreSQL) and `tools` (Tools,
  Tool), so the production deployment gets tools with no action. *(my call)*
- `id` must match `[a-z][a-z0-9-]*`, be unique, and not be `pr`, `common`
  or `ppgcommon`. `label` and `unit_label` must not be empty.
- The first product is the default product. The last remaining product
  cannot be removed.
- `GET /api/products` returns the list in order. The frontend builds the
  switcher and the contexts from it; no product id or label is written in
  frontend code.

### Settings

A "Products" section in Settings → General lists the products with their
three fields.

```
Products
  PPG     ppg     PostgreSQL    [↑][↓] [Edit] [Remove]
  Tools   tools   Tool          [↑][↓] [Edit] [Remove]
  [ Add product ]
```

- Add, edit (`label` and `unit_label`), reorder and remove. Changes are
  written by the same kind of users, behind the same guards, as the Access
  list in that tab. Everyone can read the list.
- A deployment without sign-in is read-only, so it keeps the seeded list.
- A change applies at once, with no restart: the poller, the MQ consumer and
  the API read the current list on each use. Adding a product starts a
  discovery pass, so its projects appear without waiting for the next
  interval. Open dashboards learn of the change over the existing event
  stream and reload the list.
- Removing a product asks for confirmation and says that its data is kept
  but hidden. Adding the same id again brings it back.

### Classification

`Classify` reads structure and takes the set of product ids:

| Project | Kind |
|---|---|
| `<product>:common[:…]` | product common |
| `<product>:releases:<unit>[:…]` | release |
| `<product>:devel[:…]`, `<product>:staging[:…]` | dev |
| `ppg:<V>[:…]` (legacy two-tier shape) | dev, only for the product `ppg` |
| `<product>:<anything else>` | unknown |
| `PR:…` | PR |
| `common[:…]` | common |
| `ppgcommon…` (legacy) | product common of `ppg`, only when `ppg` is in the list |
| first segment not a product | unknown |

Unknown projects are not polled and their events are ignored, as today. The
two legacy rows are the only places where code names `ppg`; they exist for
old stored rows and are outside the anti-goal. The same holds for the
Overview: the legacy `ppg:<V>` → staging row mapping stays for `ppg` only.

PR projects are polled whatever follows `PR:<pr>:`, as today, since `PR` is
a known tree. A PR project of a product not in the list is tagged `["pr"]`,
shows on the PR board, and gets no product context.

Removing a product hides it: its projects are no longer
polled, its stored rows stay in the database and are not deleted. *(my
call: nothing destructive behind a Remove button)*

Tags: the literal `"ppg"` becomes the product id (`["tools"]`,
`["tools","release"]`, `["tools","common"]`). A PR project is tagged with
the product found after `PR:<pr>:` (`["tools","pr"]`); a PR project with no
product there (`PR:pr-9:common:deps`) is tagged `["pr"]`. *(my call; today
it gets `["ppg","pr"]`)* Stored PPG rows already carry `"ppg"`, so no data
migration is needed. Rows of such product-less PR projects are re-tagged at
the next poll; events already stored keep the tags they were written with.

### API

- `/api/products/{product}/{tier}/{version}/…` already takes the product. It
  now answers 404 for a product that is not in the list.
- `/api/releases/ppg/{version}/…` becomes
  `/api/releases/{product}/{version}/…`. The old path is the same route with
  `product=ppg`, so nothing breaks.
- `/api/pr/…` is unchanged: a PR is not owned by one product.
- `/api/release/units`, `/api/release/releases`, `/api/release/history`,
  `/api/release/freeze` and `/api/cve/report` take `?product=<id>`; without
  it they answer for the default product. *(my call: one parameter, old
  clients keep working)*
- `/api/cve/scans` and `/api/cve/findings` accept `?product=<id>` as a
  filter (that product's staging and releases trees) but do not default to
  a product: without it they behave as before. *(my call, made during the
  build: no caller needs a default there)*
- `/api/qa` is unchanged while QA waits for upstream.
- `/api/overview` stays cross-product.

### Frontend

A product switcher sits in the header, left of the tabs. The selected
product is in the URL as `product=<id>`, omitted for the default product.
Switching product keeps the tab and resets what belongs to the old product:
context to Staging, the unit selection, the QA unit.

```
[ Tools ▾ ]   Overview  Builds  Artifacts  Release  QA  CVEs
              Staging | Releases | PR #391 · Staging        Tool: percona-release
```

- **Contexts** are built per product: `<label> Devel`, `<label> Staging`,
  Releases, and PR contexts. Devel is listed only when the product has devel
  projects. *(my call; PPG always has them, Tools gets the entry the day
  `tools:devel` exists)* To know that without loading a tier,
  `/api/products` reports for each product which of `devel`, `staging`,
  `releases` have at least one stored package.
- **PR contexts** come from PR projects of the selected product:
  `PR:<pr>:<product>:<tier>:<unit>`. The unit no longer has to be numeric. A
  PR that touches two products shows in each with its own projects.
- **Unit selector**: `lib/versions.ts` already sorts numeric keys first and
  names after. It is kept; its caption is the fixed word "Project" for every product (Ricardo, 2026-12-11).
  Absorbed subprojects stay `containers` and `tarballs` for every product.
- **Shared trees**: `<product>:common` and the root `common` show in the
  devel and staging contexts of the product, as today for PPG. Root `common`
  therefore shows under every product.
- **Tag filter**: the product tag chip is dropped from the filter row, since
  the switcher already scopes by product. A product id in an old `tags=`
  URL parameter is ignored and removed from the URL. *(my call)*
- **Context bar**: the fixed "PostgreSQL" badge shows `unit_label`.
- **Fallbacks**: wherever the code falls back to PPG Staging (an
  unresolvable context in the URL), it falls back to Staging of the selected
  product.

### Overview

Overview stays one page for all products. Rows are grouped by product, in
list order, with the product label as the section title; the root `common`
row and the PR rows form a last section. `logicalProject` applies today's
row rules to any product in the list. The CVE fix-time split (released vs
staging) counts every product.

### Release

The release contract (workflows, labels, branch names, `release-units.json`)
has no product in it and stays as it is. One release PR can hold units of
several products; the dashboard does not prevent or split that.

- The unit list, the open releases, the history and the freeze panel are
  filtered to units whose root starts with `<product>:`. A release PR or
  history entry that holds units of two products shows under both, with all
  of its units, so that a release is never shown partially.
- Units are grouped by unit segment, titled `<unit_label> <unit>` (for
  example `PostgreSQL 18`, `Tool percona-release`); numeric units sort
  descending first, names alphabetically after.
- Tag display strips the prefix up to `/`, which already works for
  `tools/percona-release-3`.

### CVEs

Image scans are keyed by project, so they need no change. The report pairs
`<product>:releases:…` with `<product>:staging:…` for the selected product
in place of the two fixed `ppg:` prefixes. The report cache is keyed by
product. The frontend groups images by unit, read from
`<product>:(staging|releases):<unit>`, numeric or not, and titles groups
with `unit_label` as on the Release tab. A product without container images
shows the existing empty state.

### QA

Not built now. obs-packaging has no nightly QA for tools yet, so the shape
of a tools QA build is unknown. Ricardo decided this part waits for
upstream. Until then the QA tab is PPG-only: it is hidden when the selected
product is not the default product. What follows is the intended direction,
to be revisited then.

The QA tab groups nightly results by PostgreSQL major. It becomes "by
unit":

- A build's product and unit come from its OBS project: the build's
  `Project` field, then the `OBS_PROJECT` parameter, matched as
  `<product>:<tier>:<unit>` for any product in the list and any tier.
- A build with no such project is given to the default product, with the
  unit found by today's rules (`SERVER_VERSION` and the other version
  parameters, the `pg-NN` label), and ignored when those find nothing. The
  nightly schedule file names no product either and also belongs to the
  default product. *(my call: "default product" is the rule, no product is
  named in code)*
- For PPG builds every identity produced today (`ProjectOf`, the major, the
  known-failure keys) must come out byte-identical, so existing marks keep
  matching.
- Units sort numeric descending first, then names alphabetically.
- `/api/qa?product=` returns only that product's builds, runs and known
  failures. The JSON keeps its field names (`major`, `majors`); the value is
  the unit. *(my call: no rename churn; the UI caption uses `unit_label`)*
- Known-failure marks are tied to a build's identity, which includes its
  project, so they need no product column.
- The schedule's units are added to the rows of the default product only.
  For any other product the schedule strip is hidden.
- Tools shows data only once obs-packaging runs nightly QA for it. Until
  then the tab shows its empty state for Tools.

## Stages

Each stage is shippable on its own; PPG behaves the same after each.

1. Product list and its Settings section, classifier, tags,
   `/api/products`, switcher, Builds, Artifacts (releases routes included),
   Overview.
2. Release tab.
3. CVEs tab.

QA is a later project (see QA above).

Until a stage lands, its tab shows data of the default product only and is
hidden when another product is selected. *(my call)*

## Left to the builder

- How the current product list reaches `Classify` and its callers, and how
  it is swapped safely while they run.
- The storage shape (a table or a row of the existing `meta` table).
- The switcher's look, within the existing header style.
- Naming of the Go and TypeScript types.
- Test layout. Every changed rule needs a test with a `tools` project next
  to the PPG one.
