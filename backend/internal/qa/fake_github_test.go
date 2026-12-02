package qa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/percona/obs-dashboard/internal/release"
)

// fakeGH is an in-memory GitHub. Every call is logged as "Method" or
// "Method:<id>"; errs makes a method fail by its name.
type fakeGH struct {
	mu          sync.Mutex
	runs        []release.Run
	attempts    map[string]release.Run // "id/attempt"
	jobs        map[int64][]release.Job
	attemptJobs map[string][]release.Job // "id/attempt"
	annotations map[int64][]release.Annotation
	artifacts   map[int64][]release.ArtifactInfo // by run id
	files       map[int64]map[string][]byte      // by artifact id
	repoFiles   map[string][]byte
	errs        map[string]error
	calls       []string
}

func newFakeGH() *fakeGH {
	return &fakeGH{
		attempts:    map[string]release.Run{},
		jobs:        map[int64][]release.Job{},
		attemptJobs: map[string][]release.Job{},
		annotations: map[int64][]release.Annotation{},
		artifacts:   map[int64][]release.ArtifactInfo{},
		files:       map[int64]map[string][]byte{},
		repoFiles:   map[string][]byte{SchedulePath: []byte("mon: 18\ntue: 17\n")},
		errs:        map[string]error{},
	}
}

func (f *fakeGH) enter(method string, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	name := method
	if id != 0 {
		name = fmt.Sprintf("%s:%d", method, id)
	}
	f.calls = append(f.calls, name)
	return f.errs[method]
}

// count is how many calls start with prefix, e.g. "Artifacts:7".
func (f *fakeGH) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == prefix {
			n++
		}
	}
	return n
}

func (f *fakeGH) WorkflowRuns(_ context.Context, workflow string, limit int) ([]release.Run, error) {
	if err := f.enter("WorkflowRuns", 0); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]release.Run(nil), f.runs...), nil
}

func (f *fakeGH) RunAttempt(_ context.Context, id int64, attempt int) (release.Run, error) {
	if err := f.enter("RunAttempt", id); err != nil {
		return release.Run{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.attempts[fmt.Sprintf("%d/%d", id, attempt)]
	if !ok {
		return release.Run{}, errors.New("no such attempt")
	}
	return r, nil
}

func (f *fakeGH) Jobs(_ context.Context, id int64) ([]release.Job, error) {
	if err := f.enter("Jobs", id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[id], nil
}

func (f *fakeGH) AttemptJobs(_ context.Context, id int64, attempt int) ([]release.Job, error) {
	if err := f.enter("AttemptJobs", id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attemptJobs[fmt.Sprintf("%d/%d", id, attempt)], nil
}

func (f *fakeGH) Annotations(_ context.Context, jobID int64) ([]release.Annotation, error) {
	if err := f.enter("Annotations", jobID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.annotations[jobID], nil
}

func (f *fakeGH) Artifacts(_ context.Context, runID int64) ([]release.ArtifactInfo, error) {
	if err := f.enter("Artifacts", runID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.artifacts[runID], nil
}

func (f *fakeGH) ArtifactFiles(_ context.Context, id int64) (map[string][]byte, error) {
	if err := f.enter("ArtifactFiles", id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	files, ok := f.files[id]
	if !ok {
		return nil, errors.New("no such artifact")
	}
	return files, nil
}

func (f *fakeGH) File(_ context.Context, path, ref string) ([]byte, error) {
	if err := f.enter("File", 0); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.repoFiles[path]
	if !ok {
		return nil, errors.New("not found: " + path)
	}
	return b, nil
}

// addArtifact attaches an artifact (id, name, created) with files to a run.
func (f *fakeGH) addArtifact(runID, id int64, name string, created time.Time, files map[string][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.artifacts[runID] = append(f.artifacts[runID], release.ArtifactInfo{ID: id, Name: name, CreatedAt: created})
	f.files[id] = files
}

// reportFiles is the file map of one qa-report artifact.
func reportFiles(job string, pipeline, project string, combos ...map[string]any) map[string][]byte {
	raw, _ := json.Marshal(map[string]any{"pipeline": pipeline, "project": project, "name": "", "combos": combos})
	return map[string][]byte{
		"qa-report.json": raw,
		"qa-job.txt":     []byte(job + "\n"),
	}
}

// combo is one report combo for major (VERSION "<major>.0").
func combo(label string, result any, major, buildURL string) map[string]any {
	return map[string]any{
		"label": label, "params": map[string]any{"VERSION": major + ".0"},
		"result": result, "build_url": buildURL,
	}
}
