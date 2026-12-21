package store

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
)

func (s *Store) Propose(ctx context.Context, source string) error {
	i := slices.IndexFunc(s.proposers, func(p rule.Proposer) bool { return p.Source == source })
	if i < 0 {
		return fmt.Errorf("%w: no rules for source %q", ErrNotFound, source)
	}
	s.passes.Lock()
	defer s.passes.Unlock()
	w, err := s.weighing(ctx)
	if err != nil {
		return err
	}
	return s.reported(rule.Run(ctx, s.db, s.proposers[i], string(NewEntryVisibility), w))
}

func (s *Store) proposeFollowing(ctx context.Context, changed []int64) {
	for _, p := range s.proposers {
		if p.Follows == "" {
			continue
		}
		followed, err := s.holdsKind(ctx, changed, p.Follows)
		if err == nil && followed {
			err = s.Propose(ctx, p.Source)
		}
		if err != nil {
			slog.Error("the change is saved, but the rules that follow it failed", "source", p.Source, "err", err)
		}
	}
}

func (s *Store) holdsKind(ctx context.Context, itemIDs []int64, kindName string) (bool, error) {
	found := 0
	err := forChunks(itemIDs, func(chunk []int64) error {
		var inChunk int
		err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE kind = ? AND id IN (`+placeholders(len(chunk))+`)`,
			append([]any{kindName}, int64sAsArgs(chunk)...)...).Scan(&inChunk)
		found += inChunk
		return err
	})
	return found > 0, err
}

func (s *Store) ProposeAll(ctx context.Context) error {
	s.passes.Lock()
	defer s.passes.Unlock()
	w, err := s.weighing(ctx)
	if err != nil {
		return err
	}
	return s.reported(rule.RunAll(ctx, s.db, s.proposers, string(NewEntryVisibility), w))
}

func (s *Store) weighing(ctx context.Context) (rule.Weighing, error) {
	all, err := s.AllKindSettings(ctx)
	if err != nil {
		return rule.Weighing{}, err
	}
	halfLives := map[string]time.Duration{}
	for name, settings := range all {
		if settings.Listening != nil {
			halfLives[name] = settings.Listening.HalfLife()
		}
	}
	timelines := func(ctx context.Context) (map[string]rule.TimelineWeighing, error) {
		return s.timelineWeighings(ctx, halfLives)
	}
	return rule.Weighing{Now: time.Now().UTC(), HalfLives: halfLives, Timelines: timelines}, nil
}

func (s *Store) reported(report rule.Report, err error) error {
	if err != nil {
		return err
	}
	if len(report.Logged) > 0 {
		slog.Info("rules logged items", "count", len(report.Logged))
	}
	return nil
}

func (s *Store) inTxThenPropose(ctx context.Context, work func(tx *sql.Tx) error) error {
	if err := s.inTx(ctx, work); err != nil {
		return err
	}
	if err := s.ProposeAll(ctx); err != nil {
		return fmt.Errorf("saved, but proposing again failed: %w", err)
	}
	return nil
}

func (s *Store) attachProposals(ctx context.Context, ids []int64, byID map[int64]*ItemView) error {
	for _, v := range byID {
		v.Suggestions = []Suggestion{}
	}
	return forChunks(ids, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT item_id, rule, subject, value, strength, coalesce(changed_at, '') FROM proposal
			WHERE item_id IN (`+placeholders(len(chunk))+`) AND subject IN (?, ?, ?)
			AND NOT (subject = ? AND strength = ? AND NOT EXISTS (
				SELECT 1 FROM item i JOIN kind_status ks ON ks.kind = i.kind AND ks.status = proposal.value
				WHERE i.id = proposal.item_id))
			ORDER BY item_id, rule, subject, value`,
			append(int64sAsArgs(chunk), rule.SubjectStatus, rule.SubjectTag, rule.SubjectDismissal, rule.SubjectStatus, rule.Applying)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var p rule.Proposal
			if err := rows.Scan(&id, &p.Rule, &p.Subject, &p.Value, &p.Strength, &p.ChangedAt); err != nil {
				return err
			}
			attachProposal(byID[id], p)
		}
		return rows.Err()
	})
}

func attachProposal(v *ItemView, p rule.Proposal) {
	switch {
	case p.Strength == rule.Suggesting:
		v.Suggestions = append(v.Suggestions, Suggestion{Rule: p.Rule, Subject: p.Subject, Value: p.Value})
	case p.Subject == rule.SubjectStatus && v.Entry != nil:
		v.Entry.StatusProposals = append(v.Entry.StatusProposals, StatusProposal{Rule: p.Rule, Value: p.Value, ChangedAt: p.ChangedAt})
	}
}
