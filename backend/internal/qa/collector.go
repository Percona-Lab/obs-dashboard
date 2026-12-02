package qa

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/percona/obs-dashboard/internal/release"
	"github.com/percona/obs-dashboard/internal/store"
)

// GitHub is every GitHub call the collector makes.
type GitHub interface {
	WorkflowRuns(ctx context.Context, workflow string, limit int) ([]release.Run, error)
	RunAttempt(ctx context.Context, runID int64, attempt int) (release.Run, error)
	Jobs(ctx context.Context, runID int64) ([]release.Job, error)
	AttemptJobs(ctx context.Context, runID int64, attempt int) ([]release.Job, error)
	Annotations(ctx context.Context, jobID int64) ([]release.Annotation, error)
	Artifacts(ctx context.Context, runID int64) ([]release.ArtifactInfo, error)
	ArtifactFiles(ctx context.Context, artifactID int64) (map[string][]byte, error)
	File(ctx context.Context, path, ref string) ([]byte, error)
}

type Options struct {
	GitHub    GitHub
	Jenkins   *Jenkins // nil or not Enabled: no Jenkins
	DB        *sql.DB
	TicketURL string
	Now       func() time.Time // nil: time.Now
}

// Service keeps the database current with GitHub and Jenkins and serves the
// dashboard from it. Finished runs live in the database; unfinished ones are
// held in memory until they finish.
type Service struct {
	opts Options

	refreshMu sync.Mutex // one Refresh at a time; guards reports and links
	// reports: the builds of each artifact of an unfinished run, by artifact
	// id. GitHub never changes an uploaded artifact, so each is downloaded
	// once while its run is unfinished.
	reports map[int64][]Build
	// links: the Jenkins URL of a QA job, by job id, once its annotation has
	// been read.
	links map[int64]string

	mu         sync.Mutex // guards the fields below, read by Dashboard
	unfinished []Run
	schedule   map[string]string
	warnings   []string
	lastOK     time.Time
	// cached: the computed dashboard, nil after anything it is made from
	// changed. gen counts those changes, so a dashboard computed from older
	// data is not cached.
	cached *Dashboard
	gen    uint64
}

// invalidate drops the cached dashboard.
func (s *Service) invalidate() {
	s.mu.Lock()
	s.cached = nil
	s.gen++
	s.mu.Unlock()
}

func NewService(o Options) *Service {
	return &Service{
		opts:     o,
		reports:  map[int64][]Build{},
		links:    map[int64]string{},
		schedule: map[string]string{},
	}
}

func (s *Service) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now()
	}
	return time.Now()
}

func (s *Service) jenkinsOn() bool { return s.opts.Jenkins != nil && s.opts.Jenkins.Enabled() }

// Run refreshes, then waits, until ctx is done.
func (s *Service) Run(ctx context.Context) {
	for {
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			slog.Error("qa: refresh failed", "err", err)
		}
		t := time.NewTimer(s.nextWait())
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// nextWait is short while a run is unfinished, so progress shows up soon.
func (s *Service) nextWait() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.unfinished) > 0 {
		return RefreshActive
	}
	return RefreshIdle
}

// Dashboard computes the dashboard from the stored runs, the unfinished runs
// held in memory, and the marks as they are now. The result is kept until a
// refresh or a mark changes what it is made from: every open tab polls this.
func (s *Service) Dashboard() (Dashboard, error) {
	s.mu.Lock()
	if s.cached != nil {
		d := *s.cached
		s.mu.Unlock()
		d.GeneratedAt = s.now()
		return d, nil
	}
	gen := s.gen
	unfinished := append([]Run(nil), s.unfinished...)
	schedule := s.schedule
	warnings := append([]string(nil), s.warnings...)
	var refreshedAt *time.Time
	if !s.lastOK.IsZero() {
		t := s.lastOK
		refreshedAt = &t
	}
	s.mu.Unlock()

	stored, err := s.storedRuns()
	if err != nil {
		return Dashboard{}, err
	}
	live := map[int64]bool{}
	for _, r := range unfinished {
		live[r.ID] = true
	}
	runs := unfinished
	for _, r := range stored {
		if !live[r.ID] { // a re-run in progress stands in for its stored run
			runs = append(runs, r)
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].StartedAt.After(runs[j].StartedAt) })
	info, err := store.QAJenkinsBuilds(s.opts.DB)
	if err != nil {
		return Dashboard{}, err
	}
	marks, err := store.QAKnownFailures(s.opts.DB)
	if err != nil {
		return Dashboard{}, err
	}
	d := Compute(Input{
		Runs: runs, Info: info, Marks: marks, Schedule: schedule, Warnings: warnings,
		Now: s.now(), TicketURL: s.opts.TicketURL, RefreshedAt: refreshedAt,
	})
	s.mu.Lock()
	if s.gen == gen {
		s.cached = &d
	}
	s.mu.Unlock()
	return d, nil
}

// storedRuns reads the finished runs from the database, newest first.
func (s *Service) storedRuns() ([]Run, error) {
	rows, err := store.QARuns(s.opts.DB)
	if err != nil {
		return nil, err
	}
	out := make([]Run, 0, len(rows))
	for _, r := range rows {
		var builds []Build
		if err := json.Unmarshal(r.Builds, &builds); err != nil {
			return nil, fmt.Errorf("run %d: stored builds: %w", r.ID, err)
		}
		finished := r.FinishedAt
		out = append(out, Run{
			ID: r.ID, Attempt: r.Attempt, URL: r.URL, Event: r.Event,
			Status: "completed", Conclusion: r.Conclusion,
			StartedAt: r.StartedAt, FinishedAt: &finished, AttemptStartedAt: r.StartedAt,
			Builds: builds,
		})
	}
	return out, nil
}

// Refresh reads GitHub and Jenkins once. A failed refresh keeps the last good
// data and only adds a warning. Warnings are shown on a public page: they say
// what failed, and the error itself goes to the log.
func (s *Service) Refresh(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	defer s.invalidate()
	if err := s.refresh(ctx); err != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		msg := "Last refresh failed. "
		if s.lastOK.IsZero() {
			msg += "No data collected yet."
		} else {
			msg += "Showing data from " + s.lastOK.UTC().Format(time.RFC3339) + "."
		}
		kept := []string{}
		for _, w := range s.warnings {
			if !strings.HasPrefix(w, "Last refresh failed") {
				kept = append(kept, w)
			}
		}
		s.warnings = append(kept, msg)
		return err
	}
	return nil
}

func (s *Service) refresh(ctx context.Context) error {
	now := s.now()
	var warnings []string

	s.mu.Lock()
	schedule := s.schedule
	previous := map[int64]Run{}
	for _, r := range s.unfinished {
		previous[r.ID] = r
	}
	s.mu.Unlock()
	if data, err := s.opts.GitHub.File(ctx, SchedulePath, ScheduleRef); err != nil {
		slog.Warn("qa: schedule not read", "path", SchedulePath, "err", err)
		warnings = append(warnings, fmt.Sprintf("Could not read %s from GitHub (%s). Using the last copy read.", SchedulePath, ScheduleRef))
	} else if parsed, err := ParseSchedule(data); err != nil {
		slog.Warn("qa: schedule not valid YAML", "path", SchedulePath, "err", err)
		warnings = append(warnings, fmt.Sprintf("%s is not valid YAML. Using the last copy read.", SchedulePath))
	} else {
		schedule = parsed
	}

	listed, err := s.opts.GitHub.WorkflowRuns(ctx, Workflow, RunsListed)
	if err != nil {
		return fmt.Errorf("list %s runs: %w", Workflow, err)
	}
	storedRows, err := store.QARuns(s.opts.DB)
	if err != nil {
		return err
	}
	stored := map[int64]store.QARun{}
	for _, r := range storedRows {
		stored[r.ID] = r
	}

	var unfinished []Run
	seenReports := map[int64]bool{}
	seenLinks := map[int64]bool{}
	for _, lr := range listed {
		attempt := max(lr.Attempt, 1)
		prev, hasPrev := stored[lr.ID]
		if lr.Status == "completed" && hasPrev && prev.Attempt >= attempt {
			continue
		}
		run, err := s.collectRun(ctx, lr, attempt, prev, hasPrev, seenReports, seenLinks)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("qa: run skipped", "run", lr.ID, "err", err)
			warnings = append(warnings, fmt.Sprintf("Run %d could not be read and is skipped.", lr.ID))
			// A stored run keeps showing from the database meanwhile; an
			// unfinished one keeps its last copy, so a failed call does not
			// make its banner vanish.
			if old, ok := previous[lr.ID]; ok && lr.Status != "completed" {
				unfinished = append(unfinished, old)
			}
			continue
		}
		if run.Status != "completed" {
			unfinished = append(unfinished, run)
			continue
		}
		// A scheduled night without builds is kept: it shows as skipped (or
		// failed before Jenkins) instead of vanishing.
		if len(run.Builds) == 0 && run.Event != "schedule" {
			continue
		}
		raw, err := json.Marshal(run.Builds)
		if err != nil {
			return err
		}
		if err := store.UpsertQARun(s.opts.DB, store.QARun{
			ID: run.ID, Attempt: run.Attempt, Event: run.Event, Conclusion: run.Conclusion,
			URL: run.URL, StartedAt: run.StartedAt, FinishedAt: *run.FinishedAt, Builds: raw,
		}); err != nil {
			return err
		}
	}

	if err := store.DeleteQARunsBefore(s.opts.DB, now.Add(-Retention)); err != nil {
		return err
	}
	all, err := s.storedRuns()
	if err != nil {
		return err
	}
	if w, err := s.collectBuildInfo(ctx, all); err != nil {
		return err
	} else if w != "" {
		warnings = append(warnings, w)
	}
	keep := map[string]bool{}
	for _, r := range all {
		for _, b := range r.Builds {
			if b.BuildURL != "" {
				keep[b.BuildURL] = true
			}
		}
	}
	if err := store.PruneQAJenkinsBuilds(s.opts.DB, keep); err != nil {
		return err
	}

	for id := range s.reports {
		if !seenReports[id] {
			delete(s.reports, id)
		}
	}
	for id := range s.links {
		if !seenLinks[id] {
			delete(s.links, id)
		}
	}
	s.mu.Lock()
	s.unfinished = unfinished
	s.schedule = schedule
	s.warnings = warnings
	s.lastOK = now
	s.mu.Unlock()
	return nil
}

// collectRun reads one listed run: its builds, and for an unfinished run its
// jobs. A finished run is returned only completely read, or with an error.
func (s *Service) collectRun(ctx context.Context, lr release.Run, attempt int, prev store.QARun, hasPrev bool, seenReports, seenLinks map[int64]bool) (Run, error) {
	gh := s.opts.GitHub
	finished := lr.Status == "completed"
	started := lr.StartedAt
	if started.IsZero() {
		started = lr.CreatedAt
	}
	run := Run{
		ID: lr.ID, Attempt: attempt, URL: lr.HTMLURL, Event: lr.Event,
		Status: lr.Status, Conclusion: lr.Conclusion,
		StartedAt: started, AttemptStartedAt: started,
	}
	if finished {
		end := lr.UpdatedAt
		run.FinishedAt = &end
	}
	if attempt > 1 {
		// A re-run moves the run's start to the re-run's: date and run time
		// come from the first attempt, the results from the last.
		if hasPrev {
			end := prev.FinishedAt
			run.StartedAt, run.FinishedAt = prev.StartedAt, &end
		} else {
			first, err := gh.RunAttempt(ctx, lr.ID, 1)
			if err != nil {
				return Run{}, fmt.Errorf("first attempt: %w", err)
			}
			if !first.StartedAt.IsZero() {
				run.StartedAt = first.StartedAt
			}
			if !first.UpdatedAt.IsZero() {
				end := first.UpdatedAt
				run.FinishedAt = &end
			}
		}
	}

	var jobs []release.Job
	jobsRead := false
	readJobs := func() ([]release.Job, error) {
		if !jobsRead {
			j, err := gh.Jobs(ctx, lr.ID)
			if err != nil {
				return nil, fmt.Errorf("jobs: %w", err)
			}
			jobs, jobsRead = j, true
		}
		return jobs, nil
	}

	if !finished && hasPrev && prev.Attempt < attempt {
		// The stored attempt's results stand until the re-run replaces them.
		if err := json.Unmarshal(prev.Builds, &run.Builds); err != nil {
			return Run{}, fmt.Errorf("stored builds: %w", err)
		}
	} else {
		builds, err := s.readBuilds(ctx, lr.ID, !finished, seenReports)
		if err != nil {
			return Run{}, err
		}
		if finished {
			// A job that left no report would otherwise just be missing: the
			// major would show as passing with fewer builds.
			all, err := readJobs()
			if err != nil {
				return Run{}, err
			}
			builds = addNoReportJobs(builds, all)
		}
		run.Builds = builds
		notRun := false
		for _, b := range builds {
			notRun = notRun || b.NotRun()
		}
		if notRun {
			all, err := readJobs()
			if err != nil {
				return Run{}, err
			}
			urls := map[string]string{}
			for _, j := range all {
				urls[j.Name] = j.HTMLURL
			}
			for i := range run.Builds {
				if run.Builds[i].NotRun() && run.Builds[i].JobURL == "" {
					run.Builds[i].JobURL = urls[run.Builds[i].Job]
				}
			}
		}
	}
	if finished {
		return run, nil
	}

	all, err := readJobs()
	if err != nil {
		return Run{}, err
	}
	// Has the current attempt started? Its own jobs only: the run's job list
	// also holds the earlier attempt's finished jobs.
	current := all
	if attempt > 1 {
		if current, err = gh.AttemptJobs(ctx, lr.ID, attempt); err != nil {
			return Run{}, fmt.Errorf("attempt jobs: %w", err)
		}
	}
	for _, j := range current {
		if j.Status != "in_progress" && j.Status != "completed" {
			continue
		}
		run.JobsStarted = true
		if j.StartedAt != nil && (run.JobsStartedAt == nil || j.StartedAt.Before(*run.JobsStartedAt)) {
			t := *j.StartedAt
			run.JobsStartedAt = &t
		}
	}
	for _, j := range all {
		if !strings.HasPrefix(j.Name, JobPrefix) {
			continue
		}
		js := JobState{Name: j.Name, Status: j.Status, Conclusion: j.Conclusion, URL: j.HTMLURL}
		if link, ok := s.links[j.ID]; ok {
			js.JenkinsURL = link
		} else if j.Status == "in_progress" {
			if link := s.jenkinsLink(ctx, j.ID); link != "" {
				s.links[j.ID] = link
				js.JenkinsURL = link
			}
		}
		if _, ok := s.links[j.ID]; ok {
			seenLinks[j.ID] = true
		}
		run.Jobs = append(run.Jobs, js)
	}
	return run, nil
}

// jenkinsLink is the Jenkins build URL a running job announced, "" until it
// has (or if the URL is not one to show).
func (s *Service) jenkinsLink(ctx context.Context, jobID int64) string {
	notes, err := s.opts.GitHub.Annotations(ctx, jobID)
	if err != nil {
		return ""
	}
	for _, n := range notes {
		if n.Title != release.AnnotationJenkins {
			continue
		}
		f := strings.Fields(n.Message)
		if len(f) == 0 {
			continue
		}
		if u := f[len(f)-1]; s.linkAllowed(u) {
			return u
		}
	}
	return ""
}

// linkAllowed: the URL comes from a job annotation, so it is shown only when
// it is on the configured Jenkins (or, with none, is https).
func (s *Service) linkAllowed(raw string) bool {
	if s.jenkinsOn() {
		return s.opts.Jenkins.Owns(raw)
	}
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != ""
}

type reportFile struct {
	Pipeline string  `json:"pipeline"`
	Project  string  `json:"project"`
	Package  string  `json:"package"`
	Name     *string `json:"name"` // absent in reports written before entry names
	Combos   []struct {
		Label    string         `json:"label"`
		Package  string         `json:"package"`
		Name     *string        `json:"name"`
		Params   map[string]any `json:"params"`
		Result   *string        `json:"result"`
		BuildURL string         `json:"build_url"`
		Error    string         `json:"error"`
	} `json:"combos"`
}

// readBuilds returns the builds of the newest qa-report artifact of each
// name. keep: an unfinished run, whose artifacts are remembered by id.
func (s *Service) readBuilds(ctx context.Context, runID int64, keep bool, seen map[int64]bool) ([]Build, error) {
	arts, err := s.opts.GitHub.Artifacts(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("artifacts: %w", err)
	}
	// One qa-report-<n> per QA job; a re-run of the job uploads another with
	// the same name: only the newest (the job's final result) counts.
	latest := map[string]release.ArtifactInfo{}
	for _, a := range arts {
		if !strings.HasPrefix(a.Name, ArtifactPrefix) || a.Expired {
			continue
		}
		if cur, ok := latest[a.Name]; !ok || a.CreatedAt.After(cur.CreatedAt) {
			latest[a.Name] = a
		}
	}
	names := make([]string, 0, len(latest))
	for n := range latest {
		names = append(names, n)
	}
	sort.Strings(names)
	builds := []Build{}
	for _, n := range names {
		id := latest[n].ID
		got, ok := s.reports[id]
		if ok {
			seen[id] = true
		} else {
			files, err := s.opts.GitHub.ArtifactFiles(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("artifact %d: %w", id, err)
			}
			if got, err = buildsOf(files); err != nil {
				return nil, fmt.Errorf("artifact %d: %w", id, err)
			}
			if keep {
				s.reports[id] = got
				seen[id] = true
			}
		}
		builds = append(builds, got...)
	}
	return builds, nil
}

// keptParams are the Jenkins parameters the dashboard reads. The rest (the
// expected-versions list alone is several KB per build) is not stored.
var keptParams = []string{
	"NEW_SERVER_VERSION", "TO_VERSION", "VERSION", "SERVER_VERSION", "DOCKER_TAG",
	"OLD_SERVER_VERSION", "FROM_VERSION", "FROM_OBS_PROJECT",
	"OBS_PROJECT", "PRODUCT", "COMPONENT", "PLATFORMS",
}

func trimParams(params map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range keptParams {
		if v, ok := params[k]; ok {
			out[k] = v
		}
	}
	return out
}

// buildsOf reads the QA reports (*.json) of one artifact. A report that does
// not parse fails the run: storing it without those builds would hide their
// failures for good.
func buildsOf(files map[string][]byte) ([]Build, error) {
	job := strings.TrimSpace(string(files[JobNameFile]))
	names := make([]string, 0, len(files))
	for n := range files {
		if strings.HasSuffix(n, ".json") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	out := []Build{}
	if len(names) == 0 && job != "" {
		// The job wrote its name but no report: it died before qa run did.
		return []Build{noReportBuild(job, "")}, nil
	}
	for _, n := range names {
		var rep reportFile
		if err := json.Unmarshal(files[n], &rep); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		for _, c := range rep.Combos {
			b := Build{
				Pipeline: rep.Pipeline, Project: rep.Project, Package: c.Package,
				Label: c.Label, Params: trimParams(c.Params), Result: c.Result,
				BuildURL: c.BuildURL, Error: shortError(c.Error), Job: job,
			}
			if b.Package == "" {
				b.Package = rep.Package
			}
			switch {
			case c.Name != nil && *c.Name != "":
				b.Name = *c.Name
			case rep.Name != nil:
				b.Name = *rep.Name
			case c.Name == nil:
				b.NoName = true
			}
			if b.Label == "" {
				b.Label = "default"
			}
			out = append(out, b)
		}
	}
	return out, nil
}

// NoReportError is shown for a QA job that left no report.
const NoReportError = "The QA job left no report: it failed before or while running its tests."

// noReportBuild stands for a QA job that left no report. The job's name is
// "OBS QA / <project> / ...": the project says which major it belongs to.
func noReportBuild(job, jobURL string) Build {
	project := ""
	if parts := strings.Split(strings.TrimPrefix(job, JobPrefix), " / "); len(parts) > 0 {
		project = strings.TrimSpace(parts[0])
	}
	return Build{
		NoReport: true, Job: job, JobURL: jobURL, Project: project, Label: "default",
		Params: map[string]any{"OBS_PROJECT": project}, Error: NoReportError,
	}
}

// addNoReportJobs adds a build for every QA job of a finished run that left
// no report. Reports name their job (qa-job.txt); with a report that does
// not, written by an older workflow, jobs cannot be matched and nothing is
// added.
func addNoReportJobs(builds []Build, jobs []release.Job) []Build {
	reported := map[string]bool{}
	for _, b := range builds {
		if b.Job == "" {
			return builds
		}
		reported[b.Job] = true
	}
	for _, j := range jobs {
		if !strings.HasPrefix(j.Name, JobPrefix) || j.Status != "completed" || j.Conclusion == "skipped" || reported[j.Name] {
			continue
		}
		reported[j.Name] = true
		builds = append(builds, noReportBuild(j.Name, j.HTMLURL))
	}
	return builds
}

// shortError is a build's error as one readable line: Jenkins answers errors
// with an HTML page, so keep the text before it.
func shortError(e string) string {
	if e == "" {
		return ""
	}
	text, _, _ := strings.Cut(e, "<")
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), ":"))
	if text == "" {
		text = "Jenkins answered with an error page"
	}
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300])
	}
	return text
}

// collectBuildInfo asks Jenkins for the builds of each major's last
// RunsShown completed runs that have no stored row. runs is newest first. It
// returns a warning when Jenkins could not be used.
func (s *Service) collectBuildInfo(ctx context.Context, runs []Run) (string, error) {
	if !s.jenkinsOn() {
		return "", nil
	}
	have, err := store.QAJenkinsBuilds(s.opts.DB)
	if err != nil {
		return "", err
	}
	perMajor := map[string]int{}
	queued := map[string]bool{}
	var todo []Build
	for _, r := range runs {
		if r.Status != "completed" {
			continue
		}
		majors := map[string]bool{}
		for _, b := range r.Builds {
			majors[MajorOf(b.Params, b.Label)] = true
		}
		shown := false
		for m := range majors {
			perMajor[m]++
			shown = shown || perMajor[m] <= RunsShown
		}
		if !shown {
			continue
		}
		for _, b := range r.Builds {
			if _, ok := have[b.BuildURL]; ok || b.BuildURL == "" || queued[b.BuildURL] {
				continue
			}
			queued[b.BuildURL] = true
			todo = append(todo, b)
		}
	}
	if len(todo) == 0 {
		return "", nil
	}

	var (
		mu          sync.Mutex
		wg          sync.WaitGroup
		results     []BuildInfo
		unavailable error
	)
	work := make(chan Build)
	for i := 0; i < JenkinsWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range work {
				mu.Lock()
				stop := unavailable != nil
				mu.Unlock()
				if stop || ctx.Err() != nil {
					continue
				}
				info, ok, err := s.opts.Jenkins.BuildInfo(ctx, b.BuildURL, PlatformsOf(b.Params))
				mu.Lock()
				switch {
				case errors.Is(err, ErrForeignBuildURL):
					// not ours: skipped without a warning
				case errors.Is(err, ErrJenkinsUnavailable):
					if unavailable == nil {
						unavailable = err
					}
				case err == nil && ok:
					results = append(results, info)
				}
				mu.Unlock()
			}
		}()
	}
	for _, b := range todo {
		work <- b
	}
	close(work)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return "", err
	}
	for _, info := range results {
		if err := store.UpsertQAJenkinsBuild(s.opts.DB, info); err != nil {
			return "", err
		}
	}
	if unavailable != nil {
		slog.Warn("qa: Jenkins unavailable", "err", unavailable)
		return "Jenkins could not be read: build details are not up to date.", nil
	}
	return "", nil
}

// ParseSchedule reads the nightly schedule: weekday (mon..sun) to major.
func ParseSchedule(data []byte) (map[string]string, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, day := range weekdays {
		if v, ok := raw[day]; ok && v != nil {
			out[day] = fmt.Sprint(v)
		}
	}
	return out, nil
}
