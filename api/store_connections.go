package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

func (s *Store) UpsertConnection(org, pat string) error {
	return s.UpsertProviderConnection(context.Background(), "azure", org, pat)
}

func (s *Store) UpsertProviderConnection(ctx context.Context, provider, org, pat string) error {
	provider = normalizeProvider(provider)
	if s.gdb == nil {
		return fmt.Errorf("gorm db is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	existing, ok, err := s.GetConnection(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if ok {
		oldProvider := normalizeProvider(existing.Provider)
		if org == "" {
			org = existing.Organization
		}
		if pat == "" && oldProvider == provider {
			pat = existing.PATSecret
		}
		oldOrg := strings.TrimSpace(existing.Organization)
		stored, err := s.encryptPAT(pat)
		if err != nil {
			return err
		}
		if err := s.gdb.WithContext(ctx).Model(&DBAzureConnection{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"provider":     provider,
			"organization": org,
			"base_url":     existing.BaseURL,
			"pat_secret":   stored,
			"auth_type":    "pat",
			"status":       "unknown",
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		if oldProvider != provider || oldOrg != strings.TrimSpace(org) {
			return s.ClearSourceCatalog(ctx)
		}
		return nil
	}
	stored, err := s.encryptPAT(pat)
	if err != nil {
		return err
	}
	return s.gdb.WithContext(ctx).Create(&DBAzureConnection{
		Provider:     provider,
		Organization: org,
		AuthType:     "pat",
		PATSecret:    stored,
		Status:       "unknown",
	}).Error
}

func (s *Store) encryptPAT(pat string) (string, error) {
	if pat == "" {
		return "", nil
	}
	if strings.HasPrefix(pat, encMarker) {
		return pat, nil
	}
	if len(s.secretKey) == 0 {
		return pat, nil
	}
	return EncryptString(pat, s.secretKey)
}

func (s *Store) decryptPAT(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encMarker) {
		return stored, nil
	}
	if len(s.secretKey) == 0 {
		return "", fmt.Errorf("connection PAT is encrypted but secret key is unavailable")
	}
	return DecryptString(stored, s.secretKey)
}

// EncryptExistingPATs scans connection rows and encrypts any plaintext PAT
// values, marking the resulting ciphertext with the enc:v1: prefix so
// subsequent calls become no-ops. Safe to call repeatedly on every boot.
func (s *Store) EncryptExistingPATs(ctx context.Context) error {
	if s.gdb == nil {
		return nil
	}
	if len(s.secretKey) == 0 {
		return nil
	}
	var rows []DBAzureConnection
	if err := s.gdb.WithContext(ctx).Find(&rows).Error; err != nil {
		return fmt.Errorf("scan connections for encryption: %w", err)
	}
	for _, row := range rows {
		if row.PATSecret == "" || strings.HasPrefix(row.PATSecret, encMarker) {
			continue
		}
		enc, err := EncryptString(row.PATSecret, s.secretKey)
		if err != nil {
			return err
		}
		if err := s.gdb.WithContext(ctx).Model(&DBAzureConnection{}).Where("id = ?", row.ID).Update("pat_secret", enc).Error; err != nil {
			return err
		}
	}
	return nil
}

// deleteAllowGlobal deletes all rows of the given model within tx using
// AllowGlobalUpdate. The flag is intentionally gated here — do not call from
// request paths; only ClearSourceCatalog (clear-source-catalog tx) uses it.
func deleteAllowGlobal(tx *gorm.DB, item any) error {
	return tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(item).Error
}

func (s *Store) ClearSourceCatalog(ctx context.Context) error {
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, item := range []any{
			&DBQASource{},
			&DBGroupRepositoryBranchAccess{},
			&DBRepositoryBranch{},
			&DBAzureRepository{},
			&DBAzureProject{},
		} {
			if err := deleteAllowGlobal(tx, item); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SetConnectionStatus(ctx context.Context, id int64, status string) error {
	now := time.Now().UTC()
	return s.gdb.WithContext(ctx).Model(&DBAzureConnection{}).Where("id = ?", id).Updates(map[string]any{
		"status":          status,
		"last_checked_at": now,
		"updated_at":      now,
	}).Error
}

func (s *Store) GetConnection(ctx context.Context) (AzureConnection, bool, error) {
	var dbConn DBAzureConnection
	if err := s.gdb.WithContext(ctx).Order("id").First(&dbConn).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return AzureConnection{}, false, nil
		}
		return AzureConnection{}, false, err
	}
	pat, err := s.decryptPAT(dbConn.PATSecret)
	if err != nil {
		return AzureConnection{}, false, err
	}
	c := AzureConnection{
		ID:            dbConn.ID,
		Provider:      normalizeProvider(dbConn.Provider),
		Organization:  dbConn.Organization,
		BaseURL:       dbConn.BaseURL,
		AuthType:      dbConn.AuthType,
		PATSecret:     pat,
		Status:        dbConn.Status,
		CreatedAt:     dbConn.CreatedAt,
		UpdatedAt:     dbConn.UpdatedAt,
		LastCheckedAt: dbConn.LastCheckedAt,
	}
	c.HasPAT = c.PATSecret != ""
	return c, true, nil
}
