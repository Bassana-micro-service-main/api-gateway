package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"
)

type traceEvent struct {
	TraceID   string `json:"trace_id"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	Duration  string `json:"duration"`
	Timestamp string `json:"timestamp"`
}

func Tracing() func(http.Handler) http.Handler {
	otlpEndpoint := strings.TrimSpace(os.Getenv("OTLP_HTTP_ENDPOINT"))
	client := &http.Client{Timeout: 2 * time.Second}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			traceID := r.Header.Get("X-Trace-Id")
			if traceID == "" {
				traceID = time.Now().UTC().Format("20060102T150405.000000000")
			}
			w.Header().Set("X-Trace-Id", traceID)

			start := time.Now()
			rec := &traceStatusRecorder{ResponseWriter: w, code: http.StatusOK}
			next.ServeHTTP(rec, r)

			if otlpEndpoint == "" {
				return
			}
			ev := traceEvent{
				TraceID:   traceID,
				Method:    r.Method,
				Path:      r.URL.Path,
				Status:    rec.code,
				Duration:  time.Since(start).String(),
				Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			}
			go sendTrace(client, otlpEndpoint, ev)
		})
	}
}

type traceStatusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *traceStatusRecorder) WriteHeader(statusCode int) {
	s.code = statusCode
	s.ResponseWriter.WriteHeader(statusCode)
}

func sendTrace(client *http.Client, endpoint string, ev traceEvent) {
	body, err := json.Marshal(ev)
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	_, _ = client.Do(req)
}
