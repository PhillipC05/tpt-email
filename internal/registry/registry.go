// Package registry provides lifetime domain name ownership backed by SQLite.
// Names are permanently registered against a DID and Ed25519 public key.
// There are no renewals — ownership is transferred cryptographically.
//
// Name types:
//   - personal:     1 name per DID, owned forever, never expires.
//   - organization: up to 50 per DID, abandoned after 10 years of DNS inactivity.
//   - project:      up to 50 per DID, abandoned after 10 years of DNS inactivity.
package registry

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Name type constants.
const (
	TypePersonal     = "personal"
	TypeOrganization = "organization"
	TypeProject      = "project"
)

// Limits.
const (
	MaxPersonalNames     = 1
	MaxNonPersonalNames  = 50
	AbandonmentYears     = 10
)

// Errors.
var (
	ErrNameTaken        = errors.New("name already registered")
	ErrNotFound         = errors.New("name not found")
	ErrInvalidSignature = errors.New("invalid transfer signature")
	ErrInvalidName      = errors.New("invalid name")
	ErrNameCap          = errors.New("name cap reached for this account type")
	ErrAbandoned        = errors.New("name is abandoned")
)

// DomainRecord is a registered name entry.
type DomainRecord struct {
	Name           string          `json:"name"`
	NameType       string          `json:"name_type"`       // personal | organization | project
	DID            string          `json:"did"`
	OwnerPubkey    string          `json:"owner_pubkey"`
	RegisteredAt   time.Time       `json:"registered_at"`
	LastActiveAt   time.Time       `json:"last_active_at,omitempty"`
	FeeTx          string          `json:"fee_tx,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	WhoisPrivate   bool            `json:"whois_private"`   // true = private (default)
	Dormant        bool            `json:"dormant,omitempty"`
	Abandoned      bool            `json:"abandoned,omitempty"`
	GuardianPubkey string          `json:"guardian_pubkey,omitempty"`
}

// Transfer records a cryptographically verified ownership change.
type Transfer struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	FromDID       string    `json:"from_did"`
	ToDID         string    `json:"to_did"`
	ToOwnerPubkey string    `json:"to_owner_pubkey"`
	TransferredAt time.Time `json:"transferred_at"`
	Signature     string    `json:"signature"`
}

// RecoveryRequest is a pending guardian-approved key recovery.
type RecoveryRequest struct {
	Name        string    `json:"name"`
	NewDID      string    `json:"new_did"`
	NewPubkey   string    `json:"new_pubkey"`
	RequestedAt time.Time `json:"requested_at"`
	GuardianSig string    `json:"guardian_sig,omitempty"`
	ApprovedAt  time.Time `json:"approved_at,omitempty"`
	// ExecuteAfter is RequestedAt + 72h — transfer only runs after this.
	ExecuteAfter time.Time `json:"execute_after"`
}

// Registry manages lifetime domain name registrations.
type Registry struct {
	db          *sql.DB
	dormantDays int
}

// Open opens (or creates) the registry tables in the given SQLite database.
func Open(db *sql.DB, dormantDays int) (*Registry, error) {
	if dormantDays <= 0 {
		dormantDays = 90
	}
	r := &Registry{db: db, dormantDays: dormantDays}
	if err := r.migrate(); err != nil {
		return nil, fmt.Errorf("registry migrate: %w", err)
	}
	return r, nil
}

func (r *Registry) migrate() error {
	_, err := r.db.Exec(`
	CREATE TABLE IF NOT EXISTS registry_domains (
		name             TEXT PRIMARY KEY,
		name_type        TEXT NOT NULL DEFAULT 'personal',
		did              TEXT NOT NULL,
		owner_pubkey     TEXT NOT NULL,
		registered_at    INTEGER NOT NULL,
		last_active_at   INTEGER NOT NULL DEFAULT 0,
		fee_tx           TEXT NOT NULL DEFAULT '',
		metadata         TEXT NOT NULL DEFAULT '{}',
		whois_private    INTEGER NOT NULL DEFAULT 1,
		abandoned        INTEGER NOT NULL DEFAULT 0,
		guardian_pubkey  TEXT NOT NULL DEFAULT '',
		recovery_pending TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_reg_did       ON registry_domains(did);
	CREATE INDEX IF NOT EXISTS idx_reg_type      ON registry_domains(name_type);
	CREATE INDEX IF NOT EXISTS idx_reg_abandoned ON registry_domains(abandoned);

	CREATE TABLE IF NOT EXISTS registry_transfers (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		name            TEXT NOT NULL,
		from_did        TEXT NOT NULL,
		to_did          TEXT NOT NULL,
		to_owner_pubkey TEXT NOT NULL,
		transferred_at  INTEGER NOT NULL,
		signature       TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_reg_xfer_name ON registry_transfers(name);
	`)
	return err
}

// Register permanently registers name under the given DID and public key.
// nameType must be "personal", "organization", or "project".
// feeTx is a payment reference (opaque; empty allowed in dev mode).
func (r *Registry) Register(ctx context.Context, name, nameType, did, ownerPubkeyHex, feeTx string) (*DomainRecord, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	if did == "" {
		return nil, fmt.Errorf("did required")
	}
	if _, err := hex.DecodeString(ownerPubkeyHex); err != nil || len(ownerPubkeyHex) != 64 {
		return nil, fmt.Errorf("owner_pubkey must be 32-byte Ed25519 key in hex")
	}
	if nameType == "" {
		nameType = TypePersonal
	}
	if nameType != TypePersonal && nameType != TypeOrganization && nameType != TypeProject {
		return nil, fmt.Errorf("name_type must be personal, organization, or project")
	}

	// Enforce per-DID name cap.
	if err := r.checkNameCap(ctx, did, nameType); err != nil {
		return nil, err
	}

	now := time.Now().UTC().Unix()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO registry_domains
			(name, name_type, did, owner_pubkey, registered_at, last_active_at, fee_tx, metadata)
		VALUES (?, ?, ?, ?, ?, ?, ?, '{}')`,
		name, nameType, did, ownerPubkeyHex, now, now, feeTx,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrNameTaken
		}
		return nil, fmt.Errorf("insert domain: %w", err)
	}
	return &DomainRecord{
		Name:         name,
		NameType:     nameType,
		DID:          did,
		OwnerPubkey:  ownerPubkeyHex,
		RegisteredAt: time.Unix(now, 0).UTC(),
		LastActiveAt: time.Unix(now, 0).UTC(),
		FeeTx:        feeTx,
		WhoisPrivate: true,
	}, nil
}

// checkNameCap returns ErrNameCap if the DID has reached its limit for the given type.
func (r *Registry) checkNameCap(ctx context.Context, did, nameType string) error {
	limit := MaxNonPersonalNames
	if nameType == TypePersonal {
		limit = MaxPersonalNames
	}
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM registry_domains WHERE did=? AND name_type=? AND abandoned=0`,
		did, nameType,
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("count names: %w", err)
	}
	if count >= limit {
		if nameType == TypePersonal {
			return fmt.Errorf("%w: personal accounts are limited to %d name", ErrNameCap, MaxPersonalNames)
		}
		return fmt.Errorf("%w: %s accounts are limited to %d names", ErrNameCap, nameType, MaxNonPersonalNames)
	}
	return nil
}

// Resolve returns the current registration for name, or ErrNotFound.
// It also records a DNS activity ping (updates last_active_at).
func (r *Registry) Resolve(ctx context.Context, name string) (*DomainRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT name, name_type, did, owner_pubkey, registered_at, last_active_at,
		       fee_tx, metadata, whois_private, abandoned, guardian_pubkey
		FROM registry_domains WHERE name=?`, name)
	rec, err := scanRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if rec.Abandoned {
		return nil, ErrNotFound // treat abandoned names as unregistered
	}

	// Update activity timestamp (fire-and-forget; don't block on error).
	go func() {
		_, _ = r.db.Exec(`UPDATE registry_domains SET last_active_at=? WHERE name=?`,
			time.Now().UTC().Unix(), name)
	}()

	dormantCutoff := time.Now().UTC().AddDate(0, 0, -r.dormantDays)
	rec.Dormant = rec.RegisteredAt.Before(dormantCutoff)
	return rec, nil
}

// Lookup returns all active names owned by the given DID.
func (r *Registry) Lookup(ctx context.Context, did string) ([]*DomainRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT name, name_type, did, owner_pubkey, registered_at, last_active_at,
		       fee_tx, metadata, whois_private, abandoned, guardian_pubkey
		FROM registry_domains WHERE did=? AND abandoned=0 ORDER BY registered_at ASC`, did)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

// Search returns names matching query, limited to 50. Abandoned names are excluded.
func (r *Registry) Search(ctx context.Context, query string) ([]*DomainRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT name, name_type, did, owner_pubkey, registered_at, last_active_at,
		       fee_tx, metadata, whois_private, abandoned, guardian_pubkey
		FROM registry_domains
		WHERE name LIKE ? ESCAPE '\' AND abandoned=0
		ORDER BY name ASC LIMIT 50`,
		"%"+escapeLike(query)+"%",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

// Transfer moves ownership of name from the current owner to newDID/newPubkeyHex.
func (r *Registry) Transfer(ctx context.Context, name, newDID, newPubkeyHex, sig string, ts int64) error {
	if err := validateName(name); err != nil {
		return err
	}
	if newDID == "" {
		return fmt.Errorf("new_did required")
	}
	if _, err := hex.DecodeString(newPubkeyHex); err != nil || len(newPubkeyHex) != 64 {
		return fmt.Errorf("new_owner_pubkey must be 32-byte Ed25519 key in hex")
	}

	rec, err := r.Resolve(ctx, name)
	if err != nil {
		return err
	}

	pubBytes, _ := hex.DecodeString(rec.OwnerPubkey)
	sigBytes, err := hex.DecodeString(sig)
	if err != nil {
		return ErrInvalidSignature
	}
	payload := transferPayload(name, newDID, newPubkeyHex, ts)
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(payload), sigBytes) {
		return ErrInvalidSignature
	}

	// Check target DID cap before transferring.
	if err := r.checkNameCap(ctx, newDID, rec.NameType); err != nil {
		return fmt.Errorf("transfer blocked: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`UPDATE registry_domains SET did=?, owner_pubkey=?, recovery_pending='' WHERE name=?`,
		newDID, newPubkeyHex, name,
	)
	if err != nil {
		return fmt.Errorf("update domain: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO registry_transfers (name, from_did, to_did, to_owner_pubkey, transferred_at, signature)
		VALUES (?, ?, ?, ?, ?, ?)`,
		name, rec.DID, newDID, newPubkeyHex, ts, sig,
	)
	if err != nil {
		return fmt.Errorf("insert transfer: %w", err)
	}
	return tx.Commit()
}

// UpdateMetadata replaces the JSON metadata for a name (owner-signed).
func (r *Registry) UpdateMetadata(ctx context.Context, name string, metadata json.RawMessage, sig string) error {
	rec, err := r.Resolve(ctx, name)
	if err != nil {
		return err
	}
	pubBytes, _ := hex.DecodeString(rec.OwnerPubkey)
	sigBytes, err := hex.DecodeString(sig)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(pubBytes), metadata, sigBytes) {
		return ErrInvalidSignature
	}

	// Extract whois_private from metadata if present.
	var meta map[string]any
	whoisPrivate := 1
	if json.Unmarshal(metadata, &meta) == nil {
		if v, ok := meta["whois_private"].(bool); ok && !v {
			whoisPrivate = 0
		}
	}

	_, err = r.db.ExecContext(ctx,
		`UPDATE registry_domains SET metadata=?, whois_private=? WHERE name=?`,
		string(metadata), whoisPrivate, name,
	)
	return err
}

// SetGuardianKey sets or clears the guardian recovery key for a name (owner-signed).
// payload = "guardian|<name>|<guardianPubkeyHex>|<ts>"
func (r *Registry) SetGuardianKey(ctx context.Context, name, guardianPubkeyHex, sig string, ts int64) error {
	rec, err := r.Resolve(ctx, name)
	if err != nil {
		return err
	}
	if guardianPubkeyHex != "" {
		if _, err := hex.DecodeString(guardianPubkeyHex); err != nil || len(guardianPubkeyHex) != 64 {
			return fmt.Errorf("guardian_pubkey must be 32-byte Ed25519 key in hex")
		}
	}
	payload := fmt.Sprintf("guardian|%s|%s|%d", name, guardianPubkeyHex, ts)
	pubBytes, _ := hex.DecodeString(rec.OwnerPubkey)
	sigBytes, _ := hex.DecodeString(sig)
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(payload), sigBytes) {
		return ErrInvalidSignature
	}
	_, err = r.db.ExecContext(ctx,
		`UPDATE registry_domains SET guardian_pubkey=? WHERE name=?`,
		guardianPubkeyHex, name,
	)
	return err
}

// InitiateRecovery starts the 72-hour guardian recovery process.
func (r *Registry) InitiateRecovery(ctx context.Context, name, newDID, newPubkeyHex string) (*RecoveryRequest, error) {
	rec, err := r.Resolve(ctx, name)
	if err != nil {
		return nil, err
	}
	if rec.GuardianPubkey == "" {
		return nil, fmt.Errorf("no guardian key set for %s", name)
	}
	if _, err := hex.DecodeString(newPubkeyHex); err != nil || len(newPubkeyHex) != 64 {
		return nil, fmt.Errorf("new_pubkey must be 32-byte Ed25519 key in hex")
	}

	now := time.Now().UTC()
	req := RecoveryRequest{
		Name:         name,
		NewDID:       newDID,
		NewPubkey:    newPubkeyHex,
		RequestedAt:  now,
		ExecuteAfter: now.Add(72 * time.Hour),
	}
	reqJSON, _ := json.Marshal(req)
	_, err = r.db.ExecContext(ctx,
		`UPDATE registry_domains SET recovery_pending=? WHERE name=?`,
		string(reqJSON), name,
	)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

// ApproveRecovery completes a pending recovery after the 72-hour window.
// guardianSig is the guardian's Ed25519 signature over "approve|<name>|<newDID>|<newPubkey>".
func (r *Registry) ApproveRecovery(ctx context.Context, name, guardianSig string) error {
	row := r.db.QueryRowContext(ctx,
		`SELECT name, name_type, did, owner_pubkey, registered_at, last_active_at,
		        fee_tx, metadata, whois_private, abandoned, guardian_pubkey
		 FROM registry_domains WHERE name=?`, name)
	rec, err := scanRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if rec.GuardianPubkey == "" {
		return fmt.Errorf("no guardian key set")
	}

	// Load pending recovery.
	var pendingJSON string
	r.db.QueryRowContext(ctx, `SELECT recovery_pending FROM registry_domains WHERE name=?`, name).Scan(&pendingJSON)
	if pendingJSON == "" {
		return fmt.Errorf("no pending recovery for %s", name)
	}
	var req RecoveryRequest
	if err := json.Unmarshal([]byte(pendingJSON), &req); err != nil {
		return fmt.Errorf("corrupt recovery record: %w", err)
	}
	if time.Now().UTC().Before(req.ExecuteAfter) {
		remaining := time.Until(req.ExecuteAfter).Round(time.Minute)
		return fmt.Errorf("recovery window not elapsed: %s remaining", remaining)
	}

	// Verify guardian signature.
	payload := fmt.Sprintf("approve|%s|%s|%s", name, req.NewDID, req.NewPubkey)
	guardianPub, _ := hex.DecodeString(rec.GuardianPubkey)
	sigBytes, _ := hex.DecodeString(guardianSig)
	if !ed25519.Verify(ed25519.PublicKey(guardianPub), []byte(payload), sigBytes) {
		return ErrInvalidSignature
	}

	// Execute transfer.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx,
		`UPDATE registry_domains SET did=?, owner_pubkey=?, recovery_pending='' WHERE name=?`,
		req.NewDID, req.NewPubkey, name,
	)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO registry_transfers (name, from_did, to_did, to_owner_pubkey, transferred_at, signature)
		VALUES (?, ?, ?, ?, ?, ?)`,
		name, rec.DID, req.NewDID, req.NewPubkey, time.Now().UTC().Unix(), "guardian-recovery:"+guardianSig,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// CancelRecovery lets the current owner cancel a pending recovery (proves they still have the key).
// sig is owner's Ed25519 signature over "cancel|<name>|<ts>".
func (r *Registry) CancelRecovery(ctx context.Context, name, sig string, ts int64) error {
	rec, err := r.Resolve(ctx, name)
	if err != nil {
		return err
	}
	payload := fmt.Sprintf("cancel|%s|%d", name, ts)
	pubBytes, _ := hex.DecodeString(rec.OwnerPubkey)
	sigBytes, _ := hex.DecodeString(sig)
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(payload), sigBytes) {
		return ErrInvalidSignature
	}
	_, err = r.db.ExecContext(ctx,
		`UPDATE registry_domains SET recovery_pending='' WHERE name=?`, name)
	return err
}

// TransferHistory returns the transfer log for a name.
func (r *Registry) TransferHistory(ctx context.Context, name string) ([]*Transfer, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, from_did, to_did, to_owner_pubkey, transferred_at, signature
		FROM registry_transfers WHERE name=? ORDER BY transferred_at ASC`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Transfer
	for rows.Next() {
		var t Transfer
		var ts int64
		if err := rows.Scan(&t.ID, &t.Name, &t.FromDID, &t.ToDID, &t.ToOwnerPubkey, &ts, &t.Signature); err != nil {
			return nil, err
		}
		t.TransferredAt = time.Unix(ts, 0).UTC()
		out = append(out, &t)
	}
	return out, rows.Err()
}

// CountActiveByDID returns how many active names a DID owns of a given type.
func (r *Registry) CountActiveByDID(ctx context.Context, did, nameType string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM registry_domains WHERE did=? AND name_type=? AND abandoned=0`,
		did, nameType,
	).Scan(&count)
	return count, err
}

// RunAbandonmentSweep marks non-personal names inactive for AbandonmentYears as abandoned.
// Designed to be called daily by the gateway's background loop.
func (r *Registry) RunAbandonmentSweep(ctx context.Context) (int64, error) {
	cutoff := time.Now().UTC().AddDate(-AbandonmentYears, 0, 0).Unix()
	res, err := r.db.ExecContext(ctx, `
		UPDATE registry_domains
		SET abandoned=1
		WHERE name_type != 'personal'
		  AND abandoned=0
		  AND last_active_at < ?
		  AND last_active_at > 0`,
		cutoff,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		slog.Info("abandonment sweep", "names_abandoned", n)
	}
	return n, nil
}

// ListAbandoned returns all abandoned names (for operator review / reclamation).
func (r *Registry) ListAbandoned(ctx context.Context) ([]*DomainRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT name, name_type, did, owner_pubkey, registered_at, last_active_at,
		       fee_tx, metadata, whois_private, abandoned, guardian_pubkey
		FROM registry_domains WHERE abandoned=1 ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

// ReclaimAbandoned re-opens an abandoned name for fresh registration.
func (r *Registry) ReclaimAbandoned(ctx context.Context, name string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM registry_domains WHERE name=? AND abandoned=1`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("name %s is not abandoned or does not exist", name)
	}
	return nil
}

// TransferPayload returns the canonical string that must be signed for a transfer.
func TransferPayload(name, newDID, newPubkeyHex string, ts int64) string {
	return transferPayload(name, newDID, newPubkeyHex, ts)
}

func transferPayload(name, newDID, newPubkeyHex string, ts int64) string {
	return fmt.Sprintf("%s|%s|%s|%d", name, newDID, newPubkeyHex, ts)
}

// --- helpers ---

func validateName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: name cannot be empty", ErrInvalidName)
	}
	if len(name) > 63 {
		return fmt.Errorf("%w: name too long (max 63 chars)", ErrInvalidName)
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
			return fmt.Errorf("%w: only lowercase letters, digits, and hyphens allowed", ErrInvalidName)
		}
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") {
		return fmt.Errorf("%w: name cannot start or end with a hyphen", ErrInvalidName)
	}
	return nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRecord(row rowScanner) (*DomainRecord, error) {
	var rec DomainRecord
	var regTs, activeTs int64
	var meta string
	var whoisPrivate, abandoned int
	err := row.Scan(
		&rec.Name, &rec.NameType, &rec.DID, &rec.OwnerPubkey,
		&regTs, &activeTs, &rec.FeeTx, &meta,
		&whoisPrivate, &abandoned, &rec.GuardianPubkey,
	)
	if err != nil {
		return nil, err
	}
	rec.RegisteredAt = time.Unix(regTs, 0).UTC()
	if activeTs > 0 {
		rec.LastActiveAt = time.Unix(activeTs, 0).UTC()
	}
	rec.Metadata = json.RawMessage(meta)
	rec.WhoisPrivate = whoisPrivate != 0
	rec.Abandoned = abandoned != 0
	return &rec, nil
}

func scanRecords(rows *sql.Rows) ([]*DomainRecord, error) {
	var out []*DomainRecord
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}
