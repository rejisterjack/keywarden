package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rejisterjack/keywarden/internal/fail"
	"github.com/rejisterjack/keywarden/internal/slug"
)

// Organization is one tenant.
type Organization struct {
	ID        uuid.UUID `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// EnsureDefaultOrg loads the migration-seeded default organization id.
func (s *Store) EnsureDefaultOrg(ctx context.Context) error {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT id FROM organizations WHERE slug = 'default'`).Scan(&id)
	if err != nil {
		return fmt.Errorf("default organization: %w", err)
	}
	s.defaultOrgID = id
	return nil
}

// CreateOrganization inserts a tenant. Used in multi-tenant mode.
func (s *Store) CreateOrganization(ctx context.Context, slugID, name string) (Organization, error) {
	org, _, err := s.createOrganization(ctx, slugID, name, nil)
	return org, err
}

// CreateOrganizationWithToken creates both records atomically for bootstrap.
func (s *Store) CreateOrganizationWithToken(ctx context.Context, slugID, name, label string) (Organization, string, error) {
	return s.createOrganization(ctx, slugID, name, &label)
}

func (s *Store) createOrganization(ctx context.Context, slugID, name string, label *string) (Organization, string, error) {
	if !slug.OK(slugID) {
		return Organization{}, "", fail.New(400, "organization slug must be a lowercase slug")
	}
	if name == "" || len(name) > 200 {
		return Organization{}, "", fail.New(400, "organization name is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Organization{}, "", err
	}
	defer tx.Rollback(ctx)
	var org Organization
	err = tx.QueryRow(ctx, `
		INSERT INTO organizations (id, slug, name) VALUES ($1, $2, $3)
		RETURNING id, slug, name, created_at`, uuid.New(), slugID, name,
	).Scan(&org.ID, &org.Slug, &org.Name, &org.CreatedAt)
	if err != nil {
		return Organization{}, "", mapWrite(err, "organization already exists")
	}
	if err := appendAuditInOrg(ctx, tx, org.ID, "organization.created", map[string]any{"slug": org.Slug}); err != nil {
		return Organization{}, "", err
	}
	var token string
	if label != nil {
		token, err = issueOrgAdminTx(ctx, tx, org.ID, *label)
		if err != nil {
			return Organization{}, "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Organization{}, "", err
	}
	return org, token, nil
}

// GetOrganization loads one tenant by id.
func (s *Store) GetOrganization(ctx context.Context, id uuid.UUID) (Organization, error) {
	var org Organization
	err := s.pool.QueryRow(ctx, `
		SELECT id, slug, name, created_at FROM organizations WHERE id = $1`, id,
	).Scan(&org.ID, &org.Slug, &org.Name, &org.CreatedAt)
	if err != nil {
		return Organization{}, mapRead(err, "organization not found")
	}
	return org, nil
}

// ListOrganizations returns every tenant. Used by the bootstrap operator.
func (s *Store) ListOrganizations(ctx context.Context) ([]Organization, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, slug, name, created_at FROM organizations ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Organization{}
	for rows.Next() {
		var org Organization
		if err := rows.Scan(&org.ID, &org.Slug, &org.Name, &org.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, org)
	}
	return out, rows.Err()
}

// AuthenticateBootstrap reports whether the bearer is the process admin token.
// The bootstrap token can create organizations and issue their first kwa_ tokens
// even when KEYWARDEN_SINGLE_TENANT=0 (where the env token is not an org admin).
func AuthenticateBootstrap(bearer, envToken string) bool {
	bearer = strings.TrimSpace(bearer)
	envToken = strings.TrimSpace(envToken)
	if bearer == "" || envToken == "" {
		return false
	}
	a := sha256.Sum256([]byte(bearer))
	b := sha256.Sum256([]byte(envToken))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// IssueOrgAdminToken returns a plaintext bearer once. The hash is stored.
func (s *Store) IssueOrgAdminToken(ctx context.Context, orgID uuid.UUID, label string) (string, error) {
	if _, err := s.GetOrganization(ctx, orgID); err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	plain, err := issueOrgAdminTx(ctx, tx, orgID, label)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return plain, nil
}

func issueOrgAdminTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, label string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	plain := "kwa_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(plain))
	if label == "" {
		label = "admin"
	}
	if len(label) > 200 {
		return "", fail.New(400, "token label is too long")
	}
	id := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO org_admin_tokens (id, org_id, token_hash, label)
		VALUES ($1, $2, $3, $4)`, id, orgID, sum[:], label)
	if err != nil {
		return "", err
	}
	if err := appendAuditInOrg(ctx, tx, orgID, "admin.issued", map[string]any{"admin_id": id.String()}); err != nil {
		return "", err
	}
	return plain, nil
}

// AuthenticateAdmin resolves an org admin bearer token.
// In single-tenant mode the process KEYWARDEN_ADMIN_TOKEN is also accepted
// and maps to the default organization.
func (s *Store) AuthenticateAdmin(ctx context.Context, bearer, envToken string) (uuid.UUID, error) {
	org, _, err := s.AuthenticateAdminIdentity(ctx, bearer, envToken)
	return org, err
}

// AuthenticateAdminIdentity identifies the issuing credential by its public row ID.
func (s *Store) AuthenticateAdminIdentity(ctx context.Context, bearer, envToken string) (uuid.UUID, string, error) {
	bearer = strings.TrimSpace(bearer)
	if bearer == "" {
		return uuid.Nil, "", fail.New(401, "unauthorized")
	}
	if s.singleTenant && AuthenticateBootstrap(bearer, envToken) {
		return s.defaultOrgID, "process-admin", nil
	}
	sum := sha256.Sum256([]byte(bearer))
	var orgID, id uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT org_id, id FROM org_admin_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL`, sum[:],
	).Scan(&orgID, &id)
	if err != nil {
		return uuid.Nil, "", mapAuthError(err)
	}
	return orgID, "org-admin:" + id.String(), nil
}

// DefaultOrg returns the single-tenant organization id.
func (s *Store) DefaultOrg() uuid.UUID { return s.defaultOrgID }

// SingleTenant reports whether the process uses the env admin token.
func (s *Store) SingleTenant() bool { return s.singleTenant }
