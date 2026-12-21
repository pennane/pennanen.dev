package rule

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

type Subject string

const (
	SubjectStatus    Subject = "status"
	SubjectTag       Subject = "tag"
	SubjectDismissal Subject = "dismissal"
	SubjectEntry     Subject = "entry"
)

const EntryLogged = "logged"

type Strength string

const (
	Applying   Strength = "applying"
	Suggesting Strength = "suggesting"
)

type Proposal struct {
	ItemID    int64
	Rule      string
	Subject   Subject
	Value     string
	Strength  Strength
	ChangedAt string
}

type Measure struct {
	ItemID int64
	Field  string
	Value  int64
}

type Prepared struct {
	Proposals []Proposal
	Measures  []Measure
	Timelines TimelineScores
}

type Proposer struct {
	Source  string
	Follows string
	Propose func(ctx context.Context, q record.Queryer) ([]Proposal, error)
	Measure func(ctx context.Context, q record.Queryer, w Weighing) ([]Measure, error)
	Prepare func(ctx context.Context, q record.Queryer, w Weighing) (Prepared, error)
}

type TimelineWeighing struct {
	HalfLife   time.Duration
	Candidates func(itemID int64) timeline.Eligibility
}

type TimelineWeighings func(ctx context.Context) (map[string]TimelineWeighing, error)

type Weighing struct {
	Now       time.Time
	HalfLives map[string]time.Duration
	Timelines TimelineWeighings
}

func (w Weighing) timelines(ctx context.Context) (map[string]TimelineWeighing, error) {
	if w.Timelines == nil {
		return map[string]TimelineWeighing{}, nil
	}
	return w.Timelines(ctx)
}

type Report struct {
	Logged    []int64
	Proposals int
}

const dateLayout = "2006-01-02"

func Normalized(at string) string {
	day, err := time.Parse(dateLayout, at)
	if err != nil {
		return at
	}
	return day.UTC().Format(time.RFC3339)
}

func RunAll(ctx context.Context, d *sql.DB, proposers []Proposer, visibility string, w Weighing) (Report, error) {
	var total Report
	for _, p := range proposers {
		report, err := Run(ctx, d, p, visibility, w)
		if err != nil {
			return total, fmt.Errorf("rule source %s: %w", p.Source, err)
		}
		total.Logged = append(total.Logged, report.Logged...)
		total.Proposals += report.Proposals
	}
	return total, nil
}

func Run(ctx context.Context, d *sql.DB, p Proposer, visibility string, w Weighing) (Report, error) {
	if p.Prepare == nil {
		return runInTx(ctx, d, p, visibility, w)
	}
	prepared, err := p.Prepare(ctx, d, w)
	if err != nil {
		return Report{}, err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return Report{}, err
	}
	defer tx.Rollback()
	report, err := storeProposals(ctx, tx, p.Source, visibility, func() ([]Proposal, error) { return prepared.Proposals, nil })
	if err != nil {
		return Report{}, err
	}
	if err := storeMeasures(ctx, tx, p.Source, prepared.Measures); err != nil {
		return Report{}, err
	}
	if err := storeTimelineScores(ctx, tx, prepared.Timelines); err != nil {
		return Report{}, err
	}
	return report, tx.Commit()
}

func runInTx(ctx context.Context, d *sql.DB, p Proposer, visibility string, w Weighing) (Report, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return Report{}, err
	}
	defer tx.Rollback()
	report, err := storeProposals(ctx, tx, p.Source, visibility, func() ([]Proposal, error) { return p.Propose(ctx, tx) })
	if err != nil {
		return Report{}, err
	}
	if p.Measure != nil {
		measures, err := p.Measure(ctx, tx, w)
		if err != nil {
			return Report{}, err
		}
		if err := storeMeasures(ctx, tx, p.Source, measures); err != nil {
			return Report{}, err
		}
	}
	return report, tx.Commit()
}

func storeProposals(ctx context.Context, tx *sql.Tx, source, visibility string, propose func() ([]Proposal, error)) (Report, error) {
	var report Report
	for {
		proposals, err := propose()
		if err != nil {
			return Report{}, err
		}
		stored, newlyLogged, err := logEntries(ctx, tx, proposals, visibility)
		if err != nil {
			return Report{}, err
		}
		report.Logged = append(report.Logged, newlyLogged...)
		if len(newlyLogged) == 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM proposal WHERE source = ?`, source); err != nil {
				return Report{}, err
			}
			if err := insertAll(ctx, tx, source, stored); err != nil {
				return Report{}, err
			}
			report.Proposals = len(stored)
			return report, nil
		}
	}
}

func storeMeasures(ctx context.Context, tx *sql.Tx, source string, measures []Measure) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM measure WHERE source = ?`, source); err != nil {
		return err
	}
	insert, err := tx.PrepareContext(ctx, `INSERT INTO measure (item_id, source, field, value) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, m := range measures {
		if _, err := insert.ExecContext(ctx, m.ItemID, source, m.Field, m.Value); err != nil {
			return err
		}
	}
	return nil
}

func logEntries(ctx context.Context, q record.Queryer, proposals []Proposal, visibility string) ([]Proposal, []int64, error) {
	var stored []Proposal
	var newlyLogged []int64
	for _, proposal := range proposals {
		if proposal.Subject != SubjectEntry {
			stored = append(stored, proposal)
			continue
		}
		outcome, err := logUnlessDismissed(ctx, q, proposal, visibility)
		if err != nil {
			return nil, nil, err
		}
		if outcome == entryLogged {
			newlyLogged = append(newlyLogged, proposal.ItemID)
		}
	}
	return stored, newlyLogged, nil
}

type entryOutcome string

const (
	entryLogged    entryOutcome = "logged"
	entryKept      entryOutcome = "kept"
	entryDismissed entryOutcome = "dismissed"
)

func logUnlessDismissed(ctx context.Context, q record.Queryer, proposal Proposal, visibility string) (entryOutcome, error) {
	var dismissed int
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM dismissal WHERE item_id = ?)`, proposal.ItemID).Scan(&dismissed)
	if err != nil {
		return "", err
	}
	if dismissed == 1 {
		return entryDismissed, nil
	}
	logging, err := take.Log(ctx, q, proposal.ItemID, proposal.Rule, visibility)
	if err != nil {
		return "", err
	}
	if logging == take.NewlyLogged {
		return entryLogged, nil
	}
	return entryKept, nil
}

func insertAll(ctx context.Context, tx *sql.Tx, source string, proposals []Proposal) error {
	insert, err := tx.PrepareContext(ctx, `INSERT INTO proposal (item_id, source, rule, subject, value, strength, changed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, proposal := range proposals {
		var changedAt any
		if proposal.ChangedAt != "" {
			changedAt = Normalized(proposal.ChangedAt)
		}
		if _, err := insert.ExecContext(ctx, proposal.ItemID, source, proposal.Rule, proposal.Subject, proposal.Value, proposal.Strength, changedAt); err != nil {
			return err
		}
	}
	return nil
}
