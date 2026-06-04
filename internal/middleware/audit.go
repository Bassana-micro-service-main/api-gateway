package middleware

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type auditLogPayload struct {
	Action    string `json:"action"`
	Entity    string `json:"entityName"`
	EntityID  string `json:"entityId"`
	OldValue  any    `json:"oldValue,omitempty"`
	NewValue  any    `json:"newValue,omitempty"`
	Status    string `json:"status"`
	IPAddress string `json:"ipAddress"`
	UserAgent string `json:"userAgent"`
}

func Audit() func(http.Handler) http.Handler {
	baseURL := strings.TrimSpace(os.Getenv("AUDIT_SERVICE_URL"))
	if baseURL == "" {
		baseURL = "http://audit-service:8300"
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/audit-logs"
	client := &http.Client{Timeout: 2 * time.Second}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := &auditStatusRecorder{ResponseWriter: w, code: http.StatusOK}
			next.ServeHTTP(rec, r)

			if r.URL.Path == "/metrics" || r.URL.Path == "/health" {
				return
			}

			payload := auditLogPayload{
				Action:    toAuditAction(r),
				Entity:    "gateway_request",
				EntityID:  r.URL.Path,
				Status:    toAuditStatus(rec.code),
				IPAddress: clientIPFromRequest(r),
				UserAgent: r.UserAgent(),
			}
			go sendAuditLog(client, endpoint, payload)
		})
	}
}

type auditStatusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *auditStatusRecorder) WriteHeader(statusCode int) {
	s.code = statusCode
	s.ResponseWriter.WriteHeader(statusCode)
}

func sendAuditLog(client *http.Client, endpoint string, payload auditLogPayload) {
	body, err := json.Marshal(payload)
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

func toAuditAction(r *http.Request) string {
	switch r.Method {
	case http.MethodPost:
		if strings.HasSuffix(r.URL.Path, "/login") {
			return "login"
		}
		if strings.HasSuffix(r.URL.Path, "/logout") {
			return "logout"
		}
		return "create"
	case http.MethodPut, http.MethodPatch:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return "read"
	}
}

func toAuditStatus(statusCode int) string {
	if statusCode >= 200 && statusCode < 400 {
		return "success"
	}
	return "failed"
}

func clientIPFromRequest(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
