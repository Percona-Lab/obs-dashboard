# Release QA per kind Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers-extended-cc:subagent-driven-development (recommended) or superpowers-extended-cc:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the release wizard's QA step start QA per kind (packages, tarballs, containers) with checkboxes, show each kind's state, and release after a partial run with a clear notice.

**Architecture:** obs-packaging#384 replaces the `qa-release` label with one label per kind and adds a `Release QA kinds: <kinds>` job to every run that does QA. The backend derives a state per kind from the newest head run whose kinds job names it, and an overall state from the kinds so the wizard's other steps are untouched. Actions add or re-add labels per kind; the Vue step renders checkboxes and per-kind sections.

**Tech Stack:** Go (backend/internal/release, backend/internal/api), Vue 3 + TypeScript + vitest (frontend).

**Spec:** `docs/superpowers/specs/2026-12-10-release-qa-kinds-design.md`

## Global Constraints

- Contract strings, exact: labels `qa-release-packages`, `qa-release-tarballs`, `qa-release-containers`; job name prefix `Release QA kinds: `; kinds `packages`, `tarballs`, `containers`, always in that order.
- Kind states, exact JSON strings: `not_started`, `starting`, `running`, `finished`, `nothing`, `failure`. Overall `QA.State` keeps its four values: `waiting`, `running`, `finished`, `failure`.
- The kinds job counts only when `Status == "completed" && Conclusion == "success"`.
- No reference to `qa-release` (the old label) or `LabelQA` remains in code after Task 2.
- Commits: `git commit -s`, no `Co-Authored-By` trailer (CLAUDE.md).
- Backend verify: `cd backend && go test ./... && go vet ./...`. Frontend verify: `cd frontend && npm test && npm run build`.

**User decisions (already made):**
- "we should have the checkboxes to choose which QA tests kind we want to run instead of the buttons."
- After a partial run: "It should state that only containers QA tests were run and allow to merge it, and also offer the option to run the remaining tests."
- Running the remaining tests must not re-run what already ran (obs-packaging#384 was reshaped for this).
- All checkboxes ticked by default; no filtering by what the release contains; no whole-kind re-run; no support for the old `qa-release` label (approved with the spec).

## Review Focus

1. A kinds job that is skipped, failed, or named with an unknown or empty kind (`Release QA kinds: `, `Release QA kinds: ${{ needs.resolve.outputs.qa_types }}`): it names no kind. Test in Task 1.
2. A project name that only looks like a kind (`ppg:releases:18:containersx`, `x:tarballs:containers`): boundary-exact matching, containers checked first. Test in Task 1.
3. `approve-qa` with an unknown kind, a repeated kind, or a kind already labelled: refused with 400 and no label added. Test in Task 2.
4. GitHub fails while adding the second of three labels: the error is returned, the first kind stays started and is audited, the others remain selectable. Test in Task 2.
5. "Re-run all failed" when two kinds were read from the same run: that run's failed jobs are re-run once, not once per kind. Test in Task 1.

---

### Task 1: Derive QA state per kind

**Goal:** `QALanes` reads a state and lanes per kind from the kinds job, and `RerunQA` works per run.

**Files:**
- Modify: `backend/internal/release/contract.go`, `contract_test.go`
- Modify: `backend/internal/release/types.go`
- Modify: `backend/internal/release/derive.go`, `derive_test.go`
- Modify: `backend/internal/release/service.go` (the `qaLabel` block near line 1049)
- Modify: `backend/internal/release/actions.go` (`RerunQA` only)
- Modify: fixtures in `actions_test.go`, `service_test.go`, `fake_github_test.go` as needed

**Interfaces (used by Tasks 2 and 3):**

```go
// contract.go
const (
	LabelQAPackages   = "qa-release-packages"
	LabelQATarballs   = "qa-release-tarballs"
	LabelQAContainers = "qa-release-containers"
	KindPackages      = "packages"
	KindTarballs      = "tarballs"
	KindContainers    = "containers"
	JobQAKindsPrefix  = "Release QA kinds: " // + kinds, comma-separated
)
var QAKinds = []string{KindPackages, KindTarballs, KindContainers}
func QALabel(kind string) string        // "" for an unknown kind
func KindOfProject(project string) string

// types.go
type QAKind struct {
	Kind  string `json:"kind"`
	State string `json:"state"` // not_started | starting | running | finished | nothing | failure
	Error string `json:"error"` // set with state failure
	URL   string `json:"url"`   // the kind's run; "" while none
}
// QA: add `Kinds []QAKind `json:"kinds"``; remove URL and runID.
// Lane: add `Kind string `json:"kind"``, and private `runID int64`, `runDone bool`.

// derive.go
func QAKindRuns(f Facts) map[string]*Run // per kind, the newest head run whose kinds job names it
func QALanes(f Facts, units []UnitState) QA // the hasQALabel parameter goes away
```

`LabelQA` stays in `contract.go` in this task (Task 2 removes it with its last uses).

**Acceptance Criteria:**
- [ ] `QA.Kinds` always holds the three kinds in canonical order, with the state table of the spec's "Reading QA state" section
- [ ] Overall state: `waiting` when every kind is `not_started`; `running` when any is `starting` or `running`; else `failure` when any is `failure` (with that kind's error in `QA.Error`); else `finished`
- [ ] Lanes carry their kind; each kind's lanes come from its own run; a multi-kind run contributes each lane once; lanes are ordered by kind, then job order
- [ ] Annotations are read for the lanes of every run in `QAKindRuns`, each run once
- [ ] `RerunQA` re-runs per run; `QARun`, `isQAFanOut` and `QA.URL`/`QA.runID` are gone
- [ ] `go test ./...` passes with every existing QA fixture moved to the new labels and a kinds job

**Verify:** `cd backend && go test ./... && go vet ./...` → PASS, no output from vet

**Steps:**

- [ ] **Step 1: Contract tests.** In `contract_test.go`:

```go
func TestKindOfProject(t *testing.T) {
	for project, want := range map[string]string{
		"ppg:releases:18":                     KindPackages,
		"ppg:releases:18:tarballs":            KindTarballs,
		"ppg:releases:18:tarballs:ssl3":       KindTarballs,
		"ppg:releases:18:containers":          KindContainers,
		"ppg:releases:18:containers:ubi9":     KindContainers,
		"x:tarballs:containers":               KindContainers,
		"ppg:releases:18:containersx":         KindPackages,
		"ppg:releases:18:xtarballs":           KindPackages,
	} {
		if got := KindOfProject(project); got != want {
			t.Errorf("KindOfProject(%q) = %q, want %q", project, got, want)
		}
	}
}

func TestQALabel(t *testing.T) {
	if QALabel(KindContainers) != "qa-release-containers" || QALabel(KindTarballs) != "qa-release-tarballs" ||
		QALabel(KindPackages) != "qa-release-packages" || QALabel("all") != "" {
		t.Fatal("QALabel")
	}
}
```

Run `go test ./internal/release -run 'TestKindOfProject|TestQALabel'` → FAIL (undefined). Implement the constants, `QAKinds`, `QALabel`, `KindOfProject` (a project is a kind when it ends with `:<kind>` or contains `:<kind>:`; containers first). → PASS.

- [ ] **Step 2: Derive tests.** Add to `derive_test.go` these helpers and tests; rewrite the existing `qaFacts`, `qaStartFacts`, `noLaneQAJobs` fixtures and the tests that call `QALanes(f, units, bool)` to the new signature, keeping what each asserts (URL assertions move to `q.Kinds[i].URL`).

```go
func kj(kinds string) Job { // a successful kinds job
	return Job{Name: JobQAKindsPrefix + kinds, Status: "completed", Conclusion: "success"}
}
func lj(id int64, project, rest, status, concl string) Job {
	return Job{ID: id, Name: JobLanePrefix + project + " / " + rest, Status: status, Conclusion: concl}
}
// kindFacts: run 1 is the finished sync run; later runs are given.
func kindFacts(labels []string, runs []Run, jobs map[int64][]Job) Facts
func hr(id int64, status, concl string) Run // head run, created mustTime()+id hours, HTMLURL "run<id>"
func kindStates(q QA) string               // "packages=not_started tarballs=... containers=..."
```

| Test | Facts | Expect |
|---|---|---|
| `TestQAKindsNothingStarted` | no QA label, sync run only | all `not_started`, state `waiting` |
| `TestQAKindsStarting` | containers label, no later run | containers `starting`, state `running` |
| `TestQAKindsContainersOnly` | containers label; run 2 completed success: `kj("containers")`, one containers lane success | containers `finished` url `run2`; others `not_started`; state `finished`; 1 lane with `Kind == "containers"` |
| `TestQAKindsTwoRuns` | containers + packages labels; run 2 as above; run 3 in progress: `kj("packages")`, CDN job in progress | containers `finished`, packages `running`, state `running`; containers lane still present |
| `TestQAKindsMultiKindRun` | all labels; run 2 completed: `kj("packages,tarballs,containers")`, one packages lane, one containers lane | packages `finished`, tarballs `nothing`, containers `finished`; 2 lanes, each once, packages first |
| `TestQAKindsCDNFailed` | packages label; run 2 completed failure: `kj("packages")`, `cj("isv","completed","failure")` | packages `failure`, error `qaErrCDN`; state `failure`, `QA.Error == qaErrCDN` |
| `TestQAKindsFanOutFailed` | packages label; run 2 completed failure: `kj("packages")`, a failed `Release / Detect QA matrix (isv)` job | packages `failure`, error `qaErrStart` |
| `TestQAKindsStrayFailedRun` | tarballs label; run 2 completed failure with only a failed `Resolve the release` job | tarballs `failure` `qaErrStart`, url `run2` |
| `TestQAKindsStrayStillGoing` | as above plus run 3 in progress with no jobs | tarballs `starting` |
| `TestQAKindsRetrySupersedes` | packages label; run 2 as `CDNFailed`; run 3 in progress with `kj("packages")` | packages `running`, url `run3` |
| `TestQAKindsLabelRemovedByHand` | no QA label; run 2 as `ContainersOnly` | containers `finished` |
| `TestQAKindsJobThatDoesNotCount` | containers label; run 2 completed success with, in turn: a skipped kinds job, a failed one, `Release QA kinds: `, `Release QA kinds: ${{ needs.resolve.outputs.qa_types }}`, `Release QA kinds: all` | containers never read from run 2 (`starting`, since run 2 neither failed nor is going) |
| `TestQAKindsSkippedLanes` | containers label; run 2 completed success: `kj("containers")`, one containers lane with conclusion `skipped` | containers `nothing`, no lanes |

Run → FAIL. Implement in `derive.go`:

- `kindsOfJob(j Job) []string`: the known kinds in a successful job named `JobQAKindsPrefix + list`; nil otherwise.
- `QAKindRuns`: walk `headRuns(f)` (newest first), first run naming a kind wins.
- Stray run: a head run newer than the sync run (third result of `SyncCards`), not the sync run, with no kind from `kindsOfJob`. No sync run means no stray runs.
- `QALanes` per the spec table; failure of a named run is "a CDN job failed" → `qaErrCDN`, or `runFailed(run)` with no lane of any kind → `qaErrStart`. For a failed stray, the kind's URL is the newest failed stray run.
- Delete `QARun` and `isQAFanOut` (and `JobQAPrefix` if nothing else uses it).

Run → PASS.

- [ ] **Step 3: `service.go`.** Replace the `qaLabel` block: for each distinct run in `QAKindRuns(*f)`, read lane annotations with the existing parallel reader; then `qa := QALanes(*f, rel.Units)`.

- [ ] **Step 4: `RerunQA`.** Guard becomes `r.Step == StepQA && r.PR != 0 && r.QA != nil`. With `lane != ""`: the lane must exist, be failed and have `runDone`, else `ErrBadRequest` (`"%s is not a failed QA lane"`, or `"%s cannot be re-run until its QA run has finished"`); call `RerunJob(jobID)`. With `lane == ""`: collect the distinct `runID`s of failed lanes with `runDone`, in lane order; none → `ErrBadRequest` `"no QA lane failed"`; call `RerunFailedJobs` once per run. Audit detail stays the failed lane names. Add to `actions_test.go`:

```go
func TestActionRerunQAAcrossRuns(t *testing.T)   // failed lanes in runs 2 and 3 → "RerunFailedJobs 2", "RerunFailedJobs 3"
func TestActionRerunQASharedRunOnce(t *testing.T) // packages and containers lanes failed in the same run → one RerunFailedJobs call
func TestActionRerunQALaneOfRunningRun(t *testing.T) // lane failed in a run still in progress → ErrBadRequest, no call
```

- [ ] **Step 5: Fixtures.** Move the remaining fixtures in `actions_test.go` / `service_test.go` that label the PR `qa-release` to a per-kind label plus a kinds job, so each test keeps its meaning. Run the Verify command → PASS.

- [ ] **Step 6: Commit** `feat(release): read QA state per kind from the kinds job`

```json:metadata
{"files": ["backend/internal/release/contract.go", "backend/internal/release/contract_test.go", "backend/internal/release/types.go", "backend/internal/release/derive.go", "backend/internal/release/derive_test.go", "backend/internal/release/service.go", "backend/internal/release/actions.go", "backend/internal/release/actions_test.go", "backend/internal/release/service_test.go"], "verifyCommand": "cd backend && go test ./... && go vet ./...", "acceptanceCriteria": ["QA.Kinds holds three kinds in canonical order with the spec's state table", "overall state derived from kinds", "lanes carry kind, each once, from their kind's run", "annotations read once per kind run", "RerunQA per run; QARun, isQAFanOut, QA.URL, QA.runID removed", "go test ./... passes"], "modelTier": "standard"}
```

---

### Task 2: Approve, retry and re-cut per kind

**Goal:** The actions and the API start and retry QA per kind, and nothing refers to the old label.

**Files:**
- Modify: `backend/internal/release/actions.go`, `actions_test.go`
- Modify: `backend/internal/release/contract.go` (remove `LabelQA`)
- Modify: `backend/internal/api/release_routes.go`, `release_routes_test.go`
- Modify: wherever the audit rows are serialised for the frontend (find the struct with the `action` JSON field in `backend/internal/release/types.go`)

**Interfaces:**

```go
func (s *Service) ApproveQA(ctx context.Context, email, id, head string, kinds []string) error
// api: body gains `Kinds []string `json:"kinds"``; the releaseService interface follows.
// audit row JSON gains `detail` (string), filled only for action approve_qa: the kinds, space-separated.
```

**Acceptance Criteria:**
- [ ] `ApproveQA` adds one label per kind in canonical order whatever the request order; allowed while another kind runs or has finished
- [ ] It refuses with `ErrBadRequest` and adds no label when `kinds` is empty, has an unknown kind, repeats a kind, or names a kind that is not `not_started` (its label is on the PR, or a run already tested it)
- [ ] On a GitHub error partway: returns the error, audits the kinds already added, invalidates the cache
- [ ] `RetryQA` is allowed when any kind is `failure`, and removes then re-adds the label of each failed kind only
- [ ] `Recut` removes `obs-sync` and the three QA labels
- [ ] `POST …/approve-qa` passes `kinds`; `git grep -n 'LabelQA\b\|"qa-release"' backend` prints nothing

**Verify:** `cd backend && go test ./... && go vet ./...` → PASS

**Steps:**

- [ ] **Step 1: Tests.** In `actions_test.go` (using the existing fixture and `callsOf` / `labelCalls` helpers), replace `TestActionApproveQA` and add:

```go
func TestActionApproveQAKinds(t *testing.T)
// ApproveQA(..., []string{"containers", "packages"}) → AddLabel calls, in order:
//   "AddLabel 415 qa-release-packages", "AddLabel 415 qa-release-containers"
// one audit row approve_qa with detail "packages containers"

func TestActionApproveQARemainingKinds(t *testing.T)
// PR labelled qa-release-containers, containers finished → ApproveQA(["packages","tarballs"]) succeeds

func TestActionApproveQARefused(t *testing.T)
// nil, []string{}, {"all"}, {"packages","packages"}, and {"containers"} on a PR that has the
// containers label → errors.Is(err, ErrBadRequest), no AddLabel call, no audit row

func TestActionApproveQAPartialFailure(t *testing.T)
// fake GitHub fails the 2nd AddLabel → error returned; calls: packages label only;
// one audit row approve_qa with detail "packages"

func TestActionRetryQAFailedKindsOnly(t *testing.T)
// containers finished, packages failure → calls: "RemoveLabel 415 qa-release-packages",
// "AddLabel 415 qa-release-packages"; nothing for containers

func TestActionRecutRemovesAllLabels(t *testing.T)
// RemoveLabel for obs-sync, qa-release-packages, qa-release-tarballs, qa-release-containers, then Dispatch
```

In `release_routes_test.go`: `approve-qa` with body `{"head":"h","kinds":["containers"]}` reaches the stub with `[]string{"containers"}`.

Run → FAIL.

- [ ] **Step 2: Implement.** `ApproveQA` guard: `r.Step == StepQA && r.PR != 0 && r.QA != nil`; then validate `kinds` against `r.QA.Kinds`: each requested kind must be known, unrepeated and in state `not_started` (a labelled kind is never `not_started`; this also refuses a kind a run already tested, which would be a whole-kind re-run). `RetryQA` guard: any kind in `failure`. `Recut`: loop over `LabelSync` and `QALabel(k)` for `QAKinds`. Remove `LabelQA`. Route: decode `kinds`, pass it on. Audit JSON: add `detail` for `approve_qa` only.

- [ ] **Step 3:** Run the Verify command and the `git grep` of the acceptance criteria → PASS, no output.

- [ ] **Step 4: Commit** `feat(release): approve, retry and re-cut QA per kind`

```json:metadata
{"files": ["backend/internal/release/actions.go", "backend/internal/release/actions_test.go", "backend/internal/release/contract.go", "backend/internal/api/release_routes.go", "backend/internal/api/release_routes_test.go", "backend/internal/release/types.go"], "verifyCommand": "cd backend && go test ./... && go vet ./... && ! git grep -n 'LabelQA\\b\\|\"qa-release\"' backend", "acceptanceCriteria": ["ApproveQA adds one label per kind in canonical order", "invalid kinds refused with no label added", "partial failure returns the error and audits what was added", "RetryQA re-adds failed kinds only", "Recut removes four labels", "approve-qa route passes kinds; no LabelQA left"], "modelTier": "standard"}
```

---

### Task 3: QA step with checkboxes and per-kind sections

**Goal:** The QA step offers the kinds as checkboxes, shows each started kind with its lanes, and says what was not tested.

**Files:**
- Modify: `frontend/src/types/release.ts`
- Modify: `frontend/src/composables/useRelease.ts`, `useRelease.test.ts`
- Modify: `frontend/src/components/release/ReleaseQaStep.vue`, `ReleaseQaStep.test.ts`
- Modify: `frontend/src/components/release/ReleaseWizard.vue`, `ReleaseWizard.test.ts` (audit line)

**Interfaces:**

```ts
export type QAKindName = 'packages' | 'tarballs' | 'containers'
export type QAKindState = 'not_started' | 'starting' | 'running' | 'finished' | 'nothing' | 'failure'
export interface QAKind { kind: QAKindName; state: QAKindState; error: string; url: string }
// QA: add kinds: QAKind[]; remove url.  Lane: add kind: QAKindName.  Audit row: add detail?: string.
async function act(id: string, action: ReleaseAction, head: string, confirmFailed = false, kinds?: QAKindName[]): Promise<boolean>
// sends `kinds` in the body only when given
```

**Fixed copy and test ids:**

| Element | `data-testid` | Text |
|---|---|---|
| checkbox row | `qa-kinds` | label `Run QA for:`; checkboxes `qa-kind-packages`, `qa-kind-tarballs`, `qa-kind-containers` labelled `Packages`, `Tarballs`, `Containers` |
| run button | `approve-qa` | `Approve & run QA` while every kind is `not_started`, else `Run selected` |
| hint under it | | `Adds one qa-release-<kind> label per ticked kind to the PR.` |
| notice | `qa-partial` | `Only the containers QA tests were run. Packages and tarballs in this release were not tested.` (lists joined with `, ` and a final ` and `; first sentence lists started kinds in canonical order, second the `not_started` ones, capitalised) |
| kind section | `qa-kind-section` | heading: kind name and state word: `starting`, `running`, `finished`, `nothing to test`, `failed to start`; link `View the run on GitHub` when `url` is safe |
| kind error | `qa-failed` | the kind's `error` |

**Acceptance Criteria:**
- [ ] The checkbox row shows while any kind is `not_started`; not-started kinds are ticked by default; started kinds are ticked and disabled; the button is disabled when no not-started kind is ticked
- [ ] Clicking the button calls `act(id, 'approve-qa', head, false, <ticked not-started kinds in canonical order>)`
- [ ] The notice shows when at least one kind was started and at least one is `not_started`; the release dialog body repeats its sentence
- [ ] Each started kind has a section with its state and its own lanes, grouped by unit inside it as today
- [ ] A failed lane's Re-run button and "Re-run all failed" show when the lane's kind is `finished` (replaces the overall `finished` test)
- [ ] Retry QA shows when any kind is `failure`, even while another kind is running
- [ ] The wizard's audit line for `approve_qa` reads `approved the QA run (packages containers)` when `detail` is set, and as today when it is not
- [ ] `npm test` and `npm run build` pass

**Verify:** `cd frontend && npm test && npm run build` → all tests pass, build succeeds

**Steps:**

- [ ] **Step 1: Types and `act`.** Update `types/release.ts`; add the `kinds` parameter to `act`. In `useRelease.test.ts` add: `act('r1','approve-qa','abc',false,['containers'])` posts a body with `kinds: ['containers']`, and a call without kinds posts no `kinds` key. Run → FAIL, implement, PASS.

- [ ] **Step 2: Step tests.** In `ReleaseQaStep.test.ts`, give the existing release factory a `kinds` array (add a helper `kinds({containers: 'finished'})` that fills the other kinds with `not_started`) and add:

```ts
it('ticks every kind by default and sends them all')
// all not_started → three checked, enabled boxes; click approve-qa →
// act called with ('r1', 'approve-qa', 'abc', false, ['packages', 'tarballs', 'containers']); button text 'Approve & run QA'

it('sends only the ticked kinds')
// untick packages and tarballs → act(..., ['containers'])

it('disables the button when nothing is ticked')

it('locks started kinds and offers the rest')
// containers finished → qa-kind-containers checked and disabled; button text 'Run selected';
// click → act(..., ['packages', 'tarballs'])

it('says what was not tested')
// containers finished, others not_started → qa-partial text is exactly
// 'Only the containers QA tests were run. Packages and tarballs in this release were not tested.'
// packages + containers finished → 'Only the packages and containers QA tests were run. Tarballs in this release were not tested.'

it('hides the checkbox row and the notice once every kind was started')

it('repeats the notice in the release dialog')

it('shows each started kind with its own lanes')
// two qa-kind-section elements; the containers lane is inside the containers section only

it('shows nothing to test for a kind without lanes')

it('offers retry when a kind failed to start while another runs')
// packages failure (error text shown in its section), containers running → retry-qa present

it('offers re-run only for lanes of a finished kind')
// failed containers lane (kind finished) has rerun-lane; failed packages lane (kind running) has none
```

Update the existing tests that rely on `qa.url`, the overall failure box and `canRerun`. Run → FAIL.

- [ ] **Step 3: Implement `ReleaseQaStep.vue`.** Keep the existing lane group markup; wrap it in a section per started kind (group key becomes kind + unit). Keep `releasable`, Skip QA and the release button logic as they are (they use the overall state). Run → PASS.

- [ ] **Step 4: Audit line.** In `ReleaseWizard.vue`, append ` (${detail})` to the `approve_qa` wording when the row has a detail; add the case to `ReleaseWizard.test.ts`.

- [ ] **Step 5:** Run the Verify command → PASS.

- [ ] **Step 6: Commit** `feat(release): choose QA kinds with checkboxes in the QA step`

```json:metadata
{"files": ["frontend/src/types/release.ts", "frontend/src/composables/useRelease.ts", "frontend/src/composables/useRelease.test.ts", "frontend/src/components/release/ReleaseQaStep.vue", "frontend/src/components/release/ReleaseQaStep.test.ts", "frontend/src/components/release/ReleaseWizard.vue", "frontend/src/components/release/ReleaseWizard.test.ts"], "verifyCommand": "cd frontend && npm test && npm run build", "acceptanceCriteria": ["checkbox row with defaults and locking", "approve-qa sends the ticked not-started kinds in canonical order", "partial-run notice with exact text, repeated in the release dialog", "one section per started kind with its lanes", "re-run tied to the lane's kind being finished", "retry offered when any kind failed", "audit line names the kinds", "npm test and npm run build pass"], "modelTier": "standard"}
```

---

## Not in this plan

- Rollout: the dashboard release must go out together with the merge of obs-packaging#384. That is a release step for a person, not a code task.
- The spec's remaining "to verify" item (how GitHub reports a skipped kinds job) is covered by `TestQAKindsJobThatDoesNotCount`: whatever its name, a job that did not succeed names no kind.
