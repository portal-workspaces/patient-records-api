package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/portal-workspaces/patient-records-api/internal/middleware"
	"github.com/portal-workspaces/patient-records-api/internal/models"
	"github.com/portal-workspaces/patient-records-api/internal/store"
)

const (
	defaultLimit  = 20
	maxLimit      = 100
	defaultOffset = 0
)

// PatientHandler contains HTTP handlers for patient CRUD operations.
type PatientHandler struct {
	store store.PatientStore
}

// NewPatientHandler creates a new PatientHandler with the given store.
func NewPatientHandler(s store.PatientStore) *PatientHandler {
	return &PatientHandler{store: s}
}

// List returns a paginated list of patients.
func (h *PatientHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing authentication claims")
		return
	}

	// Only admin and provider roles can list all patients
	if claims.Role != "admin" && claims.Role != "provider" {
		writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions to list patients")
		return
	}

	limit, err := parseIntQuery(r, "limit", defaultLimit)
	if err != nil || limit < 1 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}

	offset, err := parseIntQuery(r, "offset", defaultOffset)
	if err != nil || offset < 0 {
		offset = defaultOffset
	}

	patients, total, err := h.store.List(r.Context(), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to retrieve patients")
		return
	}

	resp := models.PatientListResponse{
		Patients: patients,
		Total:    total,
		Limit:    limit,
		Offset:   offset,
	}

	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	writeJSON(w, http.StatusOK, resp)
}

// Create handles creating a new patient record.
func (h *PatientHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing authentication claims")
		return
	}

	if claims.Role != "admin" && claims.Role != "provider" {
		writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions to create patients")
		return
	}

	var req models.CreatePatientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON payload")
		return
	}

	if validationErrs := req.Validate(); len(validationErrs) > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error":   "validation_error",
			"message": "request validation failed",
			"details": validationErrs,
		})
		return
	}

	patient, err := h.store.Create(r.Context(), &req)
	if err != nil {
		if errors.Is(err, store.ErrDuplicateRecord) {
			writeError(w, http.StatusConflict, "conflict", "a patient with this information already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create patient")
		return
	}

	writeJSON(w, http.StatusCreated, patient)
}

// GetByID retrieves a single patient by their UUID.
func (h *PatientHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing authentication claims")
		return
	}

	idParam := chi.URLParam(r, "id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid patient ID format")
		return
	}

	// Patients can only view their own record
	if claims.Role == "patient" && claims.PatientID != id.String() {
		writeError(w, http.StatusForbidden, "forbidden", "you can only access your own record")
		return
	}

	patient, err := h.store.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "patient not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to retrieve patient")
		return
	}

	writeJSON(w, http.StatusOK, patient)
}

// Update modifies an existing patient record.
func (h *PatientHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing authentication claims")
		return
	}

	if claims.Role != "admin" && claims.Role != "provider" {
		writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions to update patients")
		return
	}

	idParam := chi.URLParam(r, "id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid patient ID format")
		return
	}

	var req models.UpdatePatientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON payload")
		return
	}

	patient, err := h.store.Update(r.Context(), id, &req)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "patient not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to update patient")
		return
	}

	writeJSON(w, http.StatusOK, patient)
}

// Delete removes a patient record (soft delete).
func (h *PatientHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing authentication claims")
		return
	}

	if claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden", "only admins can delete patient records")
		return
	}

	idParam := chi.URLParam(r, "id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid patient ID format")
		return
	}

	if err := h.store.Delete(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "patient not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to delete patient")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// writeJSON serializes v as JSON and writes it to the response.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeError writes a structured error response.
func writeError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(models.ErrorResponse{
		Error:   errType,
		Message: message,
		Code:    status,
	})
}

// parseIntQuery parses an integer query parameter with a default fallback.
func parseIntQuery(r *http.Request, key string, defaultVal int) (int, error) {
	val := r.URL.Query().Get(key)
	if val == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(val)
}
