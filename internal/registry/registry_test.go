package registry_test

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/tfep/tfep-gateway/internal/registry"
)

func openTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:?_journal=WAL")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	r, err := registry.Open(db, 90)
	if err != nil {
		t.Fatalf("open registry: %v", err)
	}
	return r
}

func genKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv, hex.EncodeToString(pub)
}

func mustRegister(t *testing.T, r *registry.Registry, name, nameType, did, pubHex string) *registry.DomainRecord {
	t.Helper()
	rec, err := r.Register(context.Background(), name, nameType, did, pubHex, "")
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	return rec
}

// --- Basic register + resolve ---

func TestRegisterAndResolve(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)

	rec := mustRegister(t, r, "alice", registry.TypePersonal, "did:web:alice.tpt", pubHex)
	if rec.Name != "alice" || rec.DID != "did:web:alice.tpt" {
		t.Errorf("unexpected record: %+v", rec)
	}
	if rec.NameType != registry.TypePersonal {
		t.Errorf("wrong name_type: %s", rec.NameType)
	}
	if !rec.WhoisPrivate {
		t.Error("should be private by default")
	}

	got, err := r.Resolve(context.Background(), "alice")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got.DID != "did:web:alice.tpt" {
		t.Errorf("wrong DID: %s", got.DID)
	}
}

func TestRegisterDuplicate(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)
	mustRegister(t, r, "bob", registry.TypePersonal, "did:web:bob.tpt", pubHex)

	_, _, pubHex2 := genKey(t)
	_, err := r.Register(context.Background(), "bob", registry.TypePersonal, "did:web:bob2.tpt", pubHex2, "")
	if err != registry.ErrNameTaken {
		t.Errorf("expected ErrNameTaken, got %v", err)
	}
}

func TestResolveNotFound(t *testing.T) {
	r := openTestRegistry(t)
	_, err := r.Resolve(context.Background(), "nobody")
	if err != registry.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// --- Name validation ---

func TestInvalidNames(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)

	cases := []string{"", "-bad", "bad-", "UPPER", "has space", strings.Repeat("a", 64), "dot.name"}
	for _, name := range cases {
		_, err := r.Register(context.Background(), name, registry.TypePersonal, "did:web:x.tpt", pubHex, "")
		if err == nil {
			t.Errorf("expected error for name %q", name)
		}
	}
}

// --- Name type caps ---

func TestPersonalNameCap(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)
	did := "did:web:alice.tpt"

	mustRegister(t, r, "alice", registry.TypePersonal, did, pubHex)

	// Second personal name for same DID should fail.
	_, _, pubHex2 := genKey(t)
	_, err := r.Register(context.Background(), "alice2", registry.TypePersonal, did, pubHex2, "")
	if err == nil || !strings.Contains(err.Error(), "limited to") {
		t.Errorf("expected cap error, got %v", err)
	}
}

func TestOrgNameCap(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)
	did := "did:web:corp.tpt"

	// Register 50 org names — all should succeed.
	for i := range 50 {
		name := fmt.Sprintf("corp%02d", i)
		mustRegister(t, r, name, registry.TypeOrganization, did, pubHex)
	}

	// 51st should fail.
	_, err := r.Register(context.Background(), "corp50", registry.TypeOrganization, did, pubHex, "")
	if err == nil {
		t.Error("expected cap error for 51st org name")
	}
}

// --- Transfer ---

func TestTransfer(t *testing.T) {
	r := openTestRegistry(t)
	pub1, priv1, pub1Hex := genKey(t)
	_ = pub1
	_, _, pub2Hex := genKey(t)

	mustRegister(t, r, "carol", registry.TypePersonal, "did:web:carol.tpt", pub1Hex)

	ts := time.Now().Unix()
	payload := registry.TransferPayload("carol", "did:web:carol2.tpt", pub2Hex, ts)
	sig := hex.EncodeToString(ed25519.Sign(priv1, []byte(payload)))

	if err := r.Transfer(context.Background(), "carol", "did:web:carol2.tpt", pub2Hex, sig, ts); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	got, _ := r.Resolve(context.Background(), "carol")
	if got.DID != "did:web:carol2.tpt" {
		t.Errorf("DID not updated: %s", got.DID)
	}
}

func TestTransferBadSignature(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pub1Hex := genKey(t)
	_, _, pub2Hex := genKey(t)
	_, priv3, _ := genKey(t)

	mustRegister(t, r, "dave", registry.TypePersonal, "did:web:dave.tpt", pub1Hex)

	ts := time.Now().Unix()
	payload := registry.TransferPayload("dave", "did:web:dave2.tpt", pub2Hex, ts)
	sig := hex.EncodeToString(ed25519.Sign(priv3, []byte(payload)))

	err := r.Transfer(context.Background(), "dave", "did:web:dave2.tpt", pub2Hex, sig, ts)
	if err != registry.ErrInvalidSignature {
		t.Errorf("expected ErrInvalidSignature, got %v", err)
	}
}

// --- Lookup + Search ---

func TestLookup(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)
	did := "did:web:eve.tpt"

	mustRegister(t, r, "eve", registry.TypePersonal, did, pubHex)
	_, _, pub2Hex := genKey(t)
	mustRegister(t, r, "eve-org", registry.TypeOrganization, did, pub2Hex)

	names, err := r.Lookup(context.Background(), did)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Errorf("expected 2 names, got %d", len(names))
	}
}

func TestSearch(t *testing.T) {
	r := openTestRegistry(t)
	_, _, pubHex := genKey(t)

	mustRegister(t, r, "frank", registry.TypePersonal, "did:web:frank.tpt", pubHex)
	_, _, p2 := genKey(t)
	mustRegister(t, r, "franklyn", registry.TypeOrganization, "did:web:franklyn.tpt", p2)
	_, _, p3 := genKey(t)
	mustRegister(t, r, "grace", registry.TypePersonal, "did:web:grace.tpt", p3)

	results, err := r.Search(context.Background(), "frank")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}
}

// --- Abandonment ---

func TestAbandonmentSweep(t *testing.T) {
	db, err := sql.Open("sqlite", "file::abandon-sweep:?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r2, err := registry.Open(db, 90)
	if err != nil {
		t.Fatalf("open registry: %v", err)
	}

	_, _, pubHex := genKey(t)
	mustRegister(t, r2, "oldcorp", registry.TypeOrganization, "did:web:oldcorp.tpt", pubHex)

	// Manually backdate last_active_at to 11 years ago.
	pastTs := time.Now().AddDate(-11, 0, 0).Unix()
	db.Exec(`UPDATE registry_domains SET last_active_at=? WHERE name='oldcorp'`, pastTs)

	n, err := r2.RunAbandonmentSweep(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 abandoned, got %d", n)
	}

	// Name should now resolve as not found.
	_, err = r2.Resolve(context.Background(), "oldcorp")
	if err != registry.ErrNotFound {
		t.Errorf("expected ErrNotFound after abandonment, got %v", err)
	}
}

func TestPersonalNotAbandoned(t *testing.T) {
	db, err := sql.Open("sqlite", "file::personal-abandon:?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r2, err := registry.Open(db, 90)
	if err != nil {
		t.Fatalf("open registry: %v", err)
	}

	_, _, pubHex := genKey(t)
	mustRegister(t, r2, "alice", registry.TypePersonal, "did:web:alice.tpt", pubHex)

	// Backdate personal name — should NOT be abandoned.
	pastTs := time.Now().AddDate(-15, 0, 0).Unix()
	db.Exec(`UPDATE registry_domains SET last_active_at=? WHERE name='alice'`, pastTs)

	n, _ := r2.RunAbandonmentSweep(context.Background())
	if n != 0 {
		t.Errorf("personal names must not be abandoned, got %d", n)
	}
}

// --- Transfer history ---

func TestTransferHistory(t *testing.T) {
	r := openTestRegistry(t)
	_, priv1, pub1Hex := genKey(t)
	_, _, pub2Hex := genKey(t)

	mustRegister(t, r, "hank", registry.TypePersonal, "did:web:hank.tpt", pub1Hex)

	ts := time.Now().Unix()
	payload := registry.TransferPayload("hank", "did:web:hank2.tpt", pub2Hex, ts)
	sig := hex.EncodeToString(ed25519.Sign(priv1, []byte(payload)))
	r.Transfer(context.Background(), "hank", "did:web:hank2.tpt", pub2Hex, sig, ts)

	history, err := r.TransferHistory(context.Background(), "hank")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ToDID != "did:web:hank2.tpt" {
		t.Errorf("unexpected history: %+v", history)
	}
}
