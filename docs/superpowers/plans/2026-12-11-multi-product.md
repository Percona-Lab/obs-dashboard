# Multi-product Support Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers-extended-cc:subagent-driven-development (recommended) or superpowers-extended-cc:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the dashboard serve any product in a list managed from Settings (`ppg` and `tools` to start), on Builds, Artifacts, Overview, Release and CVEs.

**Architecture:** A product registry (SQLite-backed, swapped atomically in memory) is the only place that knows which first project segments are products. The classifier, the Overview row mapping and the API read it instead of naming `ppg`. The frontend fetches the list from `/api/products`, keeps the selected product in the URL, and builds its contexts from it.

**Tech Stack:** Go 1.x (chi, database/sql + SQLite), Vue 3 + TypeScript, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-11-multi-product-design.md` — read it first; this plan does not repeat its rules.

## Global Constraints

- No product id or label is written in code, except: the seed list (`ppg`/PPG/PostgreSQL, `tools`/Tools/Tool) and the two legacy shapes (`ppg:<V>`, `ppgcommon`), which apply only to the product `ppg`.
- Product id: `^[a-z][a-z0-9-]*$`, unique, not `pr`, `common`, `ppgcommon`.
- Project prefixes are always compared as whole segments (`p == base || strings.HasPrefix(p, base+":")`), never as raw string prefixes: `tool` must not match `tools:staging`.
- PPG behaviour is unchanged: every existing test keeps passing without edits to its expectations, except where a signature gains a products argument.
- Requests without a product (`?product=` absent, old `/api/releases/ppg/…` path, URL without `product=`) resolve to the default product, the first in the list.
- JSON is snake_case, as everywhere in the API.
- Commits: `git commit -s`, no `Co-Authored-By` trailer. Conventional prefixes (`feat(products): …`).
- Backend check: `cd backend && go test -race ./...`. Frontend check: `cd frontend && npm test && npm run build`.

**User decisions (already made):**
- "everything we do for PPG: builds, artifacts, releases, QA and CVE."
- "A, one product at a time" — a product switcher scopes every tab; Overview stays cross-product.
- "1, explicit product list" — no discovery from OBS or obs-packaging.
- "The products config should be changed from the settings tab in the UI."
- "QA waits for upstream." The QA tab is hidden when the selected product is not the default one. No QA code changes.
- `tools` will get a `devel` tier and maybe `tools:common` later; both must appear without a dashboard change.

## Review Focus

1. A browser holds `product=tools` (URL or open tab) and the product is removed: the UI falls back to the default product and Staging; no blank page, no request loop. → Task 6.
2. A product id that is a prefix of another (`tool` and `tools`): neither sees the other's projects in classification, queries, Release or CVE filters. → Tasks 2, 8, 9.
3. The product list changes while the poller and the MQ consumers run: no data race, and the next classification uses the new list. → Task 1 (`-race` test), Task 3.
4. A PR project with no product, or with a product not in the list (`PR:pr-9:common:deps`, `PR:pr-5:foo:staging:1`): still polled, tagged `["pr"]`, on the PR board, in no product context. → Tasks 2, 5.
5. Old links: `?tags=ppg`, `/api/releases/ppg/17/packages`, a URL with no `product=`: same result as before. → Tasks 3, 6.

## File Structure

| File | Responsibility |
|---|---|
| `backend/internal/model/types.go` | `Product` type |
| `backend/internal/store/products.go` (new) | `products` table: load, save |
| `backend/internal/product/registry.go` (new) | validation, seed, in-memory list, mutations, change hook |
| `backend/internal/obs/classifier.go` | structural classification against a `ProductSet` |
| `backend/internal/api/products.go` (new) | `/api/products`, `/api/settings/products…` |
| `backend/internal/api/overview.go`, `handlers.go`, `server.go`, `release_routes.go`, `cve_report.go` | product-aware routes |
| `frontend/src/composables/useProducts.ts` (new) | product list, selected product |
| `frontend/src/lib/contexts.ts` | contexts built from a product |
| `frontend/src/components/ProductSwitcher.vue` (new) | header switcher |
| `frontend/src/components/ProductsCard.vue` (new), `composables/useSettingsProducts.ts` (new) | Settings section |

---

## Stage 1 — product list, Builds, Artifacts, Overview

### Task 1: Product registry

**Goal:** A validated, ordered, persisted product list that can be read concurrently and changed at run time.

**Files:**
- Modify: `backend/internal/model/types.go`
- Create: `backend/internal/store/products.go`, `backend/internal/store/products_test.go`
- Modify: `backend/internal/store/db.go` (schema)
- Create: `backend/internal/product/registry.go`, `backend/internal/product/registry_test.go`

**Acceptance Criteria:**
- [ ] An empty table is seeded with `ppg`/`PPG`/`PostgreSQL` then `tools`/`Tools`/`Tool`; a non-empty table is never re-seeded.
- [ ] Add, Update, Remove and Move persist and survive a new `NewRegistry` on the same database, order included.
- [ ] Invalid ids (`""`, `Tools`, `1x`, `a b`, `pr`, `common`, `ppgcommon`), empty label or unit label → `ErrInvalid`; duplicate id → `ErrExists`; unknown id → `ErrNotFound`; removing the last product → `ErrLast`.
- [ ] `List`, `Has`, `Default` are safe while another goroutine mutates (`go test -race`).
- [ ] The change hook runs once after each successful mutation, not after a failed one.

**Verify:** `cd backend && go test -race ./internal/product/ ./internal/store/` → ok

**Interfaces:**

```go
// model
type Product struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	UnitLabel string `json:"unit_label"`
}

// store — table: products(id TEXT PRIMARY KEY, label TEXT NOT NULL,
// unit_label TEXT NOT NULL, position INTEGER NOT NULL)
func LoadProducts(db *sql.DB) ([]model.Product, error)   // ordered by position
func SaveProducts(db *sql.DB, list []model.Product) error // one transaction, replaces all rows

// product
var ErrInvalid, ErrExists, ErrNotFound, ErrLast error
func NewRegistry(db *sql.DB) (*Registry, error)            // loads; seeds when empty
func (r *Registry) List() []model.Product                  // copy, in order
func (r *Registry) Has(id string) bool
func (r *Registry) Get(id string) (model.Product, bool)
func (r *Registry) Default() model.Product                 // first in the list
func (r *Registry) Add(p model.Product) error              // appended last
func (r *Registry) Update(id, label, unitLabel string) error
func (r *Registry) Remove(id string) error
func (r *Registry) Move(id string, up bool) error          // no-op at either end
func (r *Registry) OnChange(fn func())                     // one hook; called outside the lock
```

**Steps:**

- [ ] **Step 1:** Write `products_test.go`: `TestSaveLoadProductsKeepsOrder`, `TestLoadProductsEmpty`.
- [ ] **Step 2:** Add the table to the schema in `db.go` and implement `LoadProducts`/`SaveProducts`. Run the store tests.
- [ ] **Step 3:** Write `registry_test.go`, one test per acceptance criterion: `TestSeedOnEmpty`, `TestNoReseed`, `TestMutationsPersist`, `TestValidation` (table of the ids above), `TestRemoveLast`, `TestMoveAtEnds`, `TestOnChangeOnlyOnSuccess`, `TestConcurrentReadWrite` (readers call `Has` in a loop while a writer adds and removes).
- [ ] **Step 4:** Implement the registry. Keep the list in an `atomic.Pointer[[]model.Product]`; mutations take a mutex, write with `SaveProducts`, then swap the pointer, then call the hook. A failed save leaves memory unchanged.
- [ ] **Step 5:** `go test -race ./internal/product/ ./internal/store/`, then commit: `feat(products): product registry stored in SQLite`.

### Task 2: Structural classifier

**Goal:** `Classify` and `ProjectTags` work for any product in the list and name no product except in the two legacy rows.

**Files:**
- Modify: `backend/internal/obs/classifier.go`, `backend/internal/obs/classifier_test.go`
- Modify: `backend/internal/obs/poller.go`, `backend/internal/mq/consumer.go` and their tests (callers)
- Modify: `backend/cmd/obsboard/main.go` (pass the registry)

**Acceptance Criteria:**
- [ ] Every row of the spec's Classification table has a test case, for `ppg` and for `tools`.
- [ ] `tools:foo`, `tools`, `tools:releases` → `KindUnknown`. `ppg:17`, `ppg:17:containers` → `KindDev` only when `ppg` is in the list; `ppgcommon` likewise → product common.
- [ ] Tags: `tools:staging:percona-release` → `["tools"]`; `tools:releases:percona-release` → `["tools","release"]`; `tools:common:x` → `["tools","common"]`; `PR:pr-1:tools:staging:x` → `["tools","pr"]`; `PR:pr-9:common:deps` → `["pr"]`; `PR:pr-5:foo:staging:1` → `["pr"]`; `common:deps` → `["common"]`.
- [ ] With products `tool` and `tools`: `tools:staging:x` has tag `tools`, not `tool`.
- [ ] All existing PPG expectations in `classifier_test.go`, `poller_test.go`, `consumer_test.go` pass unchanged (only call signatures change).

**Verify:** `cd backend && go test -race ./internal/obs/ ./internal/mq/` → ok

**Interfaces:**

```go
// obs
type ProductSet interface{ Has(id string) bool } // *product.Registry satisfies it

const KindProductCommon // replaces KindPPGCommon everywhere

func Classify(project string, products ProductSet) ProjectKind
func ProjectTags(project string, products ProductSet) []string
// ProductOf is the product a logical project belongs to: the first segment,
// or the segment after "PR:<pr>:" for PR projects; "" when that segment is
// not in products. "ppgcommon" yields "ppg" when ppg is in products.
func ProductOf(project string, products ProductSet) string

func NewPoller(client *Fleet, db *sql.DB, interval time.Duration, h *hubpkg.Hub,
	ws *workingset.WorkingSet, gate PollGate, products ProductSet) *Poller
// Trigger asks for a discovery pass now; non-blocking, coalesces.
func (p *Poller) Trigger()

// mq
func NewConsumer(inst *obs.Instance, fleet *obs.Fleet, db *sql.DB, h *hubpkg.Hub,
	ws *workingset.WorkingSet, products obs.ProductSet) *Consumer
```

**Steps:**

- [ ] **Step 1:** Extend `classifier_test.go` with a table test `TestClassifyProducts` and `TestProjectTagsProducts` holding the cases above, using a `map[string]bool`-backed test `ProductSet` (`ppg`+`tools`, and a second set `tool`+`tools`). Add `TestProductOf`. Run: they fail to compile.
- [ ] **Step 2:** Rewrite the classifier to the table. Dev means second segment `devel` or `staging`; the legacy `ppg:<V>` row applies when the first segment is `ppg` and the second is none of `common`, `releases`, `devel`, `staging`.
- [ ] **Step 3:** Update every caller (`grep -rn "Classify(\|ProjectTags(\|KindPPGCommon" backend`). The poller and the consumer keep a `ProductSet` field. `Trigger` sends on a `chan struct{}` of capacity 1 that `Run` selects on next to the ticker; it runs `tick` even when the presence gate is idle.
- [ ] **Step 4:** Add `TestPollerTriggerRunsTick` and `TestPollerSkipsNonProductProject` (a `foo:staging:1` project in discovery produces no package) to `poller_test.go`.
- [ ] **Step 5:** In `main.go` create the registry right after the database opens and pass it to `NewPoller` and `NewConsumer`. `go test -race ./...`, commit: `feat(products): classify projects against the product list`.

### Task 3: Products API

**Goal:** Read and manage the product list over HTTP; product routes reject products not in the list; open dashboards hear about changes.

**Files:**
- Create: `backend/internal/api/products.go`, `backend/internal/api/products_test.go`
- Modify: `backend/internal/api/server.go`, `backend/internal/api/handlers.go`, `backend/internal/api/release_artifacts.go`
- Modify: `backend/internal/store/packages.go` (tiers query)
- Modify: `backend/internal/hub/message.go`
- Modify: `backend/cmd/obsboard/main.go`

**Acceptance Criteria:**
- [ ] `GET /api/products` → `{"products":[{"id":"ppg","label":"PPG","unit_label":"PostgreSQL","tiers":["devel","staging","releases"]}, …]}` in list order. `tiers` lists, in that fixed order, the tiers with at least one stored package under `<id>:<tier>`; `[]` when none. Public, like other reads.
- [ ] `POST /api/settings/products` `{id,label,unit_label}` → 201 with the product. `PUT /api/settings/products/{id}` `{label,unit_label}` → 200. `DELETE /api/settings/products/{id}` → 204. `POST /api/settings/products/{id}/move` `{"direction":"up"|"down"}` → 204.
- [ ] Errors: `ErrInvalid` → 400, `ErrNotFound` → 404, `ErrExists` and `ErrLast` → 409, each with a one-line plain-text reason.
- [ ] The four write routes sit behind `authSvc.RequireUser` and `authSvc.CheckOrigin`, like `/api/settings/users`: unauthenticated → 401.
- [ ] `/api/products/{product}/{tier}/{version}/…` → 404 when `{product}` is not in the list.
- [ ] `/api/releases/{product}/{version}/packages|repos|artifacts` replaces the `ppg`-only route; `/api/releases/ppg/17/packages` returns what it returned before; an unknown product → 404.
- [ ] After any successful mutation: one SSE message `{"type":"products_changed","data":null}`, and, for an add, `poller.Trigger()`.

**Verify:** `cd backend && go test -race ./internal/api/ ./internal/store/` → ok

**Interfaces:**

```go
// store: tiers ("devel","staging","releases") with packages, per first segment.
func QueryProductTiers(db *sql.DB) (map[string]map[string]bool, error)

// hub
func ProductsChanged() []byte

// api
type ProductRegistry interface {
	obs.ProductSet
	List() []model.Product
	Default() model.Product
	Add(model.Product) error
	Update(id, label, unitLabel string) error
	Remove(id string) error
	Move(id string, up bool) error
}
// NewRouter gains a products ProductRegistry parameter, after fleet.
// productParam reads {product}; 404 and false when it is not in the list.
func productParam(w http.ResponseWriter, r *http.Request, products obs.ProductSet) (string, bool)
// productQuery reads ?product=; "" means the default product; 404 and false
// when given and not in the list. Used by Tasks 8 and 9.
func productQuery(w http.ResponseWriter, r *http.Request, products ProductRegistry) (string, bool)
```

**Steps:**

- [ ] **Step 1:** Write `products_test.go` with a fake registry and an in-memory database: `TestProductsList` (tiers from seeded packages, including a `tool`/`tools` pair to pin segment matching), `TestProductsWritesNeedUser`, `TestProductsAddUpdateRemoveMove`, `TestProductsErrorCodes`, `TestBuildRoutesUnknownProduct404`, `TestReleasesRouteByProduct` (seed `ppg:releases:17` and `tools:releases:percona-release`; each product sees only its own), `TestProductQueryDefault`.
- [ ] **Step 2:** Implement `QueryProductTiers` from `SELECT DISTINCT project FROM packages`, splitting in Go.
- [ ] **Step 3:** Implement the handlers and mount them. In `handlers.go` and `release_artifacts.go` replace the literal `"ppg:releases"` with `product + ":releases"`.
- [ ] **Step 4:** In `main.go`: `registry.OnChange(func() { h.Notify(hub.ProductsChanged()); poller.Trigger() })` (triggering on every change is fine; a pass is cheap and bounded).
- [ ] **Step 5:** `go test -race ./...`, commit: `feat(products): products API and settings endpoints`.

### Task 4: Overview for every product

**Goal:** The Overview snapshot covers all products with the same row rules.

**Files:**
- Modify: `backend/internal/api/overview.go`, `backend/internal/api/overview_test.go`, `backend/internal/api/server.go`

**Acceptance Criteria:**
- [ ] `logicalProject("tools:staging:percona-release:containers:x", …)` → `tools:staging:percona-release`; `tools:releases:percona-release` → itself; `tools:common:deps` → `tools:common`; `tools:foo` → `""`; `foo:staging:1` → `""`.
- [ ] `ppg:17:containers` → `ppg:staging:17` (legacy) only for `ppg`; `tools:17` → `""`.
- [ ] The CVE fix-time split counts `<product>:releases:` as released and `<product>:staging:` as staging for every product in the list.
- [ ] Existing overview tests pass unchanged apart from the added argument.

**Verify:** `cd backend && go test -race ./internal/api/ -run Overview` → ok

**Steps:**

- [ ] **Step 1:** Add `TestLogicalProjectProducts` (the cases above) and `TestOverviewFixTimeAllProducts` (one closed period in `tools:releases:x`, one in `ppg:staging:18`; both counted).
- [ ] **Step 2:** Change `logicalProject(project string, products obs.ProductSet) string` and `tierRow(product, tier, version string, sub []string)`; thread `products` through `buildOverviewSnapshot` and `overviewHandler`. Decide released/staging from the row's second segment, not from a `ppg:` prefix.
- [ ] **Step 3:** Run the tests, commit: `feat(products): overview rows for every product`.

### Task 5: Frontend product model and contexts

**Goal:** Pure frontend pieces: the product list composable and contexts built from a product.

**Files:**
- Modify: `frontend/src/types/api.ts`
- Create: `frontend/src/composables/useProducts.ts`, `frontend/src/composables/useProducts.test.ts`
- Modify: `frontend/src/lib/contexts.ts`; create `frontend/src/lib/contexts.test.ts` if absent
- Modify: `frontend/src/lib/project.ts` (comment only if logic already generic)

**Acceptance Criteria:**
- [ ] `boardContexts(tools with tiers [staging,releases])` → one context: label `Tools Staging`, apiBase `/api/products/tools/staging`, prefix `tools:staging`, allowedSubprojects `['containers','tarballs']`. With `devel` in tiers, `Tools Devel` comes first.
- [ ] `artifactsContexts` adds `Releases` (apiBase `/api/releases/tools`, prefix `tools:releases`) after Staging, whether or not `releases` is in tiers.
- [ ] Staging is always present, even with `tiers: []`.
- [ ] `prArtifactsContexts(groups, 'tools')` yields `PR #7 · Staging` with prefix `PR:pr-7:tools:staging` for a package in `PR:pr-7:tools:staging:percona-release`; yields nothing for `PR:pr-7:ppg:staging:18`, `PR:pr-9:common:deps`, or with product `tool`.
- [ ] For `ppg`, all three functions return exactly what `PPG_DEVEL_CONTEXT`, `PPG_STAGING_CONTEXT`, `RELEASES_CONTEXT` and today's `prArtifactsContexts` give.
- [ ] `useProducts().selectedId` set to an id not in the list resolves `selected` to the first product; an empty list (fetch failed) resolves to the built-in fallback `{id:'ppg',label:'PPG',unit_label:'PostgreSQL',tiers:['devel','staging','releases']}` so the board still renders.

**Verify:** `cd frontend && npx vitest run src/lib/contexts.test.ts src/composables/useProducts.test.ts` → pass

**Interfaces:**

```ts
// types/api.ts
export type Tier = 'devel' | 'staging' | 'releases'
export interface Product { id: string; label: string; unit_label: string; tiers: Tier[] }

// lib/contexts.ts — the three PPG_* constants are removed
export function stagingContext(p: Product): Context
export function boardContexts(p: Product): Context[]        // [devel?], staging
export function artifactsContexts(p: Product): Context[]    // [devel?], staging, releases
export function prArtifactsContexts(groups: PRGroup[], productId: string): Context[]

// composables/useProducts.ts — module-level singleton state
export function useProducts(): {
  products: Ref<Product[]>
  selectedId: Ref<string>            // '' = default
  selected: ComputedRef<Product>
  isDefault: ComputedRef<boolean>    // selected is the first product
  load: () => Promise<void>          // GET /api/products
}
```

**Steps:**

- [ ] **Step 1:** Write both test files from the acceptance criteria.
- [ ] **Step 2:** Implement. The numeric-only check on the PR unit segment (`/^\d+$/`) is dropped; a unit segment must merely exist.
- [ ] **Step 3:** Run the two test files, commit: `feat(products): frontend product list and per-product contexts`. (`App.vue` still imports the removed constants; Task 6 fixes it — do Tasks 5 and 6 on the same branch before building.)

### Task 6: Product switcher and app wiring

**Goal:** Selecting a product in the header scopes Builds, Artifacts, Release and CVEs; the choice lives in the URL.

**Files:**
- Create: `frontend/src/components/ProductSwitcher.vue`, `frontend/src/components/ProductSwitcher.test.ts`
- Modify: `frontend/src/components/AppHeader.vue`, `frontend/src/App.vue`, `frontend/src/components/ContextBar.vue`, `frontend/src/components/PRBoard.vue`
- Modify: `frontend/src/composables/useUrlState.ts`, `frontend/src/composables/useRealtimeStream.ts`
- Modify: `frontend/src/components/VersionSelector.vue`, `frontend/src/components/ArtifactsVersionBar.vue` (caption)
- Test: `frontend/src/composables/useUrlState.test.ts` (create if absent)

**Acceptance Criteria:**
- [ ] The switcher shows every product label; with one product it renders as plain text, not a dropdown.
- [ ] URL: `product=<id>` is written only for a non-default product; on load it selects that product; an unknown id selects the default and is removed from the URL.
- [ ] Switching product keeps the tab, sets both contexts to that product's Staging, and clears `version`, `aversion` and the QA unit.
- [ ] An unresolvable `ctx`/`actx` falls back to the selected product's Staging.
- [ ] `tags=` values equal to any product id are dropped on load and never written back; the product tag chip is not shown in the tag filter.
- [ ] The context bar badge and the selector caption show `unit_label`.
- [ ] The QA tab is not offered when the selected product is not the default; loading `tab=qa&product=tools` lands on the Overview tab.
- [ ] A `products_changed` stream message reloads the list; if the selected product is gone, the default is selected.
- [ ] With only `ppg` selected, the board, artifacts and URLs are identical to before (existing tests pass).

**Verify:** `cd frontend && npm test && npm run build` → pass, no type errors

**Steps:**

- [ ] **Step 1:** Write `ProductSwitcher.test.ts` (renders labels, emits `select` with the id, single product is text) and `useUrlState` tests: `product param round trip`, `unknown product falls back`, `product tags are stripped`, `qa tab with non-default product`.
- [ ] **Step 2:** Build the switcher (`props: products, selectedId`; `emits: select(id)`) in the header's existing control style and place it left of the tabs.
- [ ] **Step 3:** In `App.vue` replace the three constants with `boardContexts(selected)`, `artifactsContexts(selected)` and `prArtifactsContexts(prGroups, selected.id)`; PR board contexts likewise keep only PR projects whose `PR:<pr>:` is followed by the selected product id. Call `load()` before URL hydration resolves contexts (the pending-key mechanism in `useUrlState` already waits for context lists).
- [ ] **Step 4:** Extend `useUrlState` with `productId: Ref<string>` and `productIds: Ref<string[]>`; apply the URL rules above.
- [ ] **Step 5:** Handle `products_changed` next to `instance_health` in `useRealtimeStream.ts`.
- [ ] **Step 6:** `npm test && npm run build`, commit: `feat(products): product switcher scoping the board and artifacts`.

### Task 7: Settings section and Overview grouping

**Goal:** Manage products from Settings → General; Overview groups rows by product.

**Files:**
- Create: `frontend/src/composables/useSettingsProducts.ts`, `frontend/src/components/ProductsCard.vue`, `frontend/src/components/ProductsCard.test.ts`
- Modify: `frontend/src/components/SettingsPanel.vue`
- Modify: `frontend/src/components/OverviewPanel.vue`, `frontend/src/lib/overview.ts` and its test
- Modify: `README.md`

**Acceptance Criteria:**
- [ ] The card lists label, id, unit label per product, with up/down, Edit and Remove; the first row's up and the last row's down are disabled; Remove is disabled when one product is left.
- [ ] Add form: id, label, unit label; a server 400/409 reason is shown under the form and the fields are kept.
- [ ] Edit changes label and unit label only; the id field is read-only.
- [ ] Remove asks `Remove <label>? Its builds and artifacts are hidden, not deleted.` and does nothing when declined.
- [ ] A signed-out user sees the list without any button or form.
- [ ] After each successful change the shared product list (`useProducts().load()`) is reloaded.
- [ ] Overview: `groupOverviewProjects(projects, products)` returns one section per product in list order, titled with the product label, holding the rows whose first segment is that id; then one section titled `Shared and PRs` with `common` and `PR:*` rows; empty sections are omitted.
- [ ] README has a short "Products" section: where the list is managed, the seed, that removing hides.

**Verify:** `cd frontend && npm test && npm run build` → pass

**Interfaces:**

```ts
// useSettingsProducts.ts — each call resolves to null or the server's error text,
// like useSettingsUsers
add(p: {id: string; label: string; unit_label: string}): Promise<string | null>
update(id: string, label: string, unit_label: string): Promise<string | null>
remove(id: string): Promise<string | null>
move(id: string, direction: 'up' | 'down'): Promise<string | null>

// lib/overview.ts
export interface OverviewSection<T> { key: string; title: string; rows: T[] }
export function groupOverviewProjects<T extends { project: string }>(
  rows: T[], products: Product[]): OverviewSection<T>[]
```

**Steps:**

- [ ] **Step 1:** Write `ProductsCard.test.ts` (one test per criterion, `fetch` mocked as in `SettingsPanel.test.ts`) and `groupOverviewProjects` tests, including products `tool`/`tools`.
- [ ] **Step 2:** Implement the composable and the card following `useSettingsUsers` and the Access section; mount the card in the General sub-tab below Access.
- [ ] **Step 3:** Implement the grouping and render section titles in `OverviewPanel.vue` wherever the per-project rows are listed.
- [ ] **Step 4:** Add the README section. `npm test && npm run build`, commit: `feat(products): manage products from Settings; group Overview by product`.

---

## Stage 2 — Release tab

### Task 8: Release tab per product

**Goal:** The Release tab shows the units, open releases, history and freeze state of the selected product.

**Files:**
- Modify: `backend/internal/api/release_routes.go`, `backend/internal/api/release_routes_test.go`
- Modify: `frontend/src/composables/useRelease.ts`, `frontend/src/lib/unitGroups.ts` and their tests
- Modify: `frontend/src/components/release/ReleaseUnitList.vue`, `FreezeCard.vue`/`FreezePicker.vue` (callers of `groupUnits`)

**Acceptance Criteria:**
- [ ] `GET /api/release/units?product=tools` returns only units whose `unit` is `tools` or starts with `tools:`; without `product` → the default product's units; unknown product → 404. Same rule for `/api/release/freeze`.
- [ ] `/api/release/releases?product=` keeps a release when at least one of its units belongs to the product, and then returns all of that release's units. Same for `/api/release/history`; `more` still reflects the unfiltered page.
- [ ] A release with units of `ppg` and `tools` appears under both products.
- [ ] Write routes (cut, QA, freeze, release) are unchanged and take no product.
- [ ] `groupUnits(units, 'Tool')` on `tools:staging:percona-release` and `tools:staging:telemetry-agent` → groups titled `Tool percona-release`, `Tool telemetry-agent`, alphabetical. `groupUnits(units, 'PostgreSQL')` on PPG units → `PostgreSQL 18`, `PostgreSQL 17`, … descending, exactly as today; a unit with no third segment → `Common`, last.
- [ ] The frontend sends `product=<selected id>` on the four reads and refetches when the product changes.

**Verify:** `cd backend && go test -race ./internal/api/ -run Release` and `cd frontend && npx vitest run src/lib src/composables/useRelease.test.ts src/components/release` → pass

**Steps:**

- [ ] **Step 1:** Backend tests with the existing fake `ReleaseService`: `TestReleaseUnitsByProduct`, `TestReleaseSnapshotMixedProducts`, `TestReleaseHistoryByProduct`, `TestReleaseFreezeByProduct`, `TestReleaseUnknownProduct404`, each including a `tool`-named unit to pin segment matching.
- [ ] **Step 2:** `mountRelease` gains the `ProductRegistry`; the four GET handlers call `productQuery` and filter the service result with a local `inProduct(unit, product string) bool`. The service and its caches are not touched.
- [ ] **Step 3:** Frontend tests for `groupUnits` (cases above), then change its signature to `groupUnits(units: UnitRow[], unitLabel: string)`; numeric keys descending first, then names alphabetically, `common` last.
- [ ] **Step 4:** Pass the product in `useRelease.ts` and watch `useProducts().selected`.
- [ ] **Step 5:** Run both checks, commit: `feat(release): release tab per product`.

---

## Stage 3 — CVEs tab

### Task 9: CVEs tab per product

**Goal:** The CVE report and views work for the selected product, with non-numeric units.

**Files:**
- Modify: `backend/internal/api/cve_report.go`, `backend/internal/api/cve_report_test.go`
- Modify: `backend/internal/cvereport/released.go`, `released_test.go`
- Modify: `backend/internal/api/handlers.go` (`/api/cve/scans`, `/api/cve/findings`)
- Modify: `frontend/src/composables/useCveReport.ts`, `frontend/src/lib/cveReport.ts`, `frontend/src/components/cve/CveReleasedView.vue`, `CveByImageView.vue` and their tests

**Acceptance Criteria:**
- [ ] `GET /api/cve/report?product=tools` is built from scans under `tools:staging` and `tools:releases`; without `product` → default product; unknown → 404.
- [ ] Two products requested within the cache TTL get their own reports (cache key is the product id).
- [ ] `stagingProjectOf("tools:releases:x:containers")` → `tools:staging:x:containers`; `ppg:releases:18:containers` → `ppg:staging:18:containers`; a project whose second segment is not `releases` is returned unchanged.
- [ ] `/api/cve/scans` and `/api/cve/findings` accept `product=`; with it and no `project=`, results are limited to that product's `staging` and `releases` trees. An explicit `project=` keeps today's behaviour.
- [ ] `imagesSummary(images, 'Tool')` → `2 images · Tool percona-release, telemetry-agent · ubi9`; `imagesSummary(images, 'PostgreSQL')` → `6 images · PostgreSQL 17, 18 · ubi8, ubi9` (numeric ascending; names alphabetical after numbers).
- [ ] The released view titles images with `<unit_label> <unit>`; a product with no images shows the existing empty state.

**Verify:** `cd backend && go test -race ./internal/api/ ./internal/cvereport/` and `cd frontend && npx vitest run src/lib src/components/cve src/composables/useCveReport.test.ts` → pass

**Steps:**

- [ ] **Step 1:** Backend tests: `TestCveReportByProduct`, `TestCveReportCachePerProduct`, `TestStagingProjectOfAnyProduct`, `TestCveScansByProduct`.
- [ ] **Step 2:** `cveReportHandler(db, cache, products)` uses `productQuery`; `stagingProjectOf` swaps the second segment and drops the two prefix constants.
- [ ] **Step 3:** Frontend tests for `imagesSummary` and the released view title; replace `pgMajor` in both files with one exported `unitOf(project: string): string | null` in `lib/cveReport.ts` matching `^[^:]+:(?:staging|releases):([^:]+)`.
- [ ] **Step 4:** `useCveReport` sends the product and refetches on change.
- [ ] **Step 5:** Run both checks, then the full suites (`go test -race ./...`, `npm test && npm run build`), commit: `feat(cve): CVE report per product`.

---

## Final check (after Task 9)

- [ ] `grep -rnE '"ppg|ppg:' backend --include='*.go' | grep -v _test` shows only: the seed, the two legacy classifier/overview rows, comments, the `db.go` backfill migration, and `internal/qa` (untouched by decision).
- [ ] `grep -rn "ppg" frontend/src | grep -v -E "test|Fixtures|qa"` shows only comments and the `useProducts` fallback.
- [ ] Run the dev stack (`task dev`), select Tools: `tools:staging:percona-release` builds and artifacts show; add and remove a throwaway product in Settings and watch a second tab follow.
