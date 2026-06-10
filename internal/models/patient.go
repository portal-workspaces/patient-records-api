package models

import (
	"time"

	"github.com/google/uuid"
)

// Address represents a patient's physical address.
type Address struct {
	Street string `json:"street"`
	City   string `json:"city"`
	State  string `json:"state"`
	Zip    string `json:"zip"`
}

// EmergencyContact holds information about a patient's emergency contact.
type EmergencyContact struct {
	Name         string `json:"name"`
	Relationship string `json:"relationship"`
	Phone        string `json:"phone"`
	Email        string `json:"email,omitempty"`
}

// InsuranceInfo holds a patient's insurance details.
type InsuranceInfo struct {
	Provider     string `json:"provider"`
	PolicyNumber string `json:"policy_number"`
	GroupNumber  string `json:"group_number"`
}

// Patient represents a patient record in the MedVault system.
type Patient struct {
	ID               uuid.UUID        `json:"id"`
	FirstName        string           `json:"first_name"`
	LastName         string           `json:"last_name"`
	DateOfBirth      string           `json:"date_of_birth"`
	Gender           string           `json:"gender"`
	SSNHash          string           `json:"ssn_hash,omitempty"`
	MRN              string           `json:"mrn"`
	Email            string           `json:"email"`
	Phone            string           `json:"phone"`
	Address          Address          `json:"address"`
	EmergencyContact EmergencyContact `json:"emergency_contact"`
	InsuranceInfo    InsuranceInfo    `json:"insurance_info"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

// CreatePatientRequest is the payload for creating a new patient.
type CreatePatientRequest struct {
	FirstName        string           `json:"first_name"`
	LastName         string           `json:"last_name"`
	DateOfBirth      string           `json:"date_of_birth"`
	Gender           string           `json:"gender"`
	SSN              string           `json:"ssn,omitempty"`
	Email            string           `json:"email"`
	Phone            string           `json:"phone"`
	Address          Address          `json:"address"`
	EmergencyContact EmergencyContact `json:"emergency_contact"`
	InsuranceInfo    InsuranceInfo    `json:"insurance_info"`
}

// UpdatePatientRequest is the payload for updating an existing patient.
type UpdatePatientRequest struct {
	FirstName        *string           `json:"first_name,omitempty"`
	LastName         *string           `json:"last_name,omitempty"`
	DateOfBirth      *string           `json:"date_of_birth,omitempty"`
	Gender           *string           `json:"gender,omitempty"`
	Email            *string           `json:"email,omitempty"`
	Phone            *string           `json:"phone,omitempty"`
	Address          *Address          `json:"address,omitempty"`
	EmergencyContact *EmergencyContact `json:"emergency_contact,omitempty"`
	InsuranceInfo    *InsuranceInfo    `json:"insurance_info,omitempty"`
}

// PatientListResponse wraps a paginated list of patients.
type PatientListResponse struct {
	Patients   []Patient `json:"patients"`
	Total      int       `json:"total"`
	Limit      int       `json:"limit"`
	Offset     int       `json:"offset"`
}

// ErrorResponse represents an API error.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

// Validate checks that the CreatePatientRequest has all required fields.
func (r *CreatePatientRequest) Validate() []string {
	var errs []string

	if r.FirstName == "" {
		errs = append(errs, "first_name is required")
	}
	if r.LastName == "" {
		errs = append(errs, "last_name is required")
	}
	if r.DateOfBirth == "" {
		errs = append(errs, "date_of_birth is required")
	} else {
		if _, err := time.Parse("2006-01-02", r.DateOfBirth); err != nil {
			errs = append(errs, "date_of_birth must be in YYYY-MM-DD format")
		}
	}
	if r.Gender == "" {
		errs = append(errs, "gender is required")
	} else if r.Gender != "male" && r.Gender != "female" && r.Gender != "other" && r.Gender != "unknown" {
		errs = append(errs, "gender must be one of: male, female, other, unknown")
	}
	if r.Email == "" {
		errs = append(errs, "email is required")
	}
	if r.Phone == "" {
		errs = append(errs, "phone is required")
	}
	if r.EmergencyContact.Name == "" {
		errs = append(errs, "emergency_contact.name is required")
	}
	if r.EmergencyContact.Phone == "" {
		errs = append(errs, "emergency_contact.phone is required")
	}
	if r.InsuranceInfo.Provider == "" {
		errs = append(errs, "insurance_info.provider is required")
	}
	if r.InsuranceInfo.PolicyNumber == "" {
		errs = append(errs, "insurance_info.policy_number is required")
	}

	return errs
}
