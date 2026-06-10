package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/portal-workspaces/patient-records-api/internal/middleware"
	"github.com/portal-workspaces/patient-records-api/internal/models"
	"github.com/portal-workspaces/patient-records-api/internal/store"
)

// mockPatientStore implements store.PatientStore for testing.
type mockPatientStore struct {
	patients map[uuid.UUID]*models.Patient
}

func newMockStore() *mockPatientStore {
	return &mockPatientStore{patients: make(map[uuid.UUID]*models.Patient)}
}

func (m *mockPatientStore) Create(_ context.Context, req *models.CreatePatientRequest) (*models.Patient, error) {
	id := uuid.New()
	now := time.Now().UTC()
	p := &models.Patient{
		ID:               id,
		FirstName:        req.FirstName,
		LastName:         req.LastName,
		DateOfBirth:      req.DateOfBirth,
		Gender:           req.Gender,
		MRN:              "MV-TEST1234",
		Email:            req.Email,
		Phone:            req.Phone,
		Address:          req.Address,
		EmergencyContact: req.EmergencyContact,
		InsuranceInfo:    req.InsuranceInfo,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.patients[id] = p
	return p, nil
}

func (m *mockPatientStore) GetByID(_ context.Context, id uuid.UUID) (*models.Patient, error) {
	p, ok := m.patients[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return p, nil
}

func (m *mockPatientStore) List(_ context.Context, limit, offset int) ([]models.Patient, int, error) {
	all := make([]models.Patient, 0, len(m.patients))
	for _, p := range m.patients {
		all = append(all, *p)
	}

	total := len(all)
	if offset >= total {
		return []models.Patient{}, total, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	return all[offset:end], total, nil
}

func (m *mockPatientStore) Update(_ context.Context, id uuid.UUID, req *models.UpdatePatientRequest) (*models.Patient, error) {
	p, ok := m.patients[id]
	if !ok {
		return nil, store.ErrNotFound
	}

	if req.FirstName != nil {
		p.FirstName = *req.FirstName
	}
	if req.LastName != nil {
		p.LastName = *req.LastName
	}
	if req.Email != nil {
		p.Email = *req.Email
	}
	p.UpdatedAt = time.Now().UTC()
	return p, nil
}

func (m *mockPatientStore) Delete(_ context.Context, id uuid.UUID) error {
	if _, ok := m.patients[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.patients, id)
	return nil
}

// setupTestRouter creates a chi router with claims injected into context for testing.
func setupTestRouter(h *PatientHandler, claims *middleware.UserClaims) *chi.Mux {
	r := chi.NewRouter()

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if claims != nil {
				// Use the middleware's SetClaimsForTest to inject claims
				ctx := middleware.ContextWithClaims(r.Context(), claims)
				next.ServeHTTP(w, r.WithContext(ctx))
			} else {
				next.ServeHTTP(w, r)
			}
		})
	})

	r.Route("/api/v1/patients", func(r chi.Router) {
		r.Get("/", h.List)
		r.Post("/", h.Create)
		r.Get("/{id}", h.GetByID)
		r.Put("/{id}", h.Update)
		r.Delete("/{id}", h.Delete)
	})

	return r
}

func validCreateRequest() models.CreatePatientRequest {
	return models.CreatePatientRequest{
		FirstName:   "Jane",
		LastName:    "Doe",
		DateOfBirth: "1990-05-15",
		Gender:      "female",
		Email:       "jane.doe@example.com",
		Phone:       "555-0100",
		Address: models.Address{
			Street: "123 Main St",
			City:   "Springfield",
			State:  "IL",
			Zip:    "62701",
		},
		EmergencyContact: models.EmergencyContact{
			Name:         "John Doe",
			Relationship: "spouse",
			Phone:        "555-0101",
		},
		InsuranceInfo: models.InsuranceInfo{
			Provider:     "Blue Cross",
			PolicyNumber: "BC-123456",
			GroupNumber:  "GRP-789",
		},
	}
}

func adminClaims() *middleware.UserClaims {
	return &middleware.UserClaims{
		UserID: "user-admin-1",
		Email:  "admin@medvault.com",
		Role:   "admin",
	}
}

func providerClaims() *middleware.UserClaims {
	return &middleware.UserClaims{
		UserID: "user-provider-1",
		Email:  "dr.smith@medvault.com",
		Role:   "provider",
	}
}

func patientClaims(patientID string) *middleware.UserClaims {
	return &middleware.UserClaims{
		UserID:    "user-patient-1",
		Email:     "patient@example.com",
		Role:      "patient",
		PatientID: patientID,
	}
}

func TestPatientHandler_Create(t *testing.T) {
	tests := []struct {
		name           string
		claims         *middleware.UserClaims
		body           interface{}
		expectedStatus int
	}{
		{
			name:           "admin can create patient",
			claims:         adminClaims(),
			body:           validCreateRequest(),
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "provider can create patient",
			claims:         providerClaims(),
			body:           validCreateRequest(),
			expectedStatus: http.StatusCreated,
		},
		{
			name:           "patient role cannot create",
			claims:         patientClaims("some-id"),
			body:           validCreateRequest(),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "no auth returns unauthorized",
			claims:         nil,
			body:           validCreateRequest(),
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:   "missing required fields returns validation error",
			claims: adminClaims(),
			body: models.CreatePatientRequest{
				FirstName: "Jane",
				// Missing required fields
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name:           "invalid JSON returns bad request",
			claims:         adminClaims(),
			body:           "not json",
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:   "invalid date format returns validation error",
			claims: adminClaims(),
			body: func() models.CreatePatientRequest {
				req := validCreateRequest()
				req.DateOfBirth = "15/05/1990"
				return req
			}(),
			expectedStatus: http.StatusUnprocessableEntity,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms := newMockStore()
			h := NewPatientHandler(ms)
			router := setupTestRouter(h, tt.claims)

			var body []byte
			switch v := tt.body.(type) {
			case string:
				body = []byte(v)
			default:
				body, _ = json.Marshal(v)
			}

			req := httptest.NewRequest(http.MethodPost, "/api/v1/patients", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d; body: %s", tt.expectedStatus, rec.Code, rec.Body.String())
			}

			if tt.expectedStatus == http.StatusCreated {
				var patient models.Patient
				if err := json.NewDecoder(rec.Body).Decode(&patient); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				if patient.ID == uuid.Nil {
					t.Error("expected non-nil patient ID")
				}
				if patient.MRN == "" {
					t.Error("expected non-empty MRN")
				}
			}
		})
	}
}

func TestPatientHandler_GetByID(t *testing.T) {
	ms := newMockStore()
	h := NewPatientHandler(ms)

	// Pre-populate a patient
	created, _ := ms.Create(context.Background(), &models.CreatePatientRequest{
		FirstName:        "Jane",
		LastName:         "Doe",
		DateOfBirth:      "1990-05-15",
		Gender:           "female",
		Email:            "jane@example.com",
		Phone:            "555-0100",
		EmergencyContact: models.EmergencyContact{Name: "John", Phone: "555-0101"},
		InsuranceInfo:    models.InsuranceInfo{Provider: "BC", PolicyNumber: "P1"},
	})

	tests := []struct {
		name           string
		id             string
		claims         *middleware.UserClaims
		expectedStatus int
	}{
		{
			name:           "admin can get any patient",
			id:             created.ID.String(),
			claims:         adminClaims(),
			expectedStatus: http.StatusOK,
		},
		{
			name:           "provider can get any patient",
			id:             created.ID.String(),
			claims:         providerClaims(),
			expectedStatus: http.StatusOK,
		},
		{
			name:           "patient can get own record",
			id:             created.ID.String(),
			claims:         patientClaims(created.ID.String()),
			expectedStatus: http.StatusOK,
		},
		{
			name:           "patient cannot get other record",
			id:             created.ID.String(),
			claims:         patientClaims("different-id"),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "not found returns 404",
			id:             uuid.New().String(),
			claims:         adminClaims(),
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "invalid UUID returns 400",
			id:             "not-a-uuid",
			claims:         adminClaims(),
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "no auth returns 401",
			id:             created.ID.String(),
			claims:         nil,
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter(h, tt.claims)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/patients/"+tt.id, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d; body: %s", tt.expectedStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPatientHandler_List(t *testing.T) {
	ms := newMockStore()
	h := NewPatientHandler(ms)

	// Pre-populate 5 patients
	for i := 0; i < 5; i++ {
		req := validCreateRequest()
		req.FirstName = "Patient"
		req.LastName = string(rune('A' + i))
		ms.Create(context.Background(), &req)
	}

	tests := []struct {
		name           string
		query          string
		claims         *middleware.UserClaims
		expectedStatus int
		expectedCount  int
		expectedTotal  int
	}{
		{
			name:           "list all patients with defaults",
			query:          "",
			claims:         adminClaims(),
			expectedStatus: http.StatusOK,
			expectedCount:  5,
			expectedTotal:  5,
		},
		{
			name:           "list with limit",
			query:          "?limit=2",
			claims:         adminClaims(),
			expectedStatus: http.StatusOK,
			expectedCount:  2,
			expectedTotal:  5,
		},
		{
			name:           "list with offset",
			query:          "?limit=2&offset=3",
			claims:         adminClaims(),
			expectedStatus: http.StatusOK,
			expectedCount:  2,
			expectedTotal:  5,
		},
		{
			name:           "offset beyond total returns empty",
			query:          "?offset=100",
			claims:         adminClaims(),
			expectedStatus: http.StatusOK,
			expectedCount:  0,
			expectedTotal:  5,
		},
		{
			name:           "patient role cannot list",
			query:          "",
			claims:         patientClaims("some-id"),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "provider can list",
			query:          "",
			claims:         providerClaims(),
			expectedStatus: http.StatusOK,
			expectedCount:  5,
			expectedTotal:  5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter(h, tt.claims)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/patients/"+tt.query, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d; body: %s", tt.expectedStatus, rec.Code, rec.Body.String())
			}

			if tt.expectedStatus == http.StatusOK {
				var resp models.PatientListResponse
				if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}
				if len(resp.Patients) != tt.expectedCount {
					t.Errorf("expected %d patients, got %d", tt.expectedCount, len(resp.Patients))
				}
				if resp.Total != tt.expectedTotal {
					t.Errorf("expected total %d, got %d", tt.expectedTotal, resp.Total)
				}
			}
		})
	}
}

func TestPatientHandler_Update(t *testing.T) {
	ms := newMockStore()
	h := NewPatientHandler(ms)

	created, _ := ms.Create(context.Background(), &models.CreatePatientRequest{
		FirstName:        "Jane",
		LastName:         "Doe",
		DateOfBirth:      "1990-05-15",
		Gender:           "female",
		Email:            "jane@example.com",
		Phone:            "555-0100",
		EmergencyContact: models.EmergencyContact{Name: "John", Phone: "555-0101"},
		InsuranceInfo:    models.InsuranceInfo{Provider: "BC", PolicyNumber: "P1"},
	})

	newName := "Janet"

	tests := []struct {
		name           string
		id             string
		claims         *middleware.UserClaims
		body           interface{}
		expectedStatus int
	}{
		{
			name:   "admin can update patient",
			id:     created.ID.String(),
			claims: adminClaims(),
			body: models.UpdatePatientRequest{
				FirstName: &newName,
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:   "provider can update patient",
			id:     created.ID.String(),
			claims: providerClaims(),
			body: models.UpdatePatientRequest{
				FirstName: &newName,
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:   "patient role cannot update",
			id:     created.ID.String(),
			claims: patientClaims("some-id"),
			body: models.UpdatePatientRequest{
				FirstName: &newName,
			},
			expectedStatus: http.StatusForbidden,
		},
		{
			name:   "not found returns 404",
			id:     uuid.New().String(),
			claims: adminClaims(),
			body: models.UpdatePatientRequest{
				FirstName: &newName,
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "invalid UUID returns 400",
			id:             "bad-uuid",
			claims:         adminClaims(),
			body:           models.UpdatePatientRequest{},
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter(h, tt.claims)

			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/patients/"+tt.id, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d; body: %s", tt.expectedStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPatientHandler_Delete(t *testing.T) {
	ms := newMockStore()
	h := NewPatientHandler(ms)

	created, _ := ms.Create(context.Background(), &models.CreatePatientRequest{
		FirstName:        "Jane",
		LastName:         "Doe",
		DateOfBirth:      "1990-05-15",
		Gender:           "female",
		Email:            "jane@example.com",
		Phone:            "555-0100",
		EmergencyContact: models.EmergencyContact{Name: "John", Phone: "555-0101"},
		InsuranceInfo:    models.InsuranceInfo{Provider: "BC", PolicyNumber: "P1"},
	})

	tests := []struct {
		name           string
		id             string
		claims         *middleware.UserClaims
		expectedStatus int
	}{
		{
			name:           "provider cannot delete",
			id:             created.ID.String(),
			claims:         providerClaims(),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "patient cannot delete",
			id:             created.ID.String(),
			claims:         patientClaims("some-id"),
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "admin can delete patient",
			id:             created.ID.String(),
			claims:         adminClaims(),
			expectedStatus: http.StatusNoContent,
		},
		{
			name:           "delete already deleted returns 404",
			id:             created.ID.String(),
			claims:         adminClaims(),
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "not found returns 404",
			id:             uuid.New().String(),
			claims:         adminClaims(),
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "invalid UUID returns 400",
			id:             "not-valid",
			claims:         adminClaims(),
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "no auth returns 401",
			id:             uuid.New().String(),
			claims:         nil,
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupTestRouter(h, tt.claims)

			req := httptest.NewRequest(http.MethodDelete, "/api/v1/patients/"+tt.id, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d; body: %s", tt.expectedStatus, rec.Code, rec.Body.String())
			}
		})
	}
}
