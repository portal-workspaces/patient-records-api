package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/portal-workspaces/patient-records-api/internal/models"
)

// Sentinel errors for store operations.
var (
	ErrNotFound        = errors.New("record not found")
	ErrDuplicateRecord = errors.New("duplicate record")
)

// PatientStore defines the interface for patient data operations.
type PatientStore interface {
	Create(ctx context.Context, req *models.CreatePatientRequest) (*models.Patient, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Patient, error)
	List(ctx context.Context, limit, offset int) ([]models.Patient, int, error)
	Update(ctx context.Context, id uuid.UUID, req *models.UpdatePatientRequest) (*models.Patient, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// PostgresPatientStore implements PatientStore using PostgreSQL.
type PostgresPatientStore struct {
	db *sql.DB
}

// NewPostgresPatientStore creates a new PostgresPatientStore.
func NewPostgresPatientStore(db *sql.DB) *PostgresPatientStore {
	return &PostgresPatientStore{db: db}
}

const createPatientQuery = `
	INSERT INTO patients (
		id, first_name, last_name, date_of_birth, gender, ssn_hash, mrn,
		email, phone, address_street, address_city, address_state, address_zip,
		emergency_contact_name, emergency_contact_relationship, emergency_contact_phone, emergency_contact_email,
		insurance_provider, insurance_policy_number, insurance_group_number,
		created_at, updated_at
	) VALUES (
		$1, $2, $3, $4, $5, $6, $7,
		$8, $9, $10, $11, $12, $13,
		$14, $15, $16, $17,
		$18, $19, $20,
		$21, $22
	) RETURNING id, created_at, updated_at`

const getPatientByIDQuery = `
	SELECT
		id, first_name, last_name, date_of_birth, gender, ssn_hash, mrn,
		email, phone, address_street, address_city, address_state, address_zip,
		emergency_contact_name, emergency_contact_relationship, emergency_contact_phone, emergency_contact_email,
		insurance_provider, insurance_policy_number, insurance_group_number,
		created_at, updated_at
	FROM patients
	WHERE id = $1 AND deleted_at IS NULL`

const listPatientsQuery = `
	SELECT
		id, first_name, last_name, date_of_birth, gender, ssn_hash, mrn,
		email, phone, address_street, address_city, address_state, address_zip,
		emergency_contact_name, emergency_contact_relationship, emergency_contact_phone, emergency_contact_email,
		insurance_provider, insurance_policy_number, insurance_group_number,
		created_at, updated_at
	FROM patients
	WHERE deleted_at IS NULL
	ORDER BY created_at DESC
	LIMIT $1 OFFSET $2`

const countPatientsQuery = `
	SELECT COUNT(*) FROM patients WHERE deleted_at IS NULL`

const deletePatientQuery = `
	UPDATE patients SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`

// Create inserts a new patient into the database.
func (s *PostgresPatientStore) Create(ctx context.Context, req *models.CreatePatientRequest) (*models.Patient, error) {
	id := uuid.New()
	now := time.Now().UTC()
	mrn := generateMRN()

	var ssnHash string
	if req.SSN != "" {
		hash := sha256.Sum256([]byte(req.SSN))
		ssnHash = fmt.Sprintf("%x", hash)
	}

	patient := &models.Patient{
		ID:          id,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		DateOfBirth: req.DateOfBirth,
		Gender:      req.Gender,
		SSNHash:     ssnHash,
		MRN:         mrn,
		Email:       req.Email,
		Phone:       req.Phone,
		Address:     req.Address,
		EmergencyContact: req.EmergencyContact,
		InsuranceInfo:    req.InsuranceInfo,
	}

	err := s.db.QueryRowContext(ctx, createPatientQuery,
		id, req.FirstName, req.LastName, req.DateOfBirth, req.Gender, ssnHash, mrn,
		req.Email, req.Phone,
		req.Address.Street, req.Address.City, req.Address.State, req.Address.Zip,
		req.EmergencyContact.Name, req.EmergencyContact.Relationship, req.EmergencyContact.Phone, req.EmergencyContact.Email,
		req.InsuranceInfo.Provider, req.InsuranceInfo.PolicyNumber, req.InsuranceInfo.GroupNumber,
		now, now,
	).Scan(&patient.ID, &patient.CreatedAt, &patient.UpdatedAt)

	if err != nil {
		if pgErr, ok := err.(*pq.Error); ok && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateRecord, pgErr.Detail)
		}
		return nil, fmt.Errorf("creating patient: %w", err)
	}

	return patient, nil
}

// GetByID retrieves a patient by their UUID.
func (s *PostgresPatientStore) GetByID(ctx context.Context, id uuid.UUID) (*models.Patient, error) {
	patient := &models.Patient{}

	err := s.db.QueryRowContext(ctx, getPatientByIDQuery, id).Scan(
		&patient.ID, &patient.FirstName, &patient.LastName,
		&patient.DateOfBirth, &patient.Gender, &patient.SSNHash, &patient.MRN,
		&patient.Email, &patient.Phone,
		&patient.Address.Street, &patient.Address.City, &patient.Address.State, &patient.Address.Zip,
		&patient.EmergencyContact.Name, &patient.EmergencyContact.Relationship,
		&patient.EmergencyContact.Phone, &patient.EmergencyContact.Email,
		&patient.InsuranceInfo.Provider, &patient.InsuranceInfo.PolicyNumber, &patient.InsuranceInfo.GroupNumber,
		&patient.CreatedAt, &patient.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("getting patient by id: %w", err)
	}

	return patient, nil
}

// List returns a paginated list of patients and the total count.
func (s *PostgresPatientStore) List(ctx context.Context, limit, offset int) ([]models.Patient, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, countPatientsQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting patients: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, listPatientsQuery, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("listing patients: %w", err)
	}
	defer rows.Close()

	var patients []models.Patient
	for rows.Next() {
		var p models.Patient
		if err := rows.Scan(
			&p.ID, &p.FirstName, &p.LastName,
			&p.DateOfBirth, &p.Gender, &p.SSNHash, &p.MRN,
			&p.Email, &p.Phone,
			&p.Address.Street, &p.Address.City, &p.Address.State, &p.Address.Zip,
			&p.EmergencyContact.Name, &p.EmergencyContact.Relationship,
			&p.EmergencyContact.Phone, &p.EmergencyContact.Email,
			&p.InsuranceInfo.Provider, &p.InsuranceInfo.PolicyNumber, &p.InsuranceInfo.GroupNumber,
			&p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scanning patient row: %w", err)
		}
		patients = append(patients, p)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating patient rows: %w", err)
	}

	if patients == nil {
		patients = []models.Patient{}
	}

	return patients, total, nil
}

// Update modifies an existing patient record using a dynamic query.
func (s *PostgresPatientStore) Update(ctx context.Context, id uuid.UUID, req *models.UpdatePatientRequest) (*models.Patient, error) {
	setClauses := []string{}
	args := []interface{}{}
	argIdx := 1

	if req.FirstName != nil {
		setClauses = append(setClauses, fmt.Sprintf("first_name = $%d", argIdx))
		args = append(args, *req.FirstName)
		argIdx++
	}
	if req.LastName != nil {
		setClauses = append(setClauses, fmt.Sprintf("last_name = $%d", argIdx))
		args = append(args, *req.LastName)
		argIdx++
	}
	if req.DateOfBirth != nil {
		setClauses = append(setClauses, fmt.Sprintf("date_of_birth = $%d", argIdx))
		args = append(args, *req.DateOfBirth)
		argIdx++
	}
	if req.Gender != nil {
		setClauses = append(setClauses, fmt.Sprintf("gender = $%d", argIdx))
		args = append(args, *req.Gender)
		argIdx++
	}
	if req.Email != nil {
		setClauses = append(setClauses, fmt.Sprintf("email = $%d", argIdx))
		args = append(args, *req.Email)
		argIdx++
	}
	if req.Phone != nil {
		setClauses = append(setClauses, fmt.Sprintf("phone = $%d", argIdx))
		args = append(args, *req.Phone)
		argIdx++
	}
	if req.Address != nil {
		setClauses = append(setClauses,
			fmt.Sprintf("address_street = $%d", argIdx),
			fmt.Sprintf("address_city = $%d", argIdx+1),
			fmt.Sprintf("address_state = $%d", argIdx+2),
			fmt.Sprintf("address_zip = $%d", argIdx+3),
		)
		args = append(args, req.Address.Street, req.Address.City, req.Address.State, req.Address.Zip)
		argIdx += 4
	}
	if req.EmergencyContact != nil {
		setClauses = append(setClauses,
			fmt.Sprintf("emergency_contact_name = $%d", argIdx),
			fmt.Sprintf("emergency_contact_relationship = $%d", argIdx+1),
			fmt.Sprintf("emergency_contact_phone = $%d", argIdx+2),
			fmt.Sprintf("emergency_contact_email = $%d", argIdx+3),
		)
		args = append(args, req.EmergencyContact.Name, req.EmergencyContact.Relationship,
			req.EmergencyContact.Phone, req.EmergencyContact.Email)
		argIdx += 4
	}
	if req.InsuranceInfo != nil {
		setClauses = append(setClauses,
			fmt.Sprintf("insurance_provider = $%d", argIdx),
			fmt.Sprintf("insurance_policy_number = $%d", argIdx+1),
			fmt.Sprintf("insurance_group_number = $%d", argIdx+2),
		)
		args = append(args, req.InsuranceInfo.Provider, req.InsuranceInfo.PolicyNumber, req.InsuranceInfo.GroupNumber)
		argIdx += 3
	}

	if len(setClauses) == 0 {
		return s.GetByID(ctx, id)
	}

	setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", argIdx))
	args = append(args, time.Now().UTC())
	argIdx++

	args = append(args, id)

	query := fmt.Sprintf(`
		UPDATE patients
		SET %s
		WHERE id = $%d AND deleted_at IS NULL
	`, strings.Join(setClauses, ", "), argIdx)

	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("updating patient: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("checking rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return nil, ErrNotFound
	}

	return s.GetByID(ctx, id)
}

// Delete performs a soft delete on a patient record.
func (s *PostgresPatientStore) Delete(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx, deletePatientQuery, id)
	if err != nil {
		return fmt.Errorf("deleting patient: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

// generateMRN creates a unique medical record number with the format MV-XXXXXXXX.
func generateMRN() string {
	id := uuid.New()
	return fmt.Sprintf("MV-%s", strings.ToUpper(id.String()[:8]))
}
