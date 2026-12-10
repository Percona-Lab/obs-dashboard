package release

import (
	"strings"
)

// Facts are the GitHub observations the derivation functions work from.
type Facts struct {
	Pull        *Pull // nil while no PR exists
	CutRun      *Run  // newest run named exactly CutRunName(branch), held runs left out
	HeadRuns    []Run // runs for Pull.HeadSHA
	Jobs        map[int64][]Job
	Annotations map[int64][]Annotation
	ReleaseRun  *Run
	ReleaseJobs []Job
	// Unpopulated names the release projects that every instance skipped.
	// Set once every populate job has reported; it turns a sync whose jobs
	// all succeeded into a failure.
	Unpopulated []string
}

// RunStateOf maps GitHub status and conclusion to a RunState.
func RunStateOf(status, conclusion string) RunState {
	switch status {
	case "completed":
		if conclusion == "success" {
			return StateSuccess
		}
		return StateFailure
	case "in_progress":
		return StateRunning
	}
	return StateQueued
}

// needsApproval reports whether GitHub ended a run at once, with no jobs,
// because a person has to approve it first.
func needsApproval(r Run) bool {
	return r.Status == "completed" && r.Conclusion == "action_required"
}

func jobState(j Job) RunState { return RunStateOf(j.Status, j.Conclusion) }

func isSkipped(j Job) bool { return j.Status == "completed" && j.Conclusion == "skipped" }

// FindRun returns the newest run whose Name equals name exactly, or nil.
func FindRun(runs []Run, name string) *Run {
	var best *Run
	for i := range runs {
		if runs[i].Name == name && (best == nil || newer(runs[i], *best)) {
			best = &runs[i]
		}
	}
	return best
}

func newer(a, b Run) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	return a.ID > b.ID
}

func hasLabel(p *Pull, label string) bool {
	for _, l := range p.Labels {
		if l == label {
			return true
		}
	}
	return false
}

// DeriveStep maps the facts to the wizard step.
func DeriveStep(f Facts) Step {
	if f.Pull == nil {
		return StepCutting
	}
	if f.Pull.MergedAt != nil {
		if f.ReleaseRun != nil && RunStateOf(f.ReleaseRun.Status, f.ReleaseRun.Conclusion) == StateSuccess {
			return StepDone
		}
		return StepReleasing
	}
	if f.CutRun != nil && f.CutRun.Status != "completed" {
		return StepCutting
	}
	if !hasLabel(f.Pull, LabelSync) {
		return StepChangelog
	}
	if st, _, _ := SyncCards(f); st != string(StateSuccess) {
		return StepSync
	}
	return StepQA
}

// headRuns returns the PR-workflow runs for the current head,
// newest first. A run that waits for approval (what a re-cut's push leaves on
// the new head) never ran: it is left out, as if there were no run yet.
func headRuns(f Facts) []Run {
	if f.Pull == nil || f.Pull.HeadSHA == "" {
		return nil
	}
	var out []Run
	for _, r := range f.HeadRuns {
		if r.WorkflowFile == WorkflowPR && r.HeadSHA == f.Pull.HeadSHA && !needsApproval(r) {
			out = append(out, r)
		}
	}
	// insertion sort, newest first (lists are tiny)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && newer(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func findRunWith(f Facts, match func(Job) bool) *Run {
	runs := headRuns(f)
	for i := range runs {
		for _, j := range f.Jobs[runs[i].ID] {
			if match(j) {
				return &runs[i]
			}
		}
	}
	return nil
}

func isPopulate(j Job) bool {
	_, ok := InstanceOf(j.Name, JobPopulatePrefix)
	return ok && !isSkipped(j)
}

func isLane(j Job) bool {
	return strings.HasPrefix(j.Name, JobLanePrefix) && !isSkipped(j)
}

func isCDN(j Job) bool {
	_, ok := InstanceOf(j.Name, JobCDNPrefix)
	return ok && !isSkipped(j)
}

func hasJob(jobs []Job, match func(Job) bool) bool {
	for _, j := range jobs {
		if match(j) {
			return true
		}
	}
	return false
}

// runFailed reports whether a run ended without doing its work. A run GitHub
// skipped altogether did not fail.
func runFailed(r Run) bool {
	if r.Status != "completed" {
		return false
	}
	switch r.Conclusion {
	case "success", "skipped", "neutral":
		return false
	}
	return true
}

// Texts of QA.Error.
const (
	qaErrCDN   = "The download servers did not serve the pre-release in time."
	qaErrStart = "QA could not start."
)

// SyncCards derives the sync state and per-instance cards from the newest
// run for the head that has at least one non-skipped populate job. Without
// such a run the sync is queued, unless the newest run that is not a QA-only
// run (one with lane or CDN jobs) ended in failure: the workflow then failed
// before any populate job, and that run is returned with no cards.
func SyncCards(f Facts) (string, []InstanceCard, *Run) {
	run := findRunWith(f, isPopulate)
	cards := []InstanceCard{}
	if run == nil {
		runs := headRuns(f)
		for i := range runs {
			jobs := f.Jobs[runs[i].ID]
			if hasJob(jobs, isLane) || hasJob(jobs, isCDN) {
				continue
			}
			if runFailed(runs[i]) {
				return string(StateFailure), cards, &runs[i]
			}
			break
		}
		return string(StateQueued), cards, nil
	}
	idx := map[string]int{}
	jobs := f.Jobs[run.ID]
	for _, j := range jobs {
		if !isPopulate(j) {
			continue
		}
		inst, _ := InstanceOf(j.Name, JobPopulatePrefix)
		idx[inst] = len(cards)
		cards = append(cards, InstanceCard{
			Instance: inst, State: jobState(j), URL: j.HTMLURL,
			StartedAt: j.StartedAt, FinishedAt: j.CompletedAt,
			Errors: []string{}, Units: []CardUnit{},
		})
	}
	failed, allOK := false, true
	for _, c := range cards {
		if c.State == StateFailure {
			failed = true
		}
		if c.State != StateSuccess {
			allOK = false
		}
	}
	// Only the CDN jobs of the sync run itself count here; those of the run
	// the QA labels start belong to QA.
	for _, j := range jobs {
		inst, ok := InstanceOf(j.Name, JobCDNPrefix)
		if !ok {
			continue
		}
		cdn := string(jobState(j))
		if isSkipped(j) {
			cdn = "skipped"
		}
		if i, found := idx[inst]; found {
			cards[i].CDN = cdn
		}
		switch cdn {
		case string(StateFailure):
			failed = true
			allOK = false
		case string(StateSuccess), "skipped":
		default:
			allOK = false
		}
	}
	switch {
	case failed:
		return string(StateFailure), cards, run
	case allOK && len(f.Unpopulated) > 0:
		return string(StateFailure), cards, run
	case allOK:
		return string(StateSuccess), cards, run
	}
	return string(StateRunning), cards, run
}

// kindsOfJob returns the known kinds a successful "Release QA kinds: <list>"
// job names; nil for any other job, or when it names no known kind.
func kindsOfJob(j Job) []string {
	if j.Status != "completed" || j.Conclusion != "success" || !strings.HasPrefix(j.Name, JobQAKindsPrefix) {
		return nil
	}
	named := map[string]bool{}
	for _, k := range strings.Split(strings.TrimPrefix(j.Name, JobQAKindsPrefix), ",") {
		named[strings.TrimSpace(k)] = true
	}
	var out []string
	for _, k := range QAKinds {
		if named[k] {
			out = append(out, k)
		}
	}
	return out
}

// runKinds returns the kinds the kinds jobs of run name.
func runKinds(f Facts, run Run) map[string]bool {
	named := map[string]bool{}
	for _, j := range f.Jobs[run.ID] {
		for _, k := range kindsOfJob(j) {
			named[k] = true
		}
	}
	return named
}

// QAKindRuns returns, per kind, the newest run for the head whose kinds job
// names it. A kind no run names has no entry.
func QAKindRuns(f Facts) map[string]*Run {
	out := map[string]*Run{}
	runs := headRuns(f)
	for i := range runs {
		for k := range runKinds(f, runs[i]) {
			if out[k] == nil {
				out[k] = &runs[i]
			}
		}
	}
	return out
}

// strayRuns returns the runs for the head created after the sync run that
// name no kind: runs that died before deciding on QA. Newest first. There is
// none without a sync run.
func strayRuns(f Facts) []Run {
	_, _, sync := SyncCards(f)
	if sync == nil {
		return nil
	}
	var out []Run
	for _, r := range headRuns(f) {
		if r.ID != sync.ID && newer(r, *sync) && len(runKinds(f, r)) == 0 {
			out = append(out, r)
		}
	}
	return out
}

// laneProject returns the project of a lane job name: the text between the
// lane prefix and the first " / ".
func laneProject(name string) string {
	rest := strings.TrimPrefix(name, JobLanePrefix)
	if i := strings.Index(rest, " / "); i >= 0 {
		return rest[:i]
	}
	return rest
}

// QALanes derives the QA state, per kind and overall, and the lanes. Each
// kind is read from its own run (see QAKindRuns).
func QALanes(f Facts, units []UnitState) QA {
	qa := QA{Lanes: []Lane{}, Kinds: []QAKind{}}
	runs := QAKindRuns(f)
	var failedStray *Run
	var goingStray *Run
	for _, r := range strayRuns(f) {
		if r.Status != "completed" {
			if goingStray == nil {
				goingStray = &r
			}
		} else if runFailed(r) && failedStray == nil {
			failedStray = &r
		}
	}
	for _, kind := range QAKinds {
		k := QAKind{Kind: kind, State: "not_started"}
		run := runs[kind]
		if run == nil {
			switch {
			case !hasLabel(f.Pull, QALabel(kind)):
			case failedStray != nil && goingStray == nil:
				k.State, k.Error, k.URL = "failure", qaErrStart, failedStray.HTMLURL
			default:
				k.State = "starting"
			}
			qa.Kinds = append(qa.Kinds, k)
			continue
		}
		k.URL = run.HTMLURL
		lanes := runLanes(f, units, *run)
		cdnFailed := false
		own := 0
		for _, j := range f.Jobs[run.ID] {
			if isCDN(j) && jobState(j) == StateFailure {
				cdnFailed = true
			}
		}
		for _, l := range lanes {
			if l.Kind == kind {
				own++
				qa.Lanes = append(qa.Lanes, l)
			}
		}
		switch {
		case cdnFailed:
			k.State, k.Error = "failure", qaErrCDN
		case len(lanes) == 0 && runFailed(*run):
			k.State, k.Error = "failure", qaErrStart
		case run.Status != "completed":
			k.State = "running"
		case own > 0:
			k.State = "finished"
		default:
			k.State = "nothing"
		}
		// A retry in progress: a stray run still going, newer than the run
		// the failure comes from, is the kind starting again.
		if k.State == "failure" && goingStray != nil && hasLabel(f.Pull, QALabel(kind)) && newer(*goingStray, *run) {
			k.State, k.Error, k.URL = "starting", "", goingStray.HTMLURL
		}
		qa.Kinds = append(qa.Kinds, k)
	}
	qa.State = "finished"
	going, failed := false, ""
	waiting := true
	for _, k := range qa.Kinds {
		if k.State != "not_started" {
			waiting = false
		}
		if k.State == "starting" || k.State == "running" {
			going = true
		}
		if k.State == "failure" && failed == "" {
			failed = k.Error
		}
	}
	switch {
	case waiting:
		qa.State = "waiting"
	case going:
		qa.State = "running"
	case failed != "":
		qa.State, qa.Error = "failure", failed
	}
	return qa
}

// runLanes returns the lanes of run, in job order, with their kind.
func runLanes(f Facts, units []UnitState, run Run) []Lane {
	var out []Lane
	for _, j := range f.Jobs[run.ID] {
		if !isLane(j) {
			continue
		}
		l := Lane{
			Name: strings.TrimPrefix(j.Name, JobLanePrefix), Kind: KindOfProject(laneProject(j.Name)),
			URL: j.HTMLURL, State: jobState(j), jobID: j.ID, runID: run.ID, runDone: run.Status == "completed",
		}
		for _, a := range f.Annotations[j.ID] {
			if a.Title != AnnotationJenkins {
				continue
			}
			parts := strings.Fields(a.Message)
			if len(parts) < 2 {
				continue
			}
			l.Unit = unitFor(units, parts[0])
			l.JenkinsURL = parts[1]
			break
		}
		out = append(out, l)
	}
	return out
}

// unitFor returns the unit whose ReleaseProject equals project or is a
// ":"-prefix of it, preferring the longest such ReleaseProject.
func unitFor(units []UnitState, project string) string {
	best, bestLen := "", -1
	for _, u := range units {
		rp := u.ReleaseProject
		if rp == "" {
			continue
		}
		if project == rp || strings.HasPrefix(project, rp+":") {
			if len(rp) > bestLen {
				best, bestLen = u.Unit, len(rp)
			}
		}
	}
	return best
}

// FinalStatus derives the releasing-phase status; nil while no release run
// exists. Skipped jobs produce no card; a skipped finalize job reports
// "skipped", as does cleanup when every cleanup job was skipped.
func FinalStatus(f Facts) *Final {
	if f.ReleaseRun == nil {
		return nil
	}
	fin := &Final{
		Tags: []string{}, Instances: []InstanceCard{},
		State: StateRunning,
		URL:   f.ReleaseRun.HTMLURL,
	}
	copyFailed := false
	var cleanup []Job
	for _, j := range f.ReleaseJobs {
		if inst, ok := InstanceOf(j.Name, JobCopyPrefix); ok {
			if isSkipped(j) {
				continue
			}
			if jobState(j) == StateFailure {
				copyFailed = true
			}
			fin.Instances = append(fin.Instances, InstanceCard{
				Instance: inst, State: jobState(j), URL: j.HTMLURL,
				StartedAt: j.StartedAt, FinishedAt: j.CompletedAt,
				Errors: []string{}, Units: []CardUnit{},
			})
		} else if j.Name == JobFinalize {
			if isSkipped(j) {
				fin.GitHubReleases = "skipped"
			} else {
				fin.GitHubReleases = string(jobState(j))
			}
		} else if _, ok := InstanceOf(j.Name, JobDeletePrefix); ok {
			cleanup = append(cleanup, j)
		}
	}
	fin.Cleanup = aggregate(cleanup)
	run := f.ReleaseRun
	switch {
	case run.Status == "completed" && run.Conclusion != "success", copyFailed:
		fin.State = StateFailure
	case run.Status == "completed":
		fin.State = StateSuccess
	case run.Status == "in_progress":
		fin.State = StateRunning
	default:
		fin.State = StateQueued
	}
	return fin
}

func aggregate(jobs []Job) string {
	if len(jobs) == 0 {
		return ""
	}
	out := StateSuccess
	allSkipped := true
	for _, j := range jobs {
		if isSkipped(j) {
			continue
		}
		allSkipped = false
		switch jobState(j) {
		case StateFailure:
			return string(StateFailure)
		case StateRunning:
			out = StateRunning
		case StateQueued:
			if out != StateRunning {
				out = StateQueued
			}
		}
	}
	if allSkipped {
		return "skipped"
	}
	return string(out)
}
