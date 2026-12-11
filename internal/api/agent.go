package api

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/store"
)

type agentHandler func(w http.ResponseWriter, r *http.Request, agentID string)

func (s *Server) requireAgent(h agentHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		if tok == "" {
			writeErr(w, 401, "unauthorized", "agent token required")
			return
		}
		id, err := s.Store.AgentByToken(r.Context(), tok)
		if err != nil {
			writeErr(w, 401, "unauthorized", "invalid or revoked agent token")
			return
		}
		if r.Header.Get("Content-Encoding") == "gzip" {
			zr, err := gzip.NewReader(http.MaxBytesReader(w, r.Body, 64<<20))
			if err != nil {
				writeErr(w, 400, "bad_request", "invalid gzip body")
				return
			}
			defer zr.Close()
			r.Body = io.NopCloser(zr) // decompressed size is bounded by the handlers' MaxBytesReader
			r.Header.Del("Content-Encoding")
		}
		h(w, r, id)
	})
}

// AgentConfig is pushed to agents on hello and every heartbeat.
type AgentConfig struct {
	UserAgent   string `json:"user_agent"`
	PerIPLimit  int    `json:"per_ip_limit"`
	TimeoutMS   int    `json:"timeout_ms"`
	MaxBodyKB   int    `json:"max_body_kb"`
	AgentSHA256 string `json:"agent_sha256"`
}

func (s *Server) agentConfig(r *http.Request) (AgentConfig, error) {
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		return AgentConfig{}, err
	}
	ua := st.UserAgent
	if ua == "" {
		ua = fetch.DefaultUserAgent
		if st.InfoURL != "" {
			ua = "en-micro/" + Version + " (+" + st.InfoURL + "; homepage technology index)"
		}
	}
	return AgentConfig{UserAgent: ua, PerIPLimit: st.PerIPLimit, TimeoutMS: st.TimeoutMS, MaxBodyKB: st.MaxBodyKB, AgentSHA256: s.AgentSHA()}, nil
}

// HelloRequest is sent when an agent starts.
type HelloRequest struct {
	Version  string `json:"version"`
	Hostname string `json:"hostname"`
	CPUs     int    `json:"cpus"`
}

func (s *Server) agentHello(w http.ResponseWriter, r *http.Request, id string) {
	var in HelloRequest
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	s.Store.AgentHeartbeat(r.Context(), id, s.clientIP(r), in.Version, store.AgentStats{})
	cfg, err := s.agentConfig(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"agent_id": id, "config": cfg})
}

func (s *Server) agentLease(w http.ResponseWriter, r *http.Request, id string) {
	var in struct {
		Max int `json:"max"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	in.Max = min(max(in.Max, 1), 16)
	s.met().leaseRequests.Add(1)
	blocks, err := s.Store.LeaseBlocks(r.Context(), id, in.Max)
	if err != nil {
		s.fail(w, err)
		return
	}
	if blocks == nil {
		blocks = []store.Block{}
	}
	s.met().blocksLeased.Add(int64(len(blocks)))
	out := map[string]any{"blocks": blocks}
	if len(blocks) == 0 {
		out["retry_after_ms"] = 5000
	}
	writeJSON(w, 200, out)
}

// ResultsRequest uploads a batch for a leased block.
type ResultsRequest struct {
	BlockID    int64          `json:"block_id"`
	Generation int            `json:"generation"`
	Final      bool           `json:"final"`
	Results    []fetch.Result `json:"results"`
}

func (s *Server) agentResults(w http.ResponseWriter, r *http.Request, id string) {
	var in ResultsRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20))
	if err := dec.Decode(&in); err != nil {
		s.fail(w, badRequest("invalid results body: %v", err))
		return
	}
	if len(in.Results) > store.BlockSize {
		s.fail(w, badRequest("batch too large"))
		return
	}
	m := s.met()
	t0 := time.Now()
	err := s.Store.SubmitResults(r.Context(), id, store.LeaseRef{BlockID: in.BlockID, Generation: in.Generation}, in.Results, in.Final)
	if errors.Is(err, store.ErrConflict) {
		m.results409.Add(1)
		writeErr(w, 409, "conflict", "lease lost; drop this block")
		return
	}
	if err != nil {
		m.resultErrors.Add(1)
		s.fail(w, err)
		return
	}
	m.ingest.observe(time.Since(t0).Seconds())
	m.resultBatches.Add(1)
	m.resultsIngested.Add(int64(len(in.Results)))
	writeJSON(w, 200, map[string]int{"accepted": len(in.Results)})
}

// HeartbeatRequest renews leases and reports stats.
type HeartbeatRequest struct {
	Version string           `json:"version"`
	Stats   store.AgentStats `json:"stats"`
	Leases  []store.LeaseRef `json:"leases"`
}

func (s *Server) agentHeartbeat(w http.ResponseWriter, r *http.Request, id string) {
	var in HeartbeatRequest
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	s.met().heartbeats.Add(1)
	if err := s.Store.AgentHeartbeat(r.Context(), id, s.clientIP(r), in.Version, in.Stats); err != nil {
		s.fail(w, err)
		return
	}
	cancel, err := s.Store.RenewLeases(r.Context(), id, in.Leases)
	if err != nil {
		s.fail(w, err)
		return
	}
	cfg, err := s.agentConfig(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if cancel == nil {
		cancel = []int64{}
	}
	writeJSON(w, 200, map[string]any{"cancel": cancel, "config": cfg})
}

func (s *Server) agentBinary(w http.ResponseWriter, r *http.Request, _ string) {
	f, err := os.Open(s.AgentBinary)
	if err != nil {
		writeErr(w, 404, "not_found", "agent binary not configured")
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Agent-SHA256", s.AgentSHA())
	http.ServeContent(w, r, "em-agent", fi.ModTime(), f)
}
