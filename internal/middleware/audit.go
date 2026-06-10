package middleware

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// AuditEvent represents a HIPAA-compliant audit log entry.
type AuditEvent struct {
	Timestamp  string `json:"timestamp"`
	RequestID  string `json:"request_id"`
	UserID     string `json:"user_id"`
	UserEmail  string `json:"user_email"`
	UserRole   string `json:"user_role"`
	Action     string `json:"action"`
	Resource   string `json:"resource"`
	ResourceID string `json:"resource_id,omitempty"`
	PatientID  string `json:"patient_id,omitempty"`
	IPAddress  string `json:"ip_address"`
	UserAgent  string `json:"user_agent"`
	StatusCode int    `json:"status_code"`
	Duration   string `json:"duration"`
}

// AuditMiddleware logs all data access events for HIPAA compliance.
type AuditMiddleware struct {
	logger *log.Logger
}

// NewAuditMiddleware creates a new AuditMiddleware that writes to the given writer.
func NewAuditMiddleware(w io.Writer) *AuditMiddleware {
	return &AuditMiddleware{
		logger: log.New(w, "[AUDIT] ", 0),
	}
}

// LogAccess is HTTP middleware that logs audit events for every request.
func (m *AuditMiddleware) LogAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap the response writer to capture the status code
		ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)

		// Extract user claims if present
		var userID, userEmail, userRole, patientID string
		if claims, ok := ClaimsFromContext(r.Context()); ok {
			userID = claims.UserID
			userEmail = claims.Email
			userRole = claims.Role
			patientID = claims.PatientID
		}

		// Serve the request
		next.ServeHTTP(ww, r)

		duration := time.Since(start)

		// Determine the action from the HTTP method
		action := methodToAction(r.Method)

		// Extract resource ID from the URL path if present
		resourceID := extractResourceID(r.URL.Path)

		event := AuditEvent{
			Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
			RequestID:  chimiddleware.GetReqID(r.Context()),
			UserID:     userID,
			UserEmail:  userEmail,
			UserRole:   userRole,
			Action:     action,
			Resource:   "patient",
			ResourceID: resourceID,
			PatientID:  patientID,
			IPAddress:  r.RemoteAddr,
			UserAgent:  r.UserAgent(),
			StatusCode: ww.Status(),
			Duration:   duration.String(),
		}

		eventJSON, err := json.Marshal(event)
		if err != nil {
			m.logger.Printf("ERROR: failed to marshal audit event: %v", err)
			return
		}

		m.logger.Println(string(eventJSON))
	})
}

// methodToAction maps HTTP methods to human-readable action names.
func methodToAction(method string) string {
	switch method {
	case http.MethodGet:
		return "READ"
	case http.MethodPost:
		return "CREATE"
	case http.MethodPut:
		return "UPDATE"
	case http.MethodDelete:
		return "DELETE"
	default:
		return method
	}
}

// extractResourceID attempts to extract a resource UUID from the URL path.
// Expected paths: /api/v1/patients or /api/v1/patients/{id}
func extractResourceID(path string) string {
	// Simple extraction: split by "/" and look for a UUID-length segment after "patients"
	parts := splitPath(path)
	for i, part := range parts {
		if part == "patients" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}

// splitPath splits a URL path into non-empty segments.
func splitPath(path string) []string {
	var parts []string
	current := ""
	for _, c := range path {
		if c == '/' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(c)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}
