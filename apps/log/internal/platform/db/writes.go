package db

import (
	"errors"
	"sync/atomic"

	"modernc.org/sqlite"
)

var commits atomic.Uint64

const keepTheCommit = 0

func init() {
	sqlite.RegisterConnectionHook(countCommits)
}

func countCommits(conn sqlite.ExecQuerierContext, _ string) error {
	hooks, ok := conn.(sqlite.HookRegisterer)
	if !ok {
		return errors.New("sqlite connection takes no commit hook")
	}
	hooks.RegisterCommitHook(func() int32 {
		commits.Add(1)
		return keepTheCommit
	})
	return nil
}

func Commits() uint64 {
	return commits.Load()
}
