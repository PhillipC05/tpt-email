// Package identity resolves TFEP sender identities via DNS TXT records and
// DID:web documents.
package identity

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Capability describes what a domain has published in its _tfep TXT record.
type Capability struct {
	Version       string
	DID           string
	Policy        string
	PowDifficulty int
	Caps          []string // advertised feature tags, e.g. ["v1","enc","pow"]

	// Resolved from the DID document.
	Ed25519PublicKey []byte
	X25519PublicKey  []byte

	DNSSECValidated bool

	resolvedAt time.Time
	ttl        time.Duration
}

// Expired returns true if the cached capability should be re-fetched.
func (c *Capability) Expired() bool {
	return time.Since(c.resolvedAt) > c.ttl
}

// Resolver resolves and caches TFEP capabilities.
type Resolver struct {
	mu            sync.Mutex
	cache         map[string]*Capability
	dnsClient     *dns.Client
	httpClient    *http.Client
	RequireDNSSEC bool
}

// NewResolver returns a Resolver ready to use.
func NewResolver() *Resolver {
	return &Resolver{
		cache:      make(map[string]*Capability),
		dnsClient:  &dns.Client{Timeout: 5 * time.Second},
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// LookupCapabilityCached returns the cached capability for a domain if it
// exists and has not expired. Returns nil, nil if not cached.
func (r *Resolver) LookupCapabilityCached(domain string) (*Capability, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cache[domain]
	if !ok || c.Expired() {
		return nil, nil
	}
	return c, nil
}

// LookupCapability returns the TFEP capability for the given domain, hitting
// DNS and the DID document when the cache is cold or stale.
func (r *Resolver) LookupCapability(ctx context.Context, domain string) (*Capability, error) {
	r.mu.Lock()
	if c, ok := r.cache[domain]; ok && !c.Expired() {
		r.mu.Unlock()
		return c, nil
	}
	r.mu.Unlock()

	cap, err := r.resolve(ctx, domain)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	r.cache[domain] = cap
	r.mu.Unlock()
	return cap, nil
}

func (r *Resolver) resolve(ctx context.Context, domain string) (*Capability, error) {
	txtName := "_tfep." + domain + "."
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(txtName), dns.TypeTXT)
	// Request DNSSEC validation.
	msg.SetEdns0(4096, true)

	in, _, err := r.dnsClient.ExchangeContext(ctx, msg, "8.8.8.8:53")
	if err != nil {
		return nil, fmt.Errorf("dns lookup %s: %w", txtName, err)
	}

	cap, ttl, dnssecOK, err := parseTXTRecords(in)
	if err != nil {
		return nil, err
	}

	// A5: DNSSEC validation.
	cap.DNSSECValidated = dnssecOK
	if r.RequireDNSSEC && !dnssecOK {
		return nil, fmt.Errorf("DNSSEC validation required but AD bit not set for %s", domain)
	}
	if !dnssecOK {
		slog.Warn("DNSSEC not validated for TFEP record", "domain", domain)
	}

	if err := r.resolveDID(ctx, cap); err != nil {
		return nil, fmt.Errorf("resolve DID %s: %w", cap.DID, err)
	}

	cap.resolvedAt = time.Now()
	cap.ttl = ttl
	return cap, nil
}

// parseTXTRecords scans DNS answers for the TFEP TXT record.
// Format: v=TFEP1; did=did:web:example.com; policy=bridge; pow=16; caps=v1,enc,pow
func parseTXTRecords(in *dns.Msg) (*Capability, time.Duration, bool, error) {
	dnssecOK := in.AuthenticatedData
	var ttl time.Duration

	for _, rr := range in.Answer {
		txt, ok := rr.(*dns.TXT)
		if !ok {
			continue
		}
		joined := strings.Join(txt.Txt, "")
		if !strings.HasPrefix(joined, "v=TFEP") {
			continue
		}
		cap := &Capability{}
		for _, field := range strings.Split(joined, ";") {
			field = strings.TrimSpace(field)
			kv := strings.SplitN(field, "=", 2)
			if len(kv) != 2 {
				continue
			}
			k, v := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
			switch k {
			case "v":
				cap.Version = v
			case "did":
				cap.DID = v
			case "policy":
				cap.Policy = v
			case "pow":
				fmt.Sscanf(v, "%d", &cap.PowDifficulty)
			case "caps":
				cap.Caps = strings.Split(v, ",")
			}
		}
		if cap.DID == "" {
			return nil, 0, dnssecOK, fmt.Errorf("TFEP TXT record missing did= field")
		}
		ttl = time.Duration(txt.Hdr.Ttl) * time.Second
		if ttl < 60*time.Second {
			ttl = 60 * time.Second
		}
		return cap, ttl, dnssecOK, nil
	}
	return nil, 0, dnssecOK, fmt.Errorf("no TFEP TXT record found")
}

// DIDDocument is a minimal subset of a W3C DID document.
type DIDDocument struct {
	ID                 string               `json:"id"`
	VerificationMethod []VerificationMethod `json:"verificationMethod"`
}

// VerificationMethod holds a key entry in a DID document.
type VerificationMethod struct {
	ID                string            `json:"id"`
	Type              string            `json:"type"`
	Revoked           bool              `json:"revoked,omitempty"`
	NotBefore         *time.Time        `json:"notBefore,omitempty"`
	PublicKeyMultibase string           `json:"publicKeyMultibase,omitempty"`
	PublicKeyJwk      map[string]string `json:"publicKeyJwk,omitempty"`
}

func (r *Resolver) resolveDID(ctx context.Context, cap *Capability) error {
	if !strings.HasPrefix(cap.DID, "did:web:") {
		return fmt.Errorf("unsupported DID method in %q (only did:web supported)", cap.DID)
	}
	domain := strings.TrimPrefix(cap.DID, "did:web:")
	url := "https://" + domain + "/.well-known/did.json"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch DID document: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("DID document returned HTTP %d", resp.StatusCode)
	}

	var doc DIDDocument
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return fmt.Errorf("decode DID document: %w", err)
	}

	now := time.Now()
	for _, vm := range doc.VerificationMethod {
		// C1: skip revoked keys and keys not yet active.
		if vm.Revoked {
			continue
		}
		if vm.NotBefore != nil && now.Before(*vm.NotBefore) {
			continue
		}
		switch vm.Type {
		case "Ed25519VerificationKey2020", "JsonWebKey2020":
			key, err := extractPublicKey(vm)
			if err == nil && cap.Ed25519PublicKey == nil {
				cap.Ed25519PublicKey = key
			}
		case "X25519KeyAgreementKey2020":
			key, err := extractPublicKey(vm)
			if err == nil && cap.X25519PublicKey == nil {
				cap.X25519PublicKey = key
			}
		}
	}
	return nil
}

// extractPublicKey decodes a public key from a VerificationMethod.
func extractPublicKey(vm VerificationMethod) ([]byte, error) {
	if vm.PublicKeyMultibase != "" {
		raw := vm.PublicKeyMultibase
		if len(raw) > 1 {
			raw = raw[1:]
		}
		return base64.RawURLEncoding.DecodeString(raw)
	}
	if x, ok := vm.PublicKeyJwk["x"]; ok {
		return base64.RawURLEncoding.DecodeString(x)
	}
	return nil, fmt.Errorf("no supported key encoding in verification method %s", vm.ID)
}

// Ed25519PublicKeyFromCapability returns the Ed25519 public key from a capability.
func Ed25519PublicKeyFromCapability(cap *Capability) (ed25519.PublicKey, error) {
	if len(cap.Ed25519PublicKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("capability has no valid Ed25519 public key")
	}
	return ed25519.PublicKey(cap.Ed25519PublicKey), nil
}
