// Package store provides SQLite-backed persistence for TFEP messages, permits,
// reputation tokens, and contacts.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps a SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at the given path and runs
// migrations.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_journal=WAL&_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error { return s.db.Close() }

// DB returns the underlying *sql.DB so other packages can share the connection.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
	CREATE TABLE IF NOT EXISTS messages (
		id                  TEXT PRIMARY KEY,
		thread_id           TEXT NOT NULL,
		message_type        TEXT NOT NULL,
		tier                TEXT NOT NULL,
		sender_did          TEXT NOT NULL,
		sender_domain       TEXT NOT NULL,
		recipient_did       TEXT NOT NULL,
		subject             TEXT NOT NULL,
		raw_mime            BLOB,
		tfep_envelope       TEXT,
		spoof_warning       INTEGER NOT NULL DEFAULT 0,
		received_at         DATETIME NOT NULL,
		document_meta       TEXT,
		receipt_message_id  TEXT,
		direction           TEXT NOT NULL DEFAULT 'inbound'
	);
	CREATE INDEX IF NOT EXISTS idx_messages_thread    ON messages(thread_id);
	CREATE INDEX IF NOT EXISTS idx_messages_tier      ON messages(tier);
	CREATE INDEX IF NOT EXISTS idx_messages_type      ON messages(message_type);
	CREATE INDEX IF NOT EXISTS idx_messages_direction ON messages(direction);

	CREATE TABLE IF NOT EXISTS permits (
		id          TEXT PRIMARY KEY,
		issuer_did  TEXT NOT NULL,
		grantee_did TEXT NOT NULL,
		token       TEXT NOT NULL,
		issued_at   DATETIME NOT NULL,
		expires_at  DATETIME NOT NULL
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_permits_pair ON permits(issuer_did, grantee_did);

	CREATE TABLE IF NOT EXISTS reputation_tokens (
		id             TEXT PRIMARY KEY,
		sender_did     TEXT NOT NULL,
		recipient_addr TEXT NOT NULL,
		token          TEXT NOT NULL,
		issued_at      DATETIME NOT NULL,
		expires_at     DATETIME NOT NULL
	);

	CREATE TABLE IF NOT EXISTS contacts (
		id           TEXT PRIMARY KEY,
		did          TEXT NOT NULL UNIQUE,
		display_name TEXT NOT NULL DEFAULT '',
		notes        TEXT NOT NULL DEFAULT '',
		added_at     DATETIME NOT NULL
	);
	`)
	if err != nil {
		return err
	}
	// Add columns introduced in later versions — silently skip if they already exist.
	for _, col := range []string{
		`ALTER TABLE messages ADD COLUMN document_meta TEXT`,
		`ALTER TABLE messages ADD COLUMN receipt_message_id TEXT`,
		`ALTER TABLE messages ADD COLUMN direction TEXT NOT NULL DEFAULT 'inbound'`,
	} {
		s.db.Exec(col) // ignore "duplicate column" errors
	}
	return nil
}

// --- Messages ---

// Message is a stored inbound or outbound message.
type Message struct {
	ID                string    `json:"id"`
	ThreadID          string    `json:"thread_id"`
	MessageType       string    `json:"message_type"`
	Tier              string    `json:"tier"`
	SenderDID         string    `json:"sender_did"`
	SenderDomain      string    `json:"sender_domain"`
	RecipientDID      string    `json:"recipient_did"`
	Subject           string    `json:"subject"`
	RawMIME           []byte    `json:"-"`
	TFEPEnvelope      string    `json:"tfep_envelope,omitempty"`
	SpoofWarning      bool      `json:"spoof_warning"`
	ReceivedAt        time.Time `json:"received_at"`
	DocumentMeta      string    `json:"document_meta,omitempty"`      // JSON metadata for document verticals
	ReceiptMessageID  string    `json:"receipt_message_id,omitempty"` // links receipt back to original notice
	Direction         string    `json:"direction"`                    // "inbound" | "outbound"
}

// InsertMessage stores an inbound or outbound message.
func (s *Store) InsertMessage(ctx context.Context, m Message) error {
	if m.Direction == "" {
		m.Direction = "inbound"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages
			(id, thread_id, message_type, tier, sender_did, sender_domain,
			 recipient_did, subject, raw_mime, tfep_envelope, spoof_warning, received_at,
			 document_meta, receipt_message_id, direction)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.ThreadID, m.MessageType, m.Tier, m.SenderDID, m.SenderDomain,
		m.RecipientDID, m.Subject, m.RawMIME, m.TFEPEnvelope,
		boolToInt(m.SpoofWarning), m.ReceivedAt.UTC(),
		nullStr(m.DocumentMeta), nullStr(m.ReceiptMessageID), m.Direction,
	)
	return err
}

// SetReceiptID links a delivery receipt message to the original notice.
func (s *Store) SetReceiptID(ctx context.Context, noticeID, receiptMsgID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE messages SET receipt_message_id=? WHERE id=?`, receiptMsgID, noticeID)
	return err
}

// ListDocuments returns messages that are document types (invoice, purchase_order, contract),
// filtered by optional direction ("inbound"|"outbound") and message type.
func (s *Store) ListDocuments(ctx context.Context, direction, msgType string) ([]*Message, error) {
	docTypes := []interface{}{"invoice", "purchase_order", "contract"}
	q := `SELECT id,thread_id,message_type,tier,sender_did,sender_domain,
	             recipient_did,subject,raw_mime,tfep_envelope,spoof_warning,received_at,
	             COALESCE(document_meta,''), COALESCE(receipt_message_id,''), COALESCE(direction,'inbound')
	      FROM messages
	      WHERE message_type IN (?,?,?)`
	args := docTypes
	if direction != "" {
		q += " AND direction=?"
		args = append(args, direction)
	}
	if msgType != "" {
		q += " AND message_type=?"
		args = append(args, msgType)
	}
	q += " ORDER BY received_at DESC"
	return s.queryMessages(ctx, q, args...)
}

// ListNotices returns legal_notice messages, optionally filtered by direction.
func (s *Store) ListNotices(ctx context.Context, direction string) ([]*Message, error) {
	q := `SELECT id,thread_id,message_type,tier,sender_did,sender_domain,
	             recipient_did,subject,raw_mime,tfep_envelope,spoof_warning,received_at,
	             COALESCE(document_meta,''), COALESCE(receipt_message_id,''), COALESCE(direction,'inbound')
	      FROM messages WHERE message_type='legal_notice'`
	var args []interface{}
	if direction != "" {
		q += " AND direction=?"
		args = append(args, direction)
	}
	q += " ORDER BY received_at DESC"
	return s.queryMessages(ctx, q, args...)
}

// ListWebhooks returns webhook messages, optionally filtered by direction.
func (s *Store) ListWebhooks(ctx context.Context, direction string) ([]*Message, error) {
	q := `SELECT id,thread_id,message_type,tier,sender_did,sender_domain,
	             recipient_did,subject,raw_mime,tfep_envelope,spoof_warning,received_at,
	             COALESCE(document_meta,''), COALESCE(receipt_message_id,''), COALESCE(direction,'inbound')
	      FROM messages WHERE message_type='webhook'`
	var args []interface{}
	if direction != "" {
		q += " AND direction=?"
		args = append(args, direction)
	}
	q += " ORDER BY received_at DESC"
	return s.queryMessages(ctx, q, args...)
}

func (s *Store) queryMessages(ctx context.Context, q string, args ...interface{}) ([]*Message, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []*Message
	for rows.Next() {
		m, err := scanMessageFull(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// GetMessage returns a single message by ID.
func (s *Store) GetMessage(ctx context.Context, id string) (*Message, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id,thread_id,message_type,tier,sender_did,sender_domain,
		        recipient_did,subject,raw_mime,tfep_envelope,spoof_warning,received_at,
		        COALESCE(document_meta,''), COALESCE(receipt_message_id,''), COALESCE(direction,'inbound')
		 FROM messages WHERE id=?`, id)
	return scanMessageFull(row)
}

// ListMessages returns messages filtered by optional tier, type, and thread.
func (s *Store) ListMessages(ctx context.Context, tier, msgType, threadID string) ([]*Message, error) {
	q := `SELECT id,thread_id,message_type,tier,sender_did,sender_domain,
	             recipient_did,subject,raw_mime,tfep_envelope,spoof_warning,received_at,
	             COALESCE(document_meta,''), COALESCE(receipt_message_id,''), COALESCE(direction,'inbound')
	      FROM messages WHERE 1=1`
	var args []interface{}
	if tier != "" {
		q += " AND tier=?"
		args = append(args, tier)
	}
	if msgType != "" {
		q += " AND message_type=?"
		args = append(args, msgType)
	}
	if threadID != "" {
		q += " AND thread_id=?"
		args = append(args, threadID)
	}
	q += " ORDER BY received_at ASC"
	return s.queryMessages(ctx, q, args...)
}

// UpdateMessageTier changes the tier of a stored message.
func (s *Store) UpdateMessageTier(ctx context.Context, id, tier string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET tier=? WHERE id=?`, tier, id)
	return err
}

// DeleteMessage removes a message by ID.
func (s *Store) DeleteMessage(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE id=?`, id)
	return err
}

// DeleteMessagesBefore removes messages in the given tier older than cutoff (retention cleanup).
func (s *Store) DeleteMessagesBefore(ctx context.Context, tier string, cutoff time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM messages WHERE tier=? AND received_at < ?`, tier, cutoff.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- Permits ---

// Permit is a stored send-permit record.
type Permit struct {
	ID         string    `json:"id"`
	IssuerDID  string    `json:"issuer_did"`
	GranteeDID string    `json:"grantee_did"`
	Token      string    `json:"token,omitempty"`
	IssuedAt   time.Time `json:"issued_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// UpsertPermit stores or replaces a permit for the issuer/grantee pair.
func (s *Store) UpsertPermit(ctx context.Context, p Permit) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO permits
			(id, issuer_did, grantee_did, token, issued_at, expires_at)
		VALUES (?,?,?,?,?,?)`,
		p.ID, p.IssuerDID, p.GranteeDID, p.Token, p.IssuedAt.UTC(), p.ExpiresAt.UTC(),
	)
	return err
}

// GetPermit returns the active permit for an issuer/grantee pair.
func (s *Store) GetPermit(ctx context.Context, issuerDID, granteeDID string) (*Permit, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id,issuer_did,grantee_did,token,issued_at,expires_at
		FROM permits
		WHERE issuer_did=? AND grantee_did=? AND expires_at > ?`,
		issuerDID, granteeDID, time.Now().UTC(),
	)
	var p Permit
	err := row.Scan(&p.ID, &p.IssuerDID, &p.GranteeDID, &p.Token, &p.IssuedAt, &p.ExpiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListPermits returns all non-expired permits.
func (s *Store) ListPermits(ctx context.Context) ([]*Permit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,issuer_did,grantee_did,token,issued_at,expires_at
		FROM permits WHERE expires_at > ?
		ORDER BY issued_at DESC`, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var permits []*Permit
	for rows.Next() {
		var p Permit
		if err := rows.Scan(&p.ID, &p.IssuerDID, &p.GranteeDID, &p.Token, &p.IssuedAt, &p.ExpiresAt); err != nil {
			return nil, err
		}
		permits = append(permits, &p)
	}
	return permits, rows.Err()
}

// DeletePermit removes a permit by ID.
func (s *Store) DeletePermit(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM permits WHERE id=?`, id)
	return err
}

// --- Reputation tokens ---

// ReputationToken is a stored legacy SMTP bootstrap token.
type ReputationToken struct {
	ID            string
	SenderDID     string
	RecipientAddr string
	Token         string
	IssuedAt      time.Time
	ExpiresAt     time.Time
}

// InsertReputationToken stores a new reputation token.
func (s *Store) InsertReputationToken(ctx context.Context, rt ReputationToken) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO reputation_tokens
			(id, sender_did, recipient_addr, token, issued_at, expires_at)
		VALUES (?,?,?,?,?,?)`,
		rt.ID, rt.SenderDID, rt.RecipientAddr, rt.Token, rt.IssuedAt.UTC(), rt.ExpiresAt.UTC(),
	)
	return err
}

// --- Contacts ---

// Contact is a stored address book entry.
type Contact struct {
	ID          string    `json:"id"`
	DID         string    `json:"did"`
	DisplayName string    `json:"display_name"`
	Notes       string    `json:"notes,omitempty"`
	AddedAt     time.Time `json:"added_at"`
}

// InsertContact adds a contact.
func (s *Store) InsertContact(ctx context.Context, c Contact) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO contacts (id, did, display_name, notes, added_at)
		VALUES (?,?,?,?,?)`,
		c.ID, c.DID, c.DisplayName, c.Notes, c.AddedAt.UTC(),
	)
	return err
}

// ListContacts returns all contacts.
func (s *Store) ListContacts(ctx context.Context) ([]*Contact, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id,did,display_name,notes,added_at FROM contacts ORDER BY display_name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var contacts []*Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.DID, &c.DisplayName, &c.Notes, &c.AddedAt); err != nil {
			return nil, err
		}
		contacts = append(contacts, &c)
	}
	return contacts, rows.Err()
}

// DeleteContact removes a contact by ID.
func (s *Store) DeleteContact(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM contacts WHERE id=?`, id)
	return err
}

// --- Stats ---

// Stats holds queue summary counts for the API and metrics.
type Stats struct {
	ByTier  map[string]int `json:"by_tier"`
	Total   int            `json:"total"`
	Domain  string         `json:"domain,omitempty"`
}

// GetStats returns queue depth by tier.
func (s *Store) GetStats(ctx context.Context) (*Stats, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT tier, COUNT(*) FROM messages GROUP BY tier`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats := &Stats{ByTier: make(map[string]int)}
	for rows.Next() {
		var tier string
		var count int
		if err := rows.Scan(&tier, &count); err != nil {
			return nil, err
		}
		stats.ByTier[tier] = count
		stats.Total += count
	}
	return stats, rows.Err()
}

// --- helpers ---

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanMessageFull(s scanner) (*Message, error) {
	var m Message
	var spoof int
	err := s.Scan(
		&m.ID, &m.ThreadID, &m.MessageType, &m.Tier, &m.SenderDID, &m.SenderDomain,
		&m.RecipientDID, &m.Subject, &m.RawMIME, &m.TFEPEnvelope, &spoof, &m.ReceivedAt,
		&m.DocumentMeta, &m.ReceiptMessageID, &m.Direction,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.SpoofWarning = spoof != 0
	return &m, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
