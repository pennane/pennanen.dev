package rule_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

func openLog(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return ctx, d
}

func exec(t *testing.T, d *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := d.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func addItem(t *testing.T, d *sql.DB, id int64) {
	t.Helper()
	exec(t, d, `INSERT INTO item (id, kind, slug) VALUES (?, 'movie', ?)`, id, string(rune('a'+id)))
}

func proposer(source string, proposals ...rule.Proposal) rule.Proposer {
	return rule.Proposer{
		Source: source,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) {
			return proposals, nil
		},
	}
}

func statusProposal(itemID int64, ruleName, value, at string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: ruleName, Subject: rule.SubjectStatus, Value: value, Strength: rule.Applying, ChangedAt: at}
}

func countProposals(t *testing.T, d *sql.DB, source string) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), `SELECT count(*) FROM proposal WHERE source = ?`, source).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func status(t *testing.T, d *sql.DB, id int64) string {
	t.Helper()
	var s string
	if err := d.QueryRowContext(context.Background(), `SELECT status FROM entry_status WHERE item_id = ?`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRunReplacesOnlyItsSourcesProposals(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	addItem(t, d, 2)
	a := proposer("a", statusProposal(1, "ra", "watched", "2026-01-01"), statusProposal(2, "ra", "watched", "2026-01-01"))
	b := proposer("b", statusProposal(1, "rb", "want", "2026-01-02"))
	if _, err := rule.RunAll(ctx, d, []rule.Proposer{a, b}, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	fewer := proposer("a", statusProposal(1, "ra", "watched", "2026-01-01"))
	if _, err := rule.Run(ctx, d, fewer, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	if got := countProposals(t, d, "a"); got != 1 {
		t.Fatalf("a proposals = %d", got)
	}
	if got := countProposals(t, d, "b"); got != 1 {
		t.Fatalf("b proposals = %d", got)
	}
}

func TestAWithdrawnProposalHandsTheStatusBack(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	exec(t, d, `INSERT INTO kind_status (kind, status) VALUES ('movie', 'watched')`)
	if _, err := take.Log(ctx, d, 1, "ap", "public"); err != nil {
		t.Fatal(err)
	}
	if _, err := rule.Run(ctx, d, proposer("a", statusProposal(1, "ra", "watched", "2026-01-01")), "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	if got := status(t, d, 1); got != "watched" {
		t.Fatalf("status = %s", got)
	}
	if _, err := rule.Run(ctx, d, proposer("a"), "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	if got := status(t, d, 1); got != "untriaged" {
		t.Fatalf("status = %s", got)
	}
}

func TestEntryProposalsLogAndAreNotStored(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	entry := rule.Proposal{ItemID: 1, Rule: "steam-owned", Subject: rule.SubjectEntry}
	report, err := rule.Run(ctx, d, proposer("steam", entry), "private", rule.Weighing{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Logged) != 1 || report.Logged[0] != 1 || report.Proposals != 0 {
		t.Fatalf("report = %+v", report)
	}
	var loggedBy, visibility string
	if err := d.QueryRowContext(ctx, `SELECT logged_by, visibility FROM entry WHERE item_id = 1`).Scan(&loggedBy, &visibility); err != nil {
		t.Fatal(err)
	}
	if loggedBy != "steam-owned" || visibility != "private" {
		t.Fatalf("entry = %s %s", loggedBy, visibility)
	}
	if got := countProposals(t, d, "steam"); got != 0 {
		t.Fatalf("stored = %d", got)
	}
	again, err := rule.Run(ctx, d, proposer("steam", entry), "private", rule.Weighing{})
	if err != nil || len(again.Logged) != 0 {
		t.Fatalf("again = %+v, %v", again, err)
	}
}

func TestADismissedItemIsNeverLoggedAgain(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	if err := take.Dismiss(ctx, d, 1, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	entry := rule.Proposal{ItemID: 1, Rule: "steam-owned", Subject: rule.SubjectEntry}
	report, err := rule.Run(ctx, d, proposer("steam", entry), "public", rule.Weighing{})
	if err != nil || len(report.Logged) != 0 {
		t.Fatalf("report = %+v, %v", report, err)
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM entry`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("entries = %d, %v", n, err)
	}
}

func TestDatesAreStoredAsMidnight(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	proposals := []rule.Proposal{
		statusProposal(1, "date", "watched", "2026-03-05"),
		statusProposal(1, "stamp", "want", "2026-03-05T10:11:12Z"),
		statusProposal(1, "none", "listened", ""),
	}
	if _, err := rule.Run(ctx, d, proposer("a", proposals...), "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	stored := map[string]sql.NullString{}
	rows, err := d.QueryContext(ctx, `SELECT rule, changed_at FROM proposal`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var at sql.NullString
		if err := rows.Scan(&name, &at); err != nil {
			t.Fatal(err)
		}
		stored[name] = at
	}
	if stored["date"].String != "2026-03-05T00:00:00Z" {
		t.Fatalf("date = %v", stored["date"])
	}
	if stored["stamp"].String != "2026-03-05T10:11:12Z" {
		t.Fatalf("stamp = %v", stored["stamp"])
	}
	if stored["none"].Valid {
		t.Fatalf("none = %v", stored["none"])
	}
	if rule.Normalized("2026-03-05") != "2026-03-05T00:00:00Z" {
		t.Fatal("Normalized")
	}
}

func TestADuplicateProposalFailsTheRunAndKeepsThePreviousOnes(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	if _, err := rule.Run(ctx, d, proposer("a", statusProposal(1, "ra", "watched", "2026-01-01")), "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	twice := statusProposal(1, "rb", "want", "2026-01-02")
	if _, err := rule.Run(ctx, d, proposer("a", twice, twice), "public", rule.Weighing{}); err == nil {
		t.Fatal("duplicate proposals did not fail the run")
	}
	var kept string
	if err := d.QueryRowContext(ctx, `SELECT rule FROM proposal WHERE source = 'a'`).Scan(&kept); err != nil || kept != "ra" {
		t.Fatalf("kept = %q, %v", kept, err)
	}
}

func TestARuleSeesTheEntriesItsOwnRunLogged(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	hintsLoggedItems := rule.Proposer{Source: "a", Propose: func(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
		proposals := []rule.Proposal{{ItemID: 1, Rule: "ra", Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}}
		var logged int
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM entry WHERE item_id = 1`).Scan(&logged); err != nil {
			return nil, err
		}
		if logged == 1 {
			proposals = append(proposals, rule.Proposal{ItemID: 1, Rule: "ra", Subject: rule.SubjectTag, Value: "hinted", Strength: rule.Suggesting})
		}
		return proposals, nil
	}}
	report, err := rule.Run(ctx, d, hintsLoggedItems, "public", rule.Weighing{})
	if err != nil {
		t.Fatal(err)
	}
	if got := countProposals(t, d, "a"); got != 1 || len(report.Logged) != 1 || report.Proposals != 1 {
		t.Fatalf("one run left %d proposals, report %+v", got, report)
	}
}

func measuring(source string, measures ...rule.Measure) rule.Proposer {
	p := proposer(source)
	p.Measure = func(context.Context, record.Queryer, rule.Weighing) ([]rule.Measure, error) {
		return measures, nil
	}
	return p
}

func storedMeasures(t *testing.T, d *sql.DB) []string {
	t.Helper()
	rows, err := d.QueryContext(context.Background(), `SELECT item_id, source, field, value FROM measure ORDER BY item_id, field`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var stored []string
	for rows.Next() {
		var itemID, value int64
		var source, field string
		if err := rows.Scan(&itemID, &source, &field, &value); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, fmt.Sprintf("%d %s %s %d", itemID, source, field, value))
	}
	return stored
}

func TestRunReplacesMeasures(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	addItem(t, d, 2)
	a := measuring("a", rule.Measure{ItemID: 1, Field: "listening", Value: 10}, rule.Measure{ItemID: 2, Field: "listening", Value: 20})
	b := measuring("b", rule.Measure{ItemID: 1, Field: "playtime", Value: 5})
	if _, err := rule.RunAll(ctx, d, []rule.Proposer{a, b, proposer("c")}, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	fewer := measuring("a", rule.Measure{ItemID: 1, Field: "listening", Value: 11})
	if _, err := rule.Run(ctx, d, fewer, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rule.Run(ctx, d, proposer("b"), "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"1 a listening 11", "1 b playtime 5"}
	if got := storedMeasures(t, d); !slices.Equal(got, want) {
		t.Fatalf("measures = %v, want %v", got, want)
	}
}

func TestAFailedMeasureKeepsThePreviousProposalsAndMeasures(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	first := measuring("a", rule.Measure{ItemID: 1, Field: "listening", Value: 10})
	first.Propose = proposer("a", statusProposal(1, "ra", "watched", "2026-01-01")).Propose
	if _, err := rule.Run(ctx, d, first, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	broken := proposer("a")
	broken.Measure = func(context.Context, record.Queryer, rule.Weighing) ([]rule.Measure, error) {
		return nil, errors.New("weighing broke")
	}
	if _, err := rule.Run(ctx, d, broken, "public", rule.Weighing{}); err == nil {
		t.Fatal("a broken measure did not fail the run")
	}
	if got := countProposals(t, d, "a"); got != 1 {
		t.Fatalf("proposals = %d", got)
	}
	if got := storedMeasures(t, d); !slices.Equal(got, []string{"1 a listening 10"}) {
		t.Fatalf("measures = %v", got)
	}
}

func TestAMeasureSeesTheEntriesItsOwnRunLogged(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	logsThenMeasures := rule.Proposer{
		Source: "a",
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) {
			return []rule.Proposal{{ItemID: 1, Rule: "ra", Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}}, nil
		},
		Measure: func(ctx context.Context, q record.Queryer, _ rule.Weighing) ([]rule.Measure, error) {
			var logged int64
			if err := q.QueryRowContext(ctx, `SELECT count(*) FROM entry WHERE item_id = 1`).Scan(&logged); err != nil {
				return nil, err
			}
			return []rule.Measure{{ItemID: 1, Field: "logged", Value: logged}}, nil
		},
	}
	if _, err := rule.Run(ctx, d, logsThenMeasures, "public", rule.Weighing{}); err != nil {
		t.Fatal(err)
	}
	if got := storedMeasures(t, d); !slices.Equal(got, []string{"1 a logged 1"}) {
		t.Fatalf("measures = %v", got)
	}
}

func TestRunHandsItsWeighingToTheMeasure(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	weighing := rule.Weighing{Now: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), HalfLives: map[string]time.Duration{"album": 48 * time.Hour}}
	weighs := proposer("a")
	weighs.Measure = func(_ context.Context, _ record.Queryer, w rule.Weighing) ([]rule.Measure, error) {
		return []rule.Measure{
			{ItemID: 1, Field: "now", Value: w.Now.Unix()},
			{ItemID: 1, Field: "hours", Value: int64(w.HalfLives["album"].Hours())},
		}, nil
	}
	if _, err := rule.Run(ctx, d, weighs, "public", weighing); err != nil {
		t.Fatal(err)
	}
	want := []string{"1 a hours 48", fmt.Sprintf("1 a now %d", weighing.Now.Unix())}
	if got := storedMeasures(t, d); !slices.Equal(got, want) {
		t.Fatalf("measures = %v, want %v", got, want)
	}
}

func preparing(source string, prepare func(context.Context, record.Queryer, rule.Weighing) (rule.Prepared, error)) rule.Proposer {
	p := proposer(source)
	p.Prepare = prepare
	return p
}

func count(t *testing.T, d *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunStoresWhatPrepareFound(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	now := time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	heard := timeline.Listening{Plays: []timeline.Play{{Tally: 1, At: now.Add(-time.Hour), Plays: 1}}, Scores: timeline.TalliedByItem}
	p := preparing("a", func(ctx context.Context, _ record.Queryer, w rule.Weighing) (rule.Prepared, error) {
		scoring, err := w.TimelineScoring(ctx, []time.Time{now.Add(-time.Hour)})
		if err != nil {
			return rule.Prepared{}, err
		}
		scoring.Score("artist", func() timeline.Listening { return heard })
		return rule.Prepared{
			Proposals: []rule.Proposal{statusProposal(1, "ra", "watched", "2026-01-01")},
			Measures:  []rule.Measure{{ItemID: 1, Field: "listening", Value: 7}},
			Timelines: scoring.Scored(),
		}, nil
	})
	everyArtist := map[string]rule.TimelineWeighing{"artist": {HalfLife: 30 * 24 * time.Hour, Candidates: func(int64) timeline.Eligibility { return timeline.Ranked }}}
	w := rule.Weighing{Now: now, Timelines: func(context.Context) (map[string]rule.TimelineWeighing, error) { return everyArtist, nil }}
	if _, err := rule.Run(ctx, d, p, "public", w); err != nil {
		t.Fatal(err)
	}
	if n := countProposals(t, d, "a"); n != 1 {
		t.Fatalf("proposals = %d, want 1", n)
	}
	if got, want := storedMeasures(t, d), []string{"1 a listening 7"}; !slices.Equal(got, want) {
		t.Fatalf("measures = %v, want %v", got, want)
	}
	stored := map[string]int{
		"months": count(t, d, `SELECT count(*) FROM timeline_month WHERE kind = 'artist'`),
		"years":  count(t, d, `SELECT count(*) FROM timeline_year WHERE kind = 'artist' AND scored LIKE '%"item":1,%'`),
		"peaks":  count(t, d, `SELECT count(*) FROM timeline_peak WHERE kind = 'artist' AND item_id = 1`),
	}
	if want := map[string]int{"months": 1, "years": 1, "peaks": 1}; !maps.Equal(stored, want) {
		t.Fatalf("stored %v, want %v", stored, want)
	}
}

func TestRunPreparesWithoutHoldingTheDatabase(t *testing.T) {
	ctx, d := openLog(t)
	started := make(chan struct{})
	release := make(chan struct{})
	p := preparing("a", func(context.Context, record.Queryer, rule.Weighing) (rule.Prepared, error) {
		close(started)
		<-release
		return rule.Prepared{}, nil
	})
	ran := make(chan error, 1)
	go func() {
		_, err := rule.Run(ctx, d, p, "public", rule.Weighing{})
		ran <- err
	}()
	<-started
	read := make(chan error, 1)
	go func() {
		var one int
		read <- d.QueryRowContext(ctx, `SELECT 1`).Scan(&one)
	}()
	select {
	case err := <-read:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a read waited for Prepare")
	}
	close(release)
	if err := <-ran; err != nil {
		t.Fatal(err)
	}
}

func TestAPreparedRunDoesNotProposeAgainAfterLogging(t *testing.T) {
	ctx, d := openLog(t)
	addItem(t, d, 1)
	entry := rule.Proposal{ItemID: 1, Rule: "played", Subject: rule.SubjectEntry, Value: rule.EntryLogged}
	p := preparing("a", func(context.Context, record.Queryer, rule.Weighing) (rule.Prepared, error) {
		return rule.Prepared{Proposals: []rule.Proposal{entry}}, nil
	})
	p.Propose = func(context.Context, record.Queryer) ([]rule.Proposal, error) {
		return nil, errors.New("proposed again inside the write transaction")
	}
	report, err := rule.Run(ctx, d, p, "public", rule.Weighing{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Logged, []int64{1}) {
		t.Fatalf("logged %v, want [1]", report.Logged)
	}
}
