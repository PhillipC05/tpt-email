// Package dnsbridge provides a lightweight DNS resolver that serves registry
// names as synthetic DNS records and proxies all other queries upstream.
package dnsbridge

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"
	"github.com/tfep/tfep-gateway/internal/registry"
)

// Config holds DNS bridge configuration.
type Config struct {
	ListenAddr  string // e.g. ":5353" or ":53"
	Upstream    string // e.g. "1.1.1.1:53"
	TLD         string // e.g. "tpt"
	GatewayIP   string // IPv4 returned for A records of registered names
	GatewayIPv6 string // IPv6 returned for AAAA records (F3.8)
	// NSHostname is the authoritative nameserver hostname for SOA/NS records.
	// Defaults to "ns1.<TLD>." — override when running a public resolver.
	NSHostname string
	// SOAEmail is the zone admin email (@ replaced with .) for the SOA record.
	SOAEmail string
	// DoTAddr is the listen address for DNS-over-TLS (F3.9), e.g. ":853".
	// Leave empty to disable DoT.
	DoTAddr   string
	TLSConfig *tls.Config
}

// Resolver is the DNS bridge server.
type Resolver struct {
	cfg       Config
	reg       *registry.Registry
	upstream  *dns.Client
	server    *dns.Server
	dotServer *dns.Server
	serial    uint32
}

// New creates a Resolver but does not start it.
func New(cfg Config, reg *registry.Registry) *Resolver {
	if cfg.TLD == "" {
		cfg.TLD = "tpt"
	}
	if cfg.Upstream == "" {
		cfg.Upstream = "1.1.1.1:53"
	}
	if cfg.NSHostname == "" {
		cfg.NSHostname = "ns1." + cfg.TLD + "."
	}
	if cfg.SOAEmail == "" {
		cfg.SOAEmail = "hostmaster." + cfg.TLD + "."
	}
	// Serial = YYYYMMDD00 style, using build time approximation.
	serial := uint32(2026053100)
	return &Resolver{
		cfg:      cfg,
		reg:      reg,
		upstream: &dns.Client{Timeout: 5 * time.Second},
		serial:   serial,
	}
}

// ListenAndServe starts the UDP DNS server (and DoT if configured) and blocks
// until an error occurs.
func (r *Resolver) ListenAndServe() error {
	mux := dns.NewServeMux()
	mux.HandleFunc(".", r.handle)

	r.server = &dns.Server{
		Addr:    r.cfg.ListenAddr,
		Net:     "udp",
		Handler: mux,
	}
	slog.Info("DNS bridge listening",
		"addr", r.cfg.ListenAddr,
		"tld", r.cfg.TLD,
		"upstream", r.cfg.Upstream,
		"ns", r.cfg.NSHostname,
	)

	// F3.9: DNS-over-TLS (DoT) server.
	if r.cfg.DoTAddr != "" && r.cfg.TLSConfig != nil {
		r.dotServer = &dns.Server{
			Addr:      r.cfg.DoTAddr,
			Net:       "tcp-tls",
			TLSConfig: r.cfg.TLSConfig,
			Handler:   mux,
		}
		slog.Info("DNS-over-TLS (DoT) listening", "addr", r.cfg.DoTAddr)
		go func() {
			if err := r.dotServer.ListenAndServe(); err != nil {
				slog.Warn("DoT server stopped", "err", err)
			}
		}()
	}

	return r.server.ListenAndServe()
}

// Shutdown gracefully stops the DNS servers.
func (r *Resolver) Shutdown() error {
	if r.dotServer != nil {
		_ = r.dotServer.Shutdown()
	}
	if r.server != nil {
		return r.server.Shutdown()
	}
	return nil
}

func (r *Resolver) handle(w dns.ResponseWriter, req *dns.Msg) {
	if len(req.Question) == 0 {
		dns.HandleFailed(w, req)
		return
	}
	q := req.Question[0]
	name := strings.TrimSuffix(q.Name, ".")

	if r.isOurTLD(name) {
		r.handleRegistry(w, req, name, q)
		return
	}
	r.proxy(w, req)
}

func (r *Resolver) isOurTLD(name string) bool {
	tld := "." + r.cfg.TLD
	return strings.HasSuffix(name, tld) || name == r.cfg.TLD
}

func (r *Resolver) baseName(fqdn string) string {
	suffix := "." + r.cfg.TLD
	return strings.TrimSuffix(fqdn, suffix)
}

func (r *Resolver) zoneFQDN() string {
	return dns.Fqdn(r.cfg.TLD)
}

func (r *Resolver) soa() *dns.SOA {
	return &dns.SOA{
		Hdr:     dns.RR_Header{Name: r.zoneFQDN(), Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 3600},
		Ns:      r.cfg.NSHostname,
		Mbox:    r.cfg.SOAEmail,
		Serial:  r.serial,
		Refresh: 3600,
		Retry:   900,
		Expire:  604800,
		Minttl:  300,
	}
}

func (r *Resolver) nsRR() *dns.NS {
	return &dns.NS{
		Hdr: dns.RR_Header{Name: r.zoneFQDN(), Rrtype: dns.TypeNS, Class: dns.ClassINET, Ttl: 3600},
		Ns:  r.cfg.NSHostname,
	}
}

func (r *Resolver) handleRegistry(w dns.ResponseWriter, req *dns.Msg, name string, q dns.Question) {
	m := new(dns.Msg)
	m.SetReply(req)
	m.Authoritative = true

	zoneFQDN := r.zoneFQDN()

	// Zone apex queries (SOA, NS, or ANY on the TLD itself).
	if name == r.cfg.TLD {
		switch q.Qtype {
		case dns.TypeSOA:
			m.Answer = append(m.Answer, r.soa())
		case dns.TypeNS:
			m.Answer = append(m.Answer, r.nsRR())
		case dns.TypeANY:
			m.Answer = append(m.Answer, r.soa(), r.nsRR())
		default:
			m.Ns = []dns.RR{r.soa()}
		}
		w.WriteMsg(m)
		return
	}

	shortName := r.baseName(name)

	// Strip _tfep subdomain prefix for capability lookups.
	lookupName := shortName
	if strings.HasPrefix(lookupName, "_tfep.") {
		lookupName = strings.TrimPrefix(lookupName, "_tfep.")
	}

	rec, err := r.reg.Resolve(context.Background(), lookupName)
	if err != nil {
		// Name not in registry — NXDOMAIN with SOA in authority.
		m.SetRcode(req, dns.RcodeNameError)
		m.Ns = []dns.RR{r.soa()}
		w.WriteMsg(m)
		return
	}

	fqdn := dns.Fqdn(name)

	switch q.Qtype {
	case dns.TypeTXT:
		m.Answer = append(m.Answer,
			&dns.TXT{
				Hdr: dns.RR_Header{Name: fqdn, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 300},
				Txt: []string{fmt.Sprintf("v=TFEP1; did=%s; policy=bridge; caps=v1,enc", rec.DID)},
			},
			&dns.TXT{
				Hdr: dns.RR_Header{Name: fqdn, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 300},
				Txt: []string{fmt.Sprintf("v=DID1; did=%s", rec.DID)},
			},
		)

	case dns.TypeA:
		if r.cfg.GatewayIP != "" {
			if ip := net.ParseIP(r.cfg.GatewayIP).To4(); ip != nil {
				m.Answer = append(m.Answer, &dns.A{
					Hdr: dns.RR_Header{Name: fqdn, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
					A:   ip,
				})
			}
		}

	case dns.TypeAAAA:
		// F3.8: IPv6 support.
		if r.cfg.GatewayIPv6 != "" {
			if ip := net.ParseIP(r.cfg.GatewayIPv6); ip != nil && ip.To4() == nil {
				m.Answer = append(m.Answer, &dns.AAAA{
					Hdr:  dns.RR_Header{Name: fqdn, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 300},
					AAAA: ip,
				})
			}
		}

	case dns.TypeNS:
		// Delegation NS for the zone.
		m.Answer = append(m.Answer, r.nsRR())

	case dns.TypeSOA:
		m.Answer = append(m.Answer, r.soa())

	case dns.TypeANY:
		// Return everything we have for this name.
		m.Answer = append(m.Answer,
			&dns.TXT{
				Hdr: dns.RR_Header{Name: fqdn, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 300},
				Txt: []string{fmt.Sprintf("v=TFEP1; did=%s; policy=bridge; caps=v1,enc", rec.DID)},
			},
		)
		if r.cfg.GatewayIP != "" {
			if ip := net.ParseIP(r.cfg.GatewayIP).To4(); ip != nil {
				m.Answer = append(m.Answer, &dns.A{
					Hdr: dns.RR_Header{Name: fqdn, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
					A:   ip,
				})
			}
		}
	}

	// No answer for this type but name exists: NOERROR + SOA in authority.
	if len(m.Answer) == 0 {
		m.Ns = []dns.RR{r.soa()}
		_ = zoneFQDN
	}
	w.WriteMsg(m)
}

func (r *Resolver) proxy(w dns.ResponseWriter, req *dns.Msg) {
	resp, _, err := r.upstream.Exchange(req, r.cfg.Upstream)
	if err != nil {
		slog.Debug("dns upstream error", "err", err)
		dns.HandleFailed(w, req)
		return
	}
	w.WriteMsg(resp)
}
