package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/tfep/tfep-gateway/internal/registry"
)

// registerRegistryRoutes adds registry endpoints to the API mux.
// Called from routes() in server.go.
func (s *Server) registerRegistryRoutes() {
	s.mux.HandleFunc("GET /api/v1/registry/resolve/{name}", s.handleRegistryResolve)
	s.mux.HandleFunc("GET /api/v1/registry/search", s.handleRegistrySearch)
	s.mux.HandleFunc("GET /api/v1/registry/lookup", s.handleRegistryLookup)
	s.mux.HandleFunc("POST /api/v1/registry/register", s.handleRegistryRegister)
	s.mux.HandleFunc("POST /api/v1/registry/transfer", s.handleRegistryTransfer)
	s.mux.HandleFunc("GET /api/v1/registry/transfer/{name}/history", s.handleRegistryTransferHistory)
	s.mux.HandleFunc("PUT /api/v1/registry/metadata/{name}", s.handleRegistryUpdateMetadata)

	// G4: WHOIS endpoint (public, privacy-aware).
	s.mux.HandleFunc("GET /api/v1/registry/whois/{name}", s.handleRegistryWhois)

	// G6: Key recovery endpoints.
	s.mux.HandleFunc("POST /api/v1/registry/recover/initiate", s.handleRecoveryInitiate)
	s.mux.HandleFunc("POST /api/v1/registry/recover/approve", s.handleRecoveryApprove)
	s.mux.HandleFunc("POST /api/v1/registry/recover/cancel", s.handleRecoveryCancel)
	s.mux.HandleFunc("POST /api/v1/registry/guardian", s.handleSetGuardian)

	// F5.10: Public profile pages for .tpt names.
	s.mux.HandleFunc("GET /p/{name}", s.handleProfilePage)
}

func (s *Server) handleRegistryResolve(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	name := r.PathValue("name")
	rec, err := s.deps.Registry.Resolve(r.Context(), name)
	if errors.Is(err, registry.ErrNotFound) {
		jsonErr(w, 404, "name not found")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, rec)
}

func (s *Server) handleRegistrySearch(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	// G2: Rate limit searches.
	if s.deps.RegistryLimiter != nil {
		ip := realIP(r)
		if !s.deps.RegistryLimiter.AllowSearch(ip) {
			jsonErr(w, http.StatusTooManyRequests, "search rate limit exceeded — please slow down")
			return
		}
	}
	q := r.URL.Query().Get("q")
	results, err := s.deps.Registry.Search(r.Context(), q)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if results == nil {
		results = []*registry.DomainRecord{}
	}
	jsonOK(w, results)
}

func (s *Server) handleRegistryLookup(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	did := r.URL.Query().Get("did")
	if did == "" {
		jsonErr(w, 400, "did query parameter required")
		return
	}
	records, err := s.deps.Registry.Lookup(r.Context(), did)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if records == nil {
		records = []*registry.DomainRecord{}
	}
	jsonOK(w, records)
}

func (s *Server) handleRegistryRegister(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	// G2: Rate limit registrations — 5 per hour per IP.
	if s.deps.RegistryLimiter != nil {
		ip := realIP(r)
		if !s.deps.RegistryLimiter.AllowRegister(ip) {
			jsonErr(w, http.StatusTooManyRequests, "registration rate limit exceeded — try again later")
			return
		}
	}
	var req struct {
		Name        string `json:"name"`
		NameType    string `json:"name_type"` // personal | organization | project
		DID         string `json:"did"`
		OwnerPubkey string `json:"owner_pubkey"`
		FeeTx       string `json:"fee_tx"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}

	rec, err := s.deps.Registry.Register(r.Context(), req.Name, req.NameType, req.DID, req.OwnerPubkey, req.FeeTx)
	if errors.Is(err, registry.ErrNameTaken) {
		jsonErr(w, 409, "name already registered")
		return
	}
	if errors.Is(err, registry.ErrNameCap) {
		jsonErr(w, 409, err.Error())
		return
	}
	if errors.Is(err, registry.ErrInvalidName) {
		jsonErr(w, 400, err.Error())
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, rec)
}

func (s *Server) handleRegistryTransfer(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	var req struct {
		Name        string `json:"name"`
		NewDID      string `json:"new_did"`
		NewPubkey   string `json:"new_owner_pubkey"`
		Signature   string `json:"signature"`
		Timestamp   int64  `json:"timestamp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.Timestamp == 0 {
		req.Timestamp = time.Now().Unix()
	}
	err := s.deps.Registry.Transfer(r.Context(), req.Name, req.NewDID, req.NewPubkey, req.Signature, req.Timestamp)
	if errors.Is(err, registry.ErrNotFound) {
		jsonErr(w, 404, "name not found")
		return
	}
	if errors.Is(err, registry.ErrInvalidSignature) {
		jsonErr(w, 403, "invalid transfer signature")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "transferred", "name": req.Name, "new_did": req.NewDID})
}

func (s *Server) handleRegistryTransferHistory(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	name := r.PathValue("name")
	history, err := s.deps.Registry.TransferHistory(r.Context(), name)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if history == nil {
		history = []*registry.Transfer{}
	}
	jsonOK(w, history)
}

func (s *Server) handleRegistryUpdateMetadata(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	name := r.PathValue("name")
	var req struct {
		Metadata  json.RawMessage `json:"metadata"`
		Signature string          `json:"signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	err := s.deps.Registry.UpdateMetadata(r.Context(), name, req.Metadata, req.Signature)
	if errors.Is(err, registry.ErrNotFound) {
		jsonErr(w, 404, "name not found")
		return
	}
	if errors.Is(err, registry.ErrInvalidSignature) {
		jsonErr(w, 403, "invalid signature")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "updated", "name": name})
}

// handleProfilePage serves the public profile page for a .tpt name (F5.10).
func (s *Server) handleProfilePage(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		http.Error(w, "Registry not enabled", http.StatusServiceUnavailable)
		return
	}
	name := r.PathValue("name")
	rec, err := s.deps.Registry.Resolve(r.Context(), name)
	if errors.Is(err, registry.ErrNotFound) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, profileNotFound(html.EscapeString(name)))
		return
	}
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	history, _ := s.deps.Registry.TransferHistory(r.Context(), name)

	metaJSON := ""
	if len(rec.Metadata) > 0 {
		metaJSON = string(rec.Metadata)
	}

	age := "today"
	if days := int(time.Since(rec.RegisteredAt).Hours() / 24); days > 0 {
		age = fmt.Sprintf("%d days ago", days)
	}

	statusLabel, statusColor := "Registered", "#22c55e"
	if rec.Dormant {
		statusLabel, statusColor = "Dormant", "#f59e0b"
	}

	historyRows := ""
	for _, t := range history {
		ts := t.TransferredAt.UTC().Format(time.RFC3339)
		historyRows += fmt.Sprintf(
			`<tr><td>%s</td><td class="mono">%s</td><td class="mono">%s</td></tr>`,
			html.EscapeString(ts),
			html.EscapeString(t.FromDID),
			html.EscapeString(t.ToDID),
		)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, profilePage(
		html.EscapeString(name),
		html.EscapeString(rec.DID),
		html.EscapeString(rec.OwnerPubkey),
		age,
		statusLabel,
		statusColor,
		html.EscapeString(strings.TrimSpace(metaJSON)),
		historyRows,
	))
}

// --- G4: WHOIS endpoint ---

func (s *Server) handleRegistryWhois(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	name := r.PathValue("name")
	rec, err := s.deps.Registry.Resolve(r.Context(), name)
	if errors.Is(err, registry.ErrNotFound) {
		jsonOK(w, map[string]any{"name": name, "registered": false})
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if rec.WhoisPrivate {
		jsonOK(w, map[string]any{
			"name":       rec.Name,
			"registered": true,
			"private":    true,
			"name_type":  rec.NameType,
		})
		return
	}
	jsonOK(w, map[string]any{
		"name":          rec.Name,
		"name_type":     rec.NameType,
		"registered":    true,
		"private":       false,
		"did":           rec.DID,
		"owner_pubkey":  rec.OwnerPubkey,
		"registered_at": rec.RegisteredAt.UTC().Format(time.RFC3339),
		"last_active":   rec.LastActiveAt.UTC().Format(time.RFC3339),
		"dormant":       rec.Dormant,
	})
}

// --- G6: Key recovery endpoints ---

func (s *Server) handleSetGuardian(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	var req struct {
		Name              string `json:"name"`
		GuardianPubkeyHex string `json:"guardian_pubkey"`
		Signature         string `json:"signature"`
		Timestamp         int64  `json:"timestamp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if err := s.deps.Registry.SetGuardianKey(r.Context(), req.Name, req.GuardianPubkeyHex, req.Signature, req.Timestamp); err != nil {
		if errors.Is(err, registry.ErrNotFound) {
			jsonErr(w, 404, "name not found")
			return
		}
		if errors.Is(err, registry.ErrInvalidSignature) {
			jsonErr(w, 403, "invalid signature")
			return
		}
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "guardian set", "name": req.Name})
}

func (s *Server) handleRecoveryInitiate(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	var req struct {
		Name      string `json:"name"`
		NewDID    string `json:"new_did"`
		NewPubkey string `json:"new_pubkey"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	recovery, err := s.deps.Registry.InitiateRecovery(r.Context(), req.Name, req.NewDID, req.NewPubkey)
	if errors.Is(err, registry.ErrNotFound) {
		jsonErr(w, 404, "name not found")
		return
	}
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
	jsonOK(w, recovery)
}

func (s *Server) handleRecoveryApprove(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	var req struct {
		Name        string `json:"name"`
		GuardianSig string `json:"guardian_sig"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if err := s.deps.Registry.ApproveRecovery(r.Context(), req.Name, req.GuardianSig); err != nil {
		if errors.Is(err, registry.ErrNotFound) {
			jsonErr(w, 404, "name not found")
			return
		}
		if errors.Is(err, registry.ErrInvalidSignature) {
			jsonErr(w, 403, "invalid guardian signature")
			return
		}
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "recovered", "name": req.Name})
}

func (s *Server) handleRecoveryCancel(w http.ResponseWriter, r *http.Request) {
	if s.deps.Registry == nil {
		jsonErr(w, 503, "registry not enabled")
		return
	}
	var req struct {
		Name      string `json:"name"`
		Signature string `json:"signature"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if err := s.deps.Registry.CancelRecovery(r.Context(), req.Name, req.Signature, req.Timestamp); err != nil {
		if errors.Is(err, registry.ErrInvalidSignature) {
			jsonErr(w, 403, "invalid signature")
			return
		}
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "cancelled", "name": req.Name})
}

// realIP extracts the client IP, respecting X-Forwarded-For when behind a proxy.
func realIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		return strings.TrimSpace(parts[0])
	}
	host, _, _ := strings.Cut(r.RemoteAddr, ":")
	return host
}

func profileNotFound(name string) string {
	return profileShell("Not found — " + name + ".tpt", `
<div class="card" style="text-align:center;padding:48px 24px;">
  <div style="font-size:48px;margin-bottom:16px;">🔍</div>
  <h2 style="font-size:20px;margin-bottom:8px;">Name not found</h2>
  <p style="color:#6b7280"><strong>`+name+`.tpt</strong> is not registered in this registry.</p>
</div>`)
}

func profilePage(name, did, pubkey, age, statusLabel, statusColor, metaJSON, historyRows string) string {
	histSection := ""
	if historyRows != "" {
		histSection = `<div class="card">
  <h2 class="section-title">Transfer History</h2>
  <table><thead><tr><th>Date</th><th>From DID</th><th>To DID</th></tr></thead>
  <tbody>` + historyRows + `</tbody></table>
</div>`
	}
	metaSection := ""
	if metaJSON != "" {
		metaSection = `<div class="card">
  <h2 class="section-title">Metadata</h2>
  <pre class="mono" style="white-space:pre-wrap;word-break:break-all;color:#d1d5db">` + html.EscapeString(metaJSON) + `</pre>
</div>`
	}

	body := fmt.Sprintf(`
<div class="hero">
  <div class="avatar">%s</div>
  <div>
    <h1 class="name">%s.tpt</h1>
    <span class="pill" style="background:%s22;border:1px solid %s55;color:%s">%s</span>
  </div>
</div>
<div class="card">
  <h2 class="section-title">Identity</h2>
  <div class="row"><span class="label">DID</span><span class="value mono">%s</span></div>
  <div class="row"><span class="label">Public Key</span><span class="value mono">%s…</span></div>
  <div class="row"><span class="label">Registered</span><span class="value">%s</span></div>
</div>
%s
%s`,
		strings.ToUpper(name[:1]),
		name, statusColor, statusColor, statusColor, statusLabel,
		did, pubkey[:min(24, len(pubkey))], age,
		metaSection, histSection,
	)
	return profileShell(name+".tpt — TPT Profile", body)
}

func profileShell(title, body string) string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>` + title + `</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;background:#030712;color:#d1d5db;min-height:100vh}
a{color:#22c55e;text-decoration:none}
.topbar{background:#111827;border-bottom:1px solid #1f2937;padding:12px 24px;display:flex;align-items:center;gap:12px}
.logo{width:28px;height:28px;border-radius:50%;background:#22c55e;display:flex;align-items:center;justify-content:center;font-weight:700;color:#030712;font-size:13px;flex-shrink:0}
.topbar-title{font-weight:600;font-size:14px;color:#f3f4f6}
.topbar-sub{font-size:12px;color:#6b7280}
.container{max-width:720px;margin:0 auto;padding:32px 24px;display:flex;flex-direction:column;gap:20px}
.hero{display:flex;align-items:center;gap:20px;padding:24px;background:#111827;border:1px solid #1f2937;border-radius:16px}
.avatar{width:64px;height:64px;border-radius:50%;background:#166534;display:flex;align-items:center;justify-content:center;font-size:28px;font-weight:700;color:#f0fdf4;flex-shrink:0}
.name{font-size:24px;font-weight:700;color:#f3f4f6;margin-bottom:8px}
.pill{display:inline-block;padding:3px 12px;border-radius:999px;font-size:12px;font-weight:700}
.card{background:#111827;border:1px solid #1f2937;border-radius:12px;padding:20px}
.section-title{font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:.08em;color:#6b7280;margin-bottom:14px}
.row{display:flex;gap:12px;margin-bottom:10px;align-items:flex-start}
.label{color:#6b7280;flex-shrink:0;width:88px;font-size:13px;padding-top:1px}
.value{color:#d1d5db;font-size:13px;word-break:break-all;flex:1}
.mono{font-family:ui-monospace,'Cascadia Code','Fira Code',monospace;font-size:12px}
table{width:100%;border-collapse:collapse;font-size:12px}
th{text-align:left;color:#6b7280;padding:0 0 8px;font-weight:600;border-bottom:1px solid #1f2937}
td{padding:8px 0;color:#d1d5db;border-bottom:1px solid #111827;word-break:break-all}
</style>
</head>
<body>
<div class="topbar">
  <div class="logo">T</div>
  <div>
    <div class="topbar-title">TPT Registry</div>
    <div class="topbar-sub">Trust-First Email Protocol</div>
  </div>
</div>
<div class="container">` + body + `</div>
</body>
</html>`
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
