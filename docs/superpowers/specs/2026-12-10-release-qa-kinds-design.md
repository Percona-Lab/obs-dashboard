# Release QA per kind: design

Date: 2026-12-10
Upstream change: percona/obs-packaging#384

## Intent

Some releases exist only to ship container images. Until now the release
wizard's QA step had one button, "Approve & run QA", which ran every QA lane
of the release. The person making the release should choose which kinds of
QA tests run (packages, tarballs, containers), release after a partial run
knowing what was not tested, and be able to run the remaining kinds later
without re-running what already ran.

obs-packaging#384 makes this possible and, at the same time, breaks the
current dashboard: the `qa-release` label is removed, so today's
"Approve & run QA" starts nothing once #384 is merged.

## Upstream contract (obs-packaging#384)

- Three labels on the release PR, one per kind: `qa-release-packages`,
  `qa-release-tarballs`, `qa-release-containers`. `qa-release` no longer
  exists.
- Adding one label starts one run of `obs-release-pr.yml` that tests only
  that kind. Each such run is in its own concurrency group, so several
  labels give several runs on the same head, side by side.
- On any other event (push, reopen, `obs-sync` added, dispatch) one run
  tests every kind whose label is on the PR.
- Every run that decided to do QA has a job named
  `Release QA kinds: <kinds>`, where `<kinds>` is a comma-separated subset
  of `packages,tarballs,containers` in that order. It succeeds before the
  CDN wait and whatever the CDN wait or the fan-out do later. It counts
  only when its conclusion is success.
- A kind named by that job whose run ends with no lane of that kind had
  nothing to test. A kind named by no run was not started.
- A lane's kind comes from its project: `containers` when the project is or
  is under a `:containers` subproject (checked first), `tarballs` when it is
  or is under a `:tarballs` subproject, `packages` otherwise.
- The CDN wait is skipped only for a run whose kinds are exactly
  `containers`.

## Goals

- Choose the QA kinds to run with checkboxes, all ticked by default.
- Show the state of each kind and its lanes.
- After a partial run: say which kinds were not tested, allow the release,
  and offer to run the kinds not yet started.
- Keep Retry QA, re-run of failed lanes, Skip QA and "Update to latest
  main" working with several QA runs.

## Non-goals

- No support for the old `qa-release` label. Every use of it is removed. A
  PR still carrying it at rollout shows QA as not started (upstream says no
  open PR carries it).
- No filtering of the checkboxes by what the release contains. The
  dashboard cannot know it in advance; such a kind ends as "nothing to
  test".
- No way to start a finished kind again as a whole. Its failed lanes can be
  re-run, as today.

## Anti-goals

- A release after a partial run that reads like a full QA pass.
- Retry QA or "run the rest" starting a kind the user did not ask for.
- Results of an earlier kind disappearing when a later kind starts.

## Approaches

1. **Kinds from the `Release QA kinds` job (chosen).** For each kind, the
   dashboard takes the newest run on the PR head whose kinds job names it,
   and reads that kind's lanes from that run. Exact in every case the
   workflow can produce, including a run that tests several kinds and a
   kind with nothing to test. Needs the job upstream, which #384 now has.
2. **Kinds from the run name.** Rejected: GitHub fixes the run name when
   the run is created, before the workflow decides whether QA runs, so it
   would claim kinds that never ran (push without `obs-sync`, failed
   populate, dispatch, label removed while queued).
3. **Guess from labels and lane names alone.** Rejected: cannot tell "run
   not started yet" from "nothing to test", so "QA finished" would be a
   guess.

A first version with two buttons ("all" / "containers only") was replaced
by checkboxes once upstream moved to one label per kind.

## Design

### Reading QA state (`backend/internal/release`)

`contract.go`: replace `LabelQA` with the three labels and a kind-to-label
table in canonical order (packages, tarballs, containers). Add
`JobQAKindsPrefix = "Release QA kinds: "`. `contract_test.go` follows.

`derive.go`: `QALanes` derives a state per kind, then the overall state.

Per kind, with `run` = the newest head run (from `headRuns`) that has a
successful kinds job naming the kind:

| Condition | Kind state |
|---|---|
| no such run, label not on the PR | `not_started` |
| no such run, label on the PR, a stray run failed and none is still going | `failure` (could-not-start text) |
| no such run, label on the PR, otherwise | `starting` |
| a CDN wait job of `run` failed | `failure` (CDN error text) |
| `run` failed and has no lane of any kind | `failure` (could-not-start text) |
| `run` not completed | `running` |
| `run` completed, at least one lane of the kind | `finished` |
| `run` completed, no lane of the kind | `nothing` |

A stray run is a head run created after the sync run that has no successful
kinds job: a run that died before deciding on QA (for example `resolve`
failed). It cannot be tied to a kind, so it counts against every labelled
kind that no run names. This replaces the fallback in today's `QARun`, and
keeps Retry QA reachable.

A kind whose label was removed by hand while a run names it is still read
from that run (the run happened); only the rows without a run depend on the
label.

"Newest run" is deliberate. Runs of an older head are not head runs, so a
push never mixes results. On the same head, a later run that names the kind
(a retry, a re-added `obs-sync`, a dispatch) is what is being tested now:
the kind goes back to `running` and shows that run's lanes, as QA does
today. What must not happen is a run for one kind hiding another kind's
results, and it cannot, since each kind is read from a run that names it.

Lanes: a lane job is named `Release / OBS QA / <project> / <rest>`
(checked on run 47813497718: `ppg:releases:18`, `ppg:releases:18:tarballs`,
`ppg:releases:18:containers`). The lane's kind is the upstream rule applied
to `<project>`, the text up to the first ` / `. For each kind, its lanes
are the lanes of its `run` with that kind; a run that covers several kinds
contributes each lane once. As today, skipped lane jobs are not lanes, so a
kind whose lanes were all skipped is `nothing`. `nothing` replaces today's
"the fan-out ran and declared no lane" case.

Overall `QA.State`, so the rest of the wizard keeps working:

- `waiting`: every kind is `not_started`.
- `running`: any kind is `starting` or `running`.
- `failure`: otherwise, any kind is `failure`. `QA.Error` is that kind's
  error.
- `finished`: otherwise.

`types.go`:

- `QA` gains `Kinds []QAKind`, always the three kinds in canonical order:
  `{kind, state, error, url}`, `url` being the kind's run.
- `Lane` gains `kind`, and privately the run id and whether that run has
  completed.
- `QA.URL` and `QA.runID` go away; the run is per kind and per lane.

`service.go`: lane annotations (the Jenkins link) are read for the lanes of
every run a kind is read from, with the existing parallel reader.

### Actions

- **ApproveQA(kinds).** Allowed in the QA step when `kinds` is non-empty,
  each is a known kind, none is repeated, and none has its label on the PR
  already. It no longer requires `waiting`: a kind may be started while
  another runs or after it finished. Adds one label per kind in canonical
  order. If a call fails partway, the error is returned; kinds already
  labelled keep running and the rest remain selectable. Audit
  `approve_qa`, detail = the kinds, space-separated.
- **RetryQA.** For every kind in `failure`: remove its label, add it again.
  Kinds in other states are not touched. When one failed run covered
  several kinds, this starts one run per kind; that is fine.
- **RerunQA.** A single lane: allowed once that lane's own run has
  completed, whatever other kinds are doing. Every failed lane: "re-run
  failed jobs" on each completed run that has a failed lane, which re-runs
  every failed lane of that run whatever its kind. Allowed when at least
  one such run exists.
- **Recut ("Update to latest main").** Removes `obs-sync` and all three QA
  labels before dispatching.
- **Release, SkipQA.** Unchanged: release needs `finished` or skipped, and
  confirmation when a lane failed. While a kind is running or failed to
  start, Skip QA is the way to release anyway, as today; its PR comment
  keeps its wording.

API: `POST /api/release/releases/{id}/approve-qa` takes `kinds: string[]`
in its body, next to `head`. Missing or empty is a 400.

### QA step (`frontend/src/components/release/ReleaseQaStep.vue`)

```
Nothing started:
  Run QA for:  [x] Packages   [x] Tarballs   [x] Containers     [Approve & run QA]

Containers finished, rest not started:
  ! Only the containers QA tests were run. Packages and tarballs
    in this release were not tested.
  Run QA for:  [x] Packages   [x] Tarballs   [v Containers]     [Run selected]
  Containers  finished     ...lanes...
                                                                [Release]
```

- The checkbox row is shown while any kind is `not_started`. Kinds not
  started are ticked by default; kinds already started are shown ticked and
  disabled. The button is disabled when nothing new is ticked. Its text is
  "Approve & run QA" while nothing was started, "Run selected" after.
- Each started kind has a heading with its state (starting, running,
  finished, nothing to test, failed to start) and a link to its run, and
  its lanes under it. A failed kind shows its error there.
- The "not tested" notice lists the `not_started` kinds whenever at least
  one kind was started. The release confirmation dialog repeats it.
- Retry QA is offered when any kind is `failure`.
- `types/release.ts` and `useRelease.act` carry the kinds; the audit line
  in `ReleaseWizard.vue` names them ("approved the QA run (containers)").

### Rollout

The dashboard release must go out together with the merge of #384: before
it, the new labels do nothing upstream; after it, the old dashboard's
"Approve & run QA" does nothing.

## Left to the builder

- Wording and styling of the kind headings and the notice, following the
  existing step.
- How lanes are grouped when a kind has many (the step already groups by
  unit).
- Right after Retry QA, the newest run naming a kind is still the failed
  one for a few seconds; reuse the existing "retried recently" handling so
  the failure is not shown as fresh.

## To verify during the build

- How GitHub reports a skipped `Release QA kinds` job (its name has an
  expression). The dashboard counts the job only when it succeeded, so a
  skipped one must not match.

## Testing

- `derive_test.go`: table over the per-kind rule and the overall state,
  including two runs on one head, one run covering several kinds, a kind
  with nothing to test, a failed CDN wait, a stray failed run, and a retry
  that supersedes a failed run.
- `actions_test.go`: labels added per kind, refused kinds, partial
  failure, retry of failed kinds only, re-run across runs, re-cut removing
  four labels.
- `release_routes_test.go`: `kinds` in the body.
- `ReleaseQaStep.test.ts`: checkbox defaults and locking, the notice, the
  button text, per-kind states.
