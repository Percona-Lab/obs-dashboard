package qa

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/percona/obs-dashboard/internal/store"
)

var (
	ErrBadMark = errors.New("qa: invalid mark")
	ErrNoMark  = errors.New("qa: no such mark")
)

// MarkRequest marks one failing test as known. Key identifies the failing
// build; Major is the PostgreSQL major it failed on.
type MarkRequest struct {
	Key       Key    `json:"key"`
	Major     string `json:"major"`
	AllMajors bool   `json:"all_majors"`
	Ticket    string `json:"ticket"`
	Title     string `json:"title"`
}

const (
	maxKeyPart  = 300
	maxTitle    = 200
	maxMajorLen = 3
)

var (
	ticketRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	majorRE  = regexp.MustCompile(`^[0-9]+$`)
)

// validate returns the trimmed title, or ErrBadMark.
func (r MarkRequest) validate() (string, error) {
	title := strings.TrimSpace(r.Title)
	k := r.Key
	switch {
	case !ticketRE.MatchString(r.Ticket),
		utf8.RuneCountInString(title) > maxTitle,
		k.Pipeline == "", k.Label == "",
		!majorRE.MatchString(r.Major), len(r.Major) > maxMajorLen:
		return "", ErrBadMark
	}
	for _, p := range []string{k.Pipeline, k.Project, k.Component, k.Label, k.OldMajor} {
		if utf8.RuneCountInString(p) > maxKeyPart {
			return "", ErrBadMark
		}
	}
	return title, nil
}

// Mark records the failure as known under the ticket and audits it. Marking
// the same key and scope again replaces the earlier ticket.
func (s *Service) Mark(email string, req MarkRequest) error {
	title, err := req.validate()
	if err != nil {
		return err
	}
	k := req.Key
	if req.AllMajors {
		k.Project = WildcardProject(k.Project, req.Major)
		k.OldMajor = ""
	}
	now := s.now()
	if err := store.UpsertQAKnownFailure(s.opts.DB, store.QAKnownFailure{
		Pipeline: k.Pipeline, Project: k.Project, Component: k.Component, Label: k.Label,
		OldMajor: k.OldMajor, AllMajors: req.AllMajors,
		Ticket: req.Ticket, Title: title, MarkedBy: email, MarkedAt: now,
	}); err != nil {
		return err
	}
	return store.AddQAAudit(s.opts.DB, store.QAAudit{
		At: now, Email: email, Action: "mark",
		Pipeline: k.Pipeline, Project: k.Project, Component: k.Component, Label: k.Label,
		OldMajor: k.OldMajor, AllMajors: req.AllMajors, Ticket: req.Ticket,
	})
}

// Clear deletes the mark and audits it; ErrNoMark when there is none.
func (s *Service) Clear(email string, id int64) error {
	m, err := store.DeleteQAKnownFailure(s.opts.DB, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoMark
	}
	if err != nil {
		return err
	}
	return store.AddQAAudit(s.opts.DB, store.QAAudit{
		At: s.now(), Email: email, Action: "clear",
		Pipeline: m.Pipeline, Project: m.Project, Component: m.Component, Label: m.Label,
		OldMajor: m.OldMajor, AllMajors: m.AllMajors, Ticket: m.Ticket,
	})
}
