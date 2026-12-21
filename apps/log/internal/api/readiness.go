package api

import (
	"net/http"
	"sync/atomic"
)

type Ready int32

const (
	Serving Ready = iota
	Starting
	Rebuilding
)

const retryAfterSeconds = "30"

type Readiness struct {
	state atomic.Int32
}

func (r *Readiness) Set(state Ready) {
	r.state.Store(int32(state))
}

func (r *Readiness) Now() Ready {
	return Ready(r.state.Load())
}

func (s *Server) whenServing(handle http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Readiness.Now() != Serving {
			w.Header().Set("Retry-After", retryAfterSeconds)
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusServiceUnavailable, "the log is starting")
			return
		}
		handle(w, r)
	}
}
