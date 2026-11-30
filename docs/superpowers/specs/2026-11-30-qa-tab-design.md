# QA tab: nightly QA results in the dashboard

Date: 2026-11-30

## Intent

obs-packaging is getting a standalone QA dashboard
([percona/obs-packaging#241](https://github.com/percona/obs-packaging/pull/241)):
a Python collector and a static page showing the state of the PPG nightly QA.
It would be a second internal page, on its own host, with no login.

The team wants one place to see builds and QA. This design re-implements that
dashboard inside obs-dashboard as a new **QA** tab, next to the build board. It
replaces the standalone page; the two are not meant to run side by side.

Two things change on the way in:

- Known failures are no longer a YAML file in obs-packaging. They are recorded
  in the dashboard, from the failure itself, and stored in SQLite.
- Jenkins credentials become dashboard configuration.

## Goals

- Per PostgreSQL major: status, failing / total builds, last run, run time and
  the last 5 nightly runs.
- "Failing now": every current failure, NEW or KNOWN with its ticket, the
  platforms that failed and since when it fails.
- A detail view per major: summary, run times of the last 5 runs, slowest
  build, failing builds by platform, builds that did not run.
- Nightlies in progress or queued, with their progress and the list of their
  jobs.
- A signed-in user can mark a failure as known (ticket and title) and clear the
  mark.
- The tab has data right after a restart or deploy.

## Non-goals

- Manual `OBS QA Run` runs and release QA are not shown. Only
  `obs-nightly-qa.yml` runs count, scheduled or started by hand.
- No pattern rules for known failures (no regex on job, label or parameters).
  One mark covers one build.
- No stage-by-stage progress inside a running Jenkins build. *(my call; a
  follow-up once Jenkins access is in place)*
- Nothing is started, re-run or cancelled from this tab.
- No import of the PR's `qa-known-failures.yaml`. Its two entries are whole-job
  rules and are re-marked by hand.
- The release feature's GitHub client is not moved to a shared package.

## Anti-goals

- A tab that is empty or half-filled for minutes after each deploy.
- A known mark that silently disappears, so a flaky test comes back as NEW each
  time it flickers.
- A failed refresh that blanks the tab. The last good data stays, with a
  warning.
- Jenkins being unreachable breaking the tab. Jenkins only adds detail.

## Constraints

- Follow the existing shapes: a Go feature package wired in `main.go`, routes
  in `internal/api`, tables in the `schema` const of `internal/store/db.go`, a
  Vue panel plus a polling composable, tab state in `useUrlState.ts`.
- GitHub access reuses the release feature's connection (GitHub App or token)
  and repository (`release.github_repo`). The credentials need read access to
  Actions and Contents, which the release feature already requires.
- The QA tab depends on a small change in obs-packaging that PR #241 carries:
  the nightly workflow writes the job's name (`qa-job.txt`) into each
  `qa-report-*` artifact. Without it, a build that did not run links to the run
  instead of its job. Everything else works.
- `.github/nightly-qa-schedule.yml` stays in obs-packaging and is read from
  `main`: the workflow itself uses it.

## Approaches

1. **Background collector that stores runs in SQLite (chosen).** A collector
   refreshes on a timer. A finished run is stored once and never fetched again;
   Jenkins build details likewise. The page data is computed from the database
   on each request. Costs two tables for collected data; the tab is populated
   immediately after a restart and history can outlive GitHub's artifact
   retention.
2. **Background collector, memory only.** Fewer tables, but every restart
   re-reads 40 runs with about 50 artifacts each and hundreds of Jenkins
   builds: a few minutes of empty tab after each deploy, and this dashboard is
   deployed often.
3. **Fetch on request with a short cache, like the Release tab.** Release reads
   a handful of runs; this needs dozens of runs and their artifacts, so the
   first page load would take minutes. Does not fit.

Ricardo picked approach 1.

## Design

### What the tab shows

```
QA   Mon PG 14 → Sat PG 19                      refreshed 3 min ago

[ Running now: PG 18 · 31 / 52 jobs · 2 failing · running for 48m   ▸ jobs ]

Major  Status    Failing     Last run     Run time           Last 5 runs
PG 19  ● pass    0 / 52      Sat 28 Nov   1h 18m             ● ● ● ● ●
PG 18  ◐ running 31 / 52     Fri 27 Nov   1h 22m             ◐ ● ● ● ●
PG 17  ● known   1 / 50      Thu 26 Nov   2h 05m  +52% slow  ● ● ● ● ●
PG 16  ● fail    3 / 50 (2 new) ...

Failing now
NEW    PG 16  ppg:staging:16  pg_repack-parallel · rocky-9   2 of 8 platforms   since 27 Nov · 2 runs   #812   [Mark known]
KNOWN  PG 17  PG-2886  pg_tde_archive_decrypt not decrypted  debian-13          since 20 Nov · 4 runs   #455   [Clear]
```

- **Overview table**: one row per major. Status is `pass`, `known` (failing,
  all marked), `fail` (at least one NEW failure), `running`, `queued` or
  `none`. A row opens the major's detail view.
- **Running now / queued**: one banner per unfinished nightly: majors, jobs
  done / total, failing so far, running or queued for how long, whether it is a
  re-run. It expands to the run's QA jobs: name, state, link to the GitHub job
  and, when the job's annotations carry one, the Jenkins build link.
- **Failing now**: NEW first, then by major descending. Each row: major, OBS
  project, build title, failed platforms with a note (N of M failed / failed
  outside the platform stages / unknown without Jenkins / build no longer kept
  in Jenkins), failing since (date and number of consecutive runs), Jenkins
  build link. The OBS project name links to that project on the build board.
  *(my call)*
- **Major detail**: last run and its time window, failing / new / known
  tickets, run times of the last 5 completed runs against the median, the
  slowest build and its usual duration, failing builds, and builds that did not
  run with their error and a link to the GitHub job.
- **Warnings**: problems that do not stop a refresh (GitHub unreadable,
  schedule unreadable, Jenkins refused) show as a line at the top.

The rules behind these come from the PR's `collect.py` at commit `161f5ef`
(`build_dashboard()`, `collect_runs()`, the `Jenkins` class). That commit is
the reference for the Go port, its tests and what Jenkins answers; later
changes to the PR are not tracked. The rules stay the same:

- A build belongs to the major it tests; an upgrade counts toward the major it
  upgrades into.
- "The same build" across runs is identified by Jenkins job, OBS project,
  component, combo label and, for upgrades, the old major. This is the **build
  key**.
- Only a job's final result counts: a re-run job's report replaces the failed
  attempt's. A re-run nightly keeps its first attempt's date and run time.
- A scheduled night that ran no build shows in the history as skipped (the run
  succeeded) or error (it failed before Jenkins); "last run" stays the last
  run with results.
- A run is slow when it takes at least 1.5 times the median of the major's last
  5 completed runs.
- A run counts as queued only while none of its current attempt's jobs has
  started; GitHub reports a working run as queued whenever its next jobs wait
  for a runner.

Majors are not hardcoded: the list is the union of the majors in the schedule
file and the majors found in the stored runs. *(my call)*

### Known failures

- A NEW failure row has **Mark known** for signed-in users: ticket (required),
  short title, and scope: this major only, or all majors.
- A mark is stored as the parts of the build key, in separate columns: Jenkins
  job, OBS project, component, combo label, old major.
  - **This major only**: all five parts must equal the build's.
  - **All majors**: the major segment of the project is stored as `*`
    (`ppg:staging:16:tde` becomes `ppg:staging:*:tde`) and matches any major
    there; the old major is stored empty and not compared. Job, component and
    label must be equal. A label that itself names a major (`pg17-…`) only
    matches that major; that is accepted. *(my call)*
  - When both a this-major mark and an all-majors mark match a build, the
    this-major mark is the one shown.
- Any signed-in user may mark, and may clear anyone's mark. There are no roles,
  as elsewhere in the dashboard.
- Marking a build that already has a mark of the same scope replaces its ticket
  and title.
- Clearing deletes the mark. The audit rows are the history.
- The ticket links to `https://perconadev.atlassian.net/browse/<ticket>`; the
  base is a config value.
- A mark stays until someone clears it. It does not clear itself when the build
  passes. *(my call: one of today's known failures is a flaky test.)*
- A mark is "passing now" when no build it matches fails in the last completed
  run of any major, and at least one build it matches ran there and passed.
  Builds that did not run count neither way. Such marks are listed once each in
  a small "Known, passing now" section with "passing for N runs" and a Clear
  action, so stale marks are visible. For an all-majors mark N is the smallest
  count among the majors it matches. *(my call)*
- Marking and clearing record who and when.

### Access

- Reading the tab is public, like the build board and the CVE tab.
- Marking and clearing need a signed-in user and the origin check, like the
  other write routes.
- The tab is shown when the QA feature is on: it is on when the release GitHub
  connection is configured. *(my call: no separate switch.)*

### Backend

A new package `internal/qa`:

- **Collector.** A `Run(ctx)` loop started from `main.go`. Each refresh:
  1. Read `.github/nightly-qa-schedule.yml` from `main`. On failure keep the
     last copy read and add a warning.
  2. List the newest 40 runs of `obs-nightly-qa.yml`.
  3. For each run not already stored as finished at the same attempt: list all
     its artifacts (every page), keep the newest `qa-report-*` per name,
     download each, read the report and `qa-job.txt`, and build the run's build
     list. For an unfinished run also read its jobs (progress, whether the
     current attempt started, job list). For a re-run read attempt 1 for the
     date and run time.
  4. Store finished runs. Keep unfinished ones in memory; cache their
     downloaded reports by artifact id until the run finishes.
  5. Ask Jenkins for the builds shown in detail (every build of each major's
     last 5 completed runs) that are not stored yet, a few at a time.
  6. Delete stored runs older than the retention.

  The refresh interval is 10 minutes, and 1 minute while a nightly is
  unfinished. If a refresh fails, the previous data stays and the warning says
  so.
- **Jenkins client.** Basic auth with user and API token. Per build: duration,
  and for a failed build the failed stages mapped to platforms. A 401/403 or a
  connection failure turns Jenkins off for the rest of that refresh; a 404 is
  remembered as "no longer kept". Running builds are not stored.
- **Dashboard function.** A pure function from (stored runs, unfinished runs,
  Jenkins build details, known marks, schedule, now) to the data the page
  shows: a Go port of the PR's `build_dashboard()`, with its tests ported. It
  returns values (timestamps, seconds, counts); the frontend formats them.
- **GitHub.** `internal/qa` declares its own narrow interface: workflow runs,
  a run attempt, jobs of a run and of an attempt, job annotations, a run's
  artifacts, an artifact's files, a file at a ref. `release.Client` gains the
  missing calls (list a run's artifacts across pages, download an artifact by
  id returning all its files, read a run attempt, jobs of an attempt) and
  satisfies it. `main.go` builds a second client on the release connection's
  token source.

### Storage

Added to the `schema` const, one store file per table:

- `qa_runs`: run id, attempt, event, conclusion, started, finished, URL, and
  the run's builds as JSON. Only finished runs.
- `qa_jenkins_builds`: build URL, duration, failed platforms (JSON, nullable
  for unknown), missing flag.
- `qa_known_failures`: id, job, project, component, label, old major, an
  all-majors flag, ticket, title, marked by, marked at. Unique on the five key
  parts plus the flag. *(the flag was added while planning: a project with no
  major segment has no `*` to tell the two scopes apart.)*
- `qa_audit`: when, who, action (mark / clear), the five key parts, ticket.

Runs are kept for 90 days; Jenkins rows go when no stored run refers to them.
*(my call)* Each refresh lists only the newest 40 runs and nothing older is
fetched: after a first start or a long outage, history begins with those 40.
"Failing since" is computed from the stored runs.

### API

- `GET /api/qa`: the dashboard data, public. Includes whether the feature is
  on.
- `POST /api/qa/known`: mark (build key, major or all, ticket, title).
  Signed-in.
- `DELETE /api/qa/known/{id}`: clear. Signed-in.

### Configuration

A `qa:` section in `config.yaml`:

- `jenkins_url`: the base URL of the Jenkins that runs the QA builds. Empty:
  Jenkins is not asked, and durations, failed platforms and the slowest build
  are missing.
- `jenkins_user`, `jenkins_token` (token also from env `QA_JENKINS_TOKEN`).
- `ticket_url`: default `https://perconadev.atlassian.net/browse/{ticket}`.

Repository and GitHub credentials come from the `release:` section. Build URLs
come from the QA reports, which are not trusted: the Jenkins credentials are
sent only to build URLs under `jenkins_url`. *(changed while planning: without
this the token would go to whatever URL a report names.)*

### Frontend

- `'qa'` added to `MainTab`, a pill in `AppHeader.vue`, a panel in `App.vue`.
- `components/qa/`: the panel, the majors table, the failing list, the running
  banner with its job list, the major detail, the mark-known dialog.
- `composables/useQa.ts`: polls `GET /api/qa` every 15 seconds while the tab is
  open, like `useRelease.ts`; the mark and clear calls.
- The selected major is kept in the URL so a detail view can be linked.
- Existing styling: `StatCard`, the grid-table pattern, status pills in the
  theme's `ok` / `warn` / `fail` / `info` colours.

## Left to the builder

- Exact table columns and JSON shapes, Go type names, component split.
- How the mark-known dialog looks.
- Whether the collector's unfinished-run report cache lives in memory or in a
  table.
- Verify that the nightly's QA jobs carry the "Jenkins build" annotation while
  running (the release QA jobs do: `AnnotationJenkins` in
  `internal/release/contract.go`). If they do not, the job list links to the
  GitHub job only.
- Documentation: README, `config.yaml.example`, CHANGELOG.

## After this ships

In obs-packaging, PR #241 shrinks to the workflow change (`qa-job.txt`); its
`tools/qa-dashboard` and `qa-known-failures.yaml` are not needed.
