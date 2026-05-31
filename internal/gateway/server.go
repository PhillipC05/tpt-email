package gateway

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	gosmtp "github.com/emersion/go-smtp"
	"github.com/tfep/tfep-gateway/internal/api"
	"github.com/tfep/tfep-gateway/internal/dnsbridge"
	"github.com/tfep/tfep-gateway/internal/identity"
	"github.com/tfep/tfep-gateway/internal/keystore"
	"github.com/tfep/tfep-gateway/internal/logger"
	"github.com/tfep/tfep-gateway/internal/metrics"
	"github.com/tfep/tfep-gateway/internal/ratelimit"
	"github.com/tfep/tfep-gateway/internal/registry"
	gsmtp "github.com/tfep/tfep-gateway/internal/smtp"
	"github.com/tfep/tfep-gateway/internal/store"
)

// Server is the top-level gateway server.
type Server struct {
	cfg        *Config
	smtpSrv    *gosmtp.Server
	submitSrv  *gosmtp.Server
	apiSrv     *api.Server
	store      *store.Store
	resolver   *identity.Resolver
	registry   *registry.Registry
	dnsBridge  *dnsbridge.Resolver
}

// New creates a Server from the given Config.
func New(cfg *Config) (*Server, error) {
	logger.Init(cfg.Log.Level, cfg.Log.Format)

	st, err := store.Open(cfg.Store.Path)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	resolver := identity.NewResolver()
	resolver.RequireDNSSEC = cfg.Identity.RequireDNSSEC

	limiter := ratelimit.New(
		cfg.Trust.RateLimit.ConnectionsPerMinute,
		cfg.Trust.RateLimit.MessagesPerHour,
	)

	var tlsCfg *tls.Config
	if cfg.TLS.CertFile != "" && cfg.TLS.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load TLS cert: %w", err)
		}
		tlsCfg = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}

	smtpCfg := gsmtp.ServerConfig{
		ListenAddr:     cfg.SMTP.ListenAddr,
		SubmissionAddr: cfg.SMTP.SubmissionAddr,
		Domain:         cfg.Domain,
		MaxMsgBytes:    cfg.SMTP.MaxMsgBytes,
		TLSConfig:      tlsCfg,
		MaxMessageAge:  cfg.Trust.MaxMessageAge,
		ClockSkew:      cfg.Trust.ClockSkew,
		PowDifficulty:  cfg.Trust.PowDifficulty,
	}
	deps := gsmtp.Dependencies{
		Resolver: resolver,
		Store:    st,
		Limiter:  limiter,
	}

	smtpSrv := gsmtp.NewServer(smtpCfg, deps)
	submitSrv := gsmtp.NewSubmissionServer(smtpCfg, deps)

	// Load signing key for API permit issuance.
	passphrase := cfg.KeyPassphrase
	if passphrase == "" {
		passphrase = os.Getenv("TFEP_KEY_PASSPHRASE")
	}
	var signingKey []byte
	if cfg.Identity.PrivKeyFile != "" {
		k, err := keystore.LoadEd25519Key(cfg.Identity.PrivKeyFile, passphrase)
		if err != nil {
			slog.Warn("could not load signing key for API", "err", err)
		} else {
			signingKey = k
		}
	}

	// Derive hex pubkey for DID document endpoint.
	pubKeyHex := ""
	if signingKey != nil {
		pubKeyHex = fmt.Sprintf("%x", ed25519.PrivateKey(signingKey).Public())
	}

	apiCfg := api.Config{
		ListenAddr:         cfg.API.ListenAddr,
		APIKey:             cfg.API.Key,
		GatewayDID:         cfg.Identity.DID,
		GatewayPubKeyHex:   pubKeyHex,
		AutoApprovePermits: cfg.Trust.AutoApprovePermits,
		PermitTTL:          cfg.Trust.PermitTTL,
		OutboundDomain:     cfg.Domain,
		DKIMSelector:       cfg.Identity.DKIMSelector,
		DKIMKeyFile:        cfg.Identity.DKIMKeyFile,
		PowDifficulty:      cfg.Trust.PowDifficulty,
	}
	// Registry (optional — enabled in config).
	var reg *registry.Registry
	if cfg.Registry.Enabled {
		r, err := registry.Open(st.DB(), cfg.Registry.DormantDays)
		if err != nil {
			return nil, fmt.Errorf("open registry: %w", err)
		}
		reg = r
		slog.Info("domain registry enabled", "tld", cfg.Registry.TLD)
	}

	// DNS bridge (optional).
	var bridge *dnsbridge.Resolver
	if cfg.DNSBridge.Enabled && reg != nil {
		bridgeCfg := dnsbridge.Config{
			ListenAddr:  cfg.DNSBridge.ListenAddr,
			Upstream:    cfg.DNSBridge.Upstream,
			TLD:         cfg.Registry.TLD,
			GatewayIP:   cfg.DNSBridge.GatewayIP,
			GatewayIPv6: cfg.DNSBridge.GatewayIPv6,
			NSHostname:  cfg.DNSBridge.NSHostname,
			SOAEmail:    cfg.DNSBridge.SOAEmail,
			DoTAddr:     cfg.DNSBridge.DoTAddr,
		}
		// F3.9: Reuse the gateway TLS config for DoT if an addr is specified.
		if cfg.DNSBridge.DoTAddr != "" && tlsCfg != nil {
			bridgeCfg.TLSConfig = tlsCfg
		}
		bridge = dnsbridge.New(bridgeCfg, reg)
	}

	apiDeps := api.Dependencies{
		Store:           st,
		SigningKey:       signingKey,
		Registry:        reg,
		RegistryLimiter: ratelimit.NewRegistryLimiter(),
	}
	apiSrv := api.New(apiCfg, apiDeps)

	return &Server{
		cfg:       cfg,
		smtpSrv:   smtpSrv,
		submitSrv: submitSrv,
		apiSrv:    apiSrv,
		store:     st,
		resolver:  resolver,
		registry:  reg,
		dnsBridge: bridge,
	}, nil
}

// Start starts all servers and blocks until SIGINT/SIGTERM, then gracefully shuts down.
func (s *Server) Start() error {
	errCh := make(chan error, 3)

	if s.dnsBridge != nil {
		go func() {
			if err := s.dnsBridge.ListenAndServe(); err != nil {
				errCh <- fmt.Errorf("dns-bridge: %w", err)
			}
		}()
	}

	go func() {
		slog.Info("SMTP MTA listening", "addr", s.cfg.SMTP.ListenAddr)
		if err := s.smtpSrv.ListenAndServe(); err != nil {
			errCh <- fmt.Errorf("smtp: %w", err)
		}
	}()

	go func() {
		slog.Info("SMTP submission listening", "addr", s.cfg.SMTP.SubmissionAddr)
		if err := s.submitSrv.ListenAndServe(); err != nil {
			errCh <- fmt.Errorf("submission: %w", err)
		}
	}()

	go func() {
		if err := s.apiSrv.ListenAndServe(); err != nil {
			errCh <- fmt.Errorf("api: %w", err)
		}
	}()

	// Background retention cleanup.
	go s.retentionLoop()

	// Background metrics sync.
	go s.metricsLoop()

	// Background abandonment sweep (daily).
	if s.registry != nil {
		go s.abandonmentLoop()
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case sig := <-quit:
		slog.Info("shutting down", "signal", sig)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s.smtpSrv.Shutdown(ctx)
	s.submitSrv.Shutdown(ctx)
	s.apiSrv.Shutdown(ctx)
	if s.dnsBridge != nil {
		s.dnsBridge.Shutdown()
	}
	s.store.Close()
	slog.Info("gateway stopped")
	return nil
}

func (s *Server) retentionLoop() {
	ticker := time.NewTicker(time.Hour)
	for range ticker.C {
		s.runRetention()
	}
}

func (s *Server) runRetention() {
	ctx := context.Background()
	cfg := s.cfg.Store.Retention
	type entry struct {
		tier     string
		duration time.Duration
	}
	policies := []entry{
		{"verified", cfg.Verified},
		{"identified", cfg.Identified},
		{"unknown", cfg.Unknown},
		{"blocked", cfg.Blocked},
	}
	for _, p := range policies {
		if p.duration <= 0 {
			continue
		}
		cutoff := time.Now().Add(-p.duration)
		n, err := s.store.DeleteMessagesBefore(ctx, p.tier, cutoff)
		if err != nil {
			slog.Error("retention cleanup", "tier", p.tier, "err", err)
		} else if n > 0 {
			slog.Info("retention cleanup", "tier", p.tier, "deleted", n)
		}
	}
}

func (s *Server) abandonmentLoop() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		// Registry.Resolve already marks names dormant on read.
		// This loop is a placeholder for a future bulk dormancy sweep.
		slog.Debug("registry abandonment sweep tick")
	}
}

func (s *Server) metricsLoop() {
	ticker := time.NewTicker(30 * time.Second)
	for range ticker.C {
		stats, err := s.store.GetStats(context.Background())
		if err != nil {
			continue
		}
		for tier, count := range stats.ByTier {
			metrics.QueueDepth.WithLabelValues(tier).Set(float64(count))
		}
	}
}
