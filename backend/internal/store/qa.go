package store

import (
	"database/sql"
	"encoding/json"
	"sort"
	"time"
)

func qaTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseQATime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t.UTC(), err
}

// QARun is one nightly QA workflow run, keyed by its GitHub run id.
type QARun struct {
	ID                    int64
	Attempt               int
	Event, Conclusion     string
	URL                   string
	StartedAt, FinishedAt time.Time
	Builds                []byte // JSON, opaque to the store
}

// UpsertQARun inserts the run, or replaces the stored row when the attempt
// is higher than the stored one.
func UpsertQARun(db *sql.DB, r QARun) error {
	_, err := db.Exec(`
		INSERT INTO qa_runs (id, attempt, event, conclusion, url, started_at, finished_at, builds)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			attempt = excluded.attempt, event = excluded.event,
			conclusion = excluded.conclusion, url = excluded.url,
			started_at = excluded.started_at, finished_at = excluded.finished_at,
			builds = excluded.builds
		WHERE excluded.attempt > qa_runs.attempt`,
		r.ID, r.Attempt, r.Event, r.Conclusion, r.URL,
		qaTime(r.StartedAt), qaTime(r.FinishedAt), string(r.Builds))
	return err
}

// QARuns returns all runs, newest started_at first.
func QARuns(db *sql.DB) ([]QARun, error) {
	rows, err := db.Query(`
		SELECT id, attempt, event, conclusion, url, started_at, finished_at, builds
		FROM qa_runs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QARun{}
	for rows.Next() {
		var r QARun
		var started, finished, builds string
		if err := rows.Scan(&r.ID, &r.Attempt, &r.Event, &r.Conclusion, &r.URL, &started, &finished, &builds); err != nil {
			return nil, err
		}
		if r.StartedAt, err = parseQATime(started); err != nil {
			return nil, err
		}
		if r.FinishedAt, err = parseQATime(finished); err != nil {
			return nil, err
		}
		r.Builds = []byte(builds)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Stored times have no fixed fraction width, so text order is not time
	// order: sort after parsing.
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out, nil
}

// DeleteQARunsBefore removes runs that started before t.
func DeleteQARunsBefore(db *sql.DB, t time.Time) error {
	// Text compares only to the second: select candidates from one second
	// earlier, then decide on the parsed time.
	rows, err := db.Query(`SELECT id, started_at FROM qa_runs WHERE started_at < ?`,
		t.UTC().Truncate(time.Second).Add(time.Second).Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var s string
		if err := rows.Scan(&id, &s); err != nil {
			rows.Close()
			return err
		}
		st, err := parseQATime(s)
		if err != nil {
			rows.Close()
			return err
		}
		if st.Before(t) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := db.Exec(`DELETE FROM qa_runs WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// QAJenkinsBuild is the cached result of reading one Jenkins build.
type QAJenkinsBuild struct {
	URL             string
	DurationS       float64
	FailedPlatforms *[]string // nil: unknown
	Missing         bool
}

// UpsertQAJenkinsBuild stores the build, replacing any row for its URL.
func UpsertQAJenkinsBuild(db *sql.DB, b QAJenkinsBuild) error {
	var fp any // NULL when unknown
	if b.FailedPlatforms != nil {
		raw, err := json.Marshal(*b.FailedPlatforms)
		if err != nil {
			return err
		}
		fp = string(raw)
	}
	_, err := db.Exec(`
		INSERT INTO qa_jenkins_builds (url, duration_s, failed_platforms, missing)
		VALUES (?,?,?,?)
		ON CONFLICT(url) DO UPDATE SET
			duration_s = excluded.duration_s,
			failed_platforms = excluded.failed_platforms,
			missing = excluded.missing`,
		b.URL, b.DurationS, fp, b.Missing)
	return err
}

// QAJenkinsBuilds returns all cached builds by URL.
func QAJenkinsBuilds(db *sql.DB) (map[string]QAJenkinsBuild, error) {
	rows, err := db.Query(`SELECT url, duration_s, failed_platforms, missing FROM qa_jenkins_builds`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]QAJenkinsBuild{}
	for rows.Next() {
		var b QAJenkinsBuild
		var fp sql.NullString
		if err := rows.Scan(&b.URL, &b.DurationS, &fp, &b.Missing); err != nil {
			return nil, err
		}
		if fp.Valid {
			list := []string{}
			if err := json.Unmarshal([]byte(fp.String), &list); err != nil {
				return nil, err
			}
			b.FailedPlatforms = &list
		}
		out[b.URL] = b
	}
	return out, rows.Err()
}

// PruneQAJenkinsBuilds deletes every cached build whose URL is not in keep.
func PruneQAJenkinsBuilds(db *sql.DB, keep map[string]bool) error {
	rows, err := db.Query(`SELECT url FROM qa_jenkins_builds`)
	if err != nil {
		return err
	}
	var drop []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return err
		}
		if !keep[u] {
			drop = append(drop, u)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range drop {
		if _, err := db.Exec(`DELETE FROM qa_jenkins_builds WHERE url = ?`, u); err != nil {
			return err
		}
	}
	return nil
}

// QAKnownFailure marks one failing test (by key and scope) with a ticket.
// Major is the PostgreSQL major a this-major mark covers; it is "" for an
// all-majors mark.
type QAKnownFailure struct {
	ID                                                         int64
	Pipeline, Project, Component, Name, Label, OldMajor, Major string
	AllMajors                                                  bool
	Ticket, Title, MarkedBy                                    string
	MarkedAt                                                   time.Time
}

func (k QAKnownFailure) audit(action, email string, at time.Time) QAAudit {
	return QAAudit{
		At: at, Email: email, Action: action,
		Pipeline: k.Pipeline, Project: k.Project, Component: k.Component, Name: k.Name,
		Label: k.Label, OldMajor: k.OldMajor, Major: k.Major, AllMajors: k.AllMajors, Ticket: k.Ticket,
	}
}

// UpsertQAKnownFailure inserts the mark, or updates the ticket, title and
// marker of the existing mark with the same key and scope. The audit row is
// written in the same transaction.
func UpsertQAKnownFailure(db *sql.DB, k QAKnownFailure) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		INSERT INTO qa_known_failures
			(pipeline, project, component, name, label, old_major, major, all_majors, ticket, title, marked_by, marked_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(pipeline, project, component, name, label, old_major, major, all_majors) DO UPDATE SET
			ticket = excluded.ticket, title = excluded.title,
			marked_by = excluded.marked_by, marked_at = excluded.marked_at`,
		k.Pipeline, k.Project, k.Component, k.Name, k.Label, k.OldMajor, k.Major, k.AllMajors,
		k.Ticket, k.Title, k.MarkedBy, qaTime(k.MarkedAt)); err != nil {
		return err
	}
	if err := addQAAudit(tx, k.audit("mark", k.MarkedBy, k.MarkedAt)); err != nil {
		return err
	}
	return tx.Commit()
}

const qaKnownFailureCols = `id, pipeline, project, component, name, label, old_major, major, all_majors, ticket, title, marked_by, marked_at`

func scanQAKnownFailure(s interface{ Scan(...any) error }) (QAKnownFailure, error) {
	var k QAKnownFailure
	var at string
	if err := s.Scan(&k.ID, &k.Pipeline, &k.Project, &k.Component, &k.Name, &k.Label, &k.OldMajor,
		&k.Major, &k.AllMajors, &k.Ticket, &k.Title, &k.MarkedBy, &at); err != nil {
		return k, err
	}
	t, err := parseQATime(at)
	k.MarkedAt = t
	return k, err
}

// QAKnownFailures returns every mark, ordered by id.
func QAKnownFailures(db *sql.DB) ([]QAKnownFailure, error) {
	rows, err := db.Query(`SELECT ` + qaKnownFailureCols + ` FROM qa_known_failures ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QAKnownFailure{}
	for rows.Next() {
		k, err := scanQAKnownFailure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteQAKnownFailure removes the mark, audits the removal in the same
// transaction, and returns the deleted row, or sql.ErrNoRows when there is
// no mark with that id.
func DeleteQAKnownFailure(db *sql.DB, id int64, email string, at time.Time) (QAKnownFailure, error) {
	tx, err := db.Begin()
	if err != nil {
		return QAKnownFailure{}, err
	}
	defer tx.Rollback()
	k, err := scanQAKnownFailure(tx.QueryRow(`SELECT `+qaKnownFailureCols+` FROM qa_known_failures WHERE id = ?`, id))
	if err != nil {
		return QAKnownFailure{}, err
	}
	if _, err := tx.Exec(`DELETE FROM qa_known_failures WHERE id = ?`, id); err != nil {
		return QAKnownFailure{}, err
	}
	if err := addQAAudit(tx, k.audit("clear", email, at)); err != nil {
		return QAKnownFailure{}, err
	}
	return k, tx.Commit()
}

// QAAudit is one row of the QA audit log.
type QAAudit struct {
	At                                                         time.Time
	Email, Action                                              string // Action: "mark" | "clear"
	Pipeline, Project, Component, Name, Label, OldMajor, Major string
	AllMajors                                                  bool
	Ticket                                                     string
}

func addQAAudit(tx *sql.Tx, a QAAudit) error {
	_, err := tx.Exec(`
		INSERT INTO qa_audit (at, email, action, pipeline, project, component, name, label, old_major, major, all_majors, ticket)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		qaTime(a.At), a.Email, a.Action, a.Pipeline, a.Project, a.Component, a.Name, a.Label,
		a.OldMajor, a.Major, a.AllMajors, a.Ticket)
	return err
}
