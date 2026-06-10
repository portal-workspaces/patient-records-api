# MedVault Patient Records API

Core patient records CRUD service for the MedVault healthcare platform. Provides a FHIR-compliant REST API for managing patient demographic data, insurance information, and emergency contacts with full HIPAA audit logging.

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 15+

### Run Locally

```bash
export DATABASE_URL="postgres://user:pass@localhost:5432/medvault?sslmode=disable"
export JWT_SECRET="your-secret-key"
export PORT=8080

go run .
```

### Docker

```bash
docker build -t medvault-patient-records .
docker run -p 8080:8080 \
  -e DATABASE_URL="postgres://user:pass@db:5432/medvault?sslmode=disable" \
  -e JWT_SECRET="your-secret-key" \
  medvault-patient-records
```

## API Overview

All `/api/v1/patients` endpoints require a valid JWT in the `Authorization: Bearer <token>` header.

| Method | Path                     | Description          | Roles            |
|--------|--------------------------|----------------------|------------------|
| GET    | `/api/v1/patients`       | List patients        | admin, provider  |
| POST   | `/api/v1/patients`       | Create patient       | admin, provider  |
| GET    | `/api/v1/patients/{id}`  | Get patient by ID    | admin, provider, patient (own record) |
| PUT    | `/api/v1/patients/{id}`  | Update patient       | admin, provider  |
| DELETE | `/api/v1/patients/{id}`  | Delete patient       | admin            |
| GET    | `/health`                | Health check         | (unauthenticated)|

### Pagination

The list endpoint supports `limit` and `offset` query parameters. Default limit is 20, maximum is 100. The `X-Total-Count` response header contains the total number of records.

## Environment Variables

| Variable       | Required | Default | Description                          |
|----------------|----------|---------|--------------------------------------|
| `DATABASE_URL` | Yes      | -       | PostgreSQL connection string         |
| `JWT_SECRET`   | Yes      | -       | HMAC signing key for JWT validation  |
| `PORT`         | No       | `8080`  | HTTP server listen port              |

## Testing

```bash
go test ./...
```
