// Package gateway wires together all TFEP layers into a runnable server.
package gateway

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

// Config holds all gateway configuration.
type Config struct {
	Domain string `mapstructure:"domain"`

	SMTP struct {
		ListenAddr      string `mapstructure:"listen_addr"`        // MTA port, default :25
		SubmissionAddr  string `mapstructure:"submission_addr"`    // submission port, default :587
		MaxMsgBytes     int64  `mapstructure:"max_msg_bytes"`
	} `mapstructure:"smtp"`

	TLS struct {
		CertFile string `mapstructure:"cert_file"`
		KeyFile  string `mapstructure:"key_file"`
	} `mapstructure:"tls"`

	API struct {
		ListenAddr string `mapstructure:"listen_addr"` // REST API port, default :8080
		Key        string `mapstructure:"key"`         // Bearer token for API auth
	} `mapstructure:"api"`

	Identity struct {
		DID            string `mapstructure:"did"`
		PrivKeyFile    string `mapstructure:"priv_key_file"`
		X25519File     string `mapstructure:"x25519_file"`
		DKIMSelector   string `mapstructure:"dkim_selector"`
		DKIMKeyFile    string `mapstructure:"dkim_key_file"`
		RequireDNSSEC  bool   `mapstructure:"require_dnssec"`
	} `mapstructure:"identity"`

	Trust struct {
		PowDifficulty  int           `mapstructure:"pow_difficulty"`
		PermitTTL      time.Duration `mapstructure:"permit_ttl"`
		ReputationTTL  time.Duration `mapstructure:"reputation_ttl"`
		MaxMessageAge  time.Duration `mapstructure:"max_message_age"`
		ClockSkew      time.Duration `mapstructure:"clock_skew"`
		SendReceipts   bool          `mapstructure:"send_receipts"`
		AutoApprovePermits bool      `mapstructure:"auto_approve_permits"`

		RateLimit struct {
			ConnectionsPerMinute int `mapstructure:"connections_per_minute"`
			MessagesPerHour      int `mapstructure:"messages_per_hour"`
		} `mapstructure:"rate_limit"`

		FederatedReputation struct {
			Enabled  bool   `mapstructure:"enabled"`
			Resolver string `mapstructure:"resolver"`
		} `mapstructure:"federated_reputation"`
	} `mapstructure:"trust"`

	Store struct {
		Path string `mapstructure:"path"`

		Retention struct {
			Verified   time.Duration `mapstructure:"verified"`
			Identified time.Duration `mapstructure:"identified"`
			Unknown    time.Duration `mapstructure:"unknown"`
			Blocked    time.Duration `mapstructure:"blocked"`
		} `mapstructure:"retention"`
	} `mapstructure:"store"`

	Log struct {
		Level  string `mapstructure:"level"`
		Format string `mapstructure:"format"` // "json" or "text"
	} `mapstructure:"log"`

	Registry struct {
		Enabled     bool   `mapstructure:"enabled"`
		TLD         string `mapstructure:"tld"`          // default "tpt"
		DormantDays int    `mapstructure:"dormant_days"` // default 90
	} `mapstructure:"registry"`

	DNSBridge struct {
		Enabled     bool   `mapstructure:"enabled"`
		ListenAddr  string `mapstructure:"listen_addr"`  // default ":5353"
		Upstream    string `mapstructure:"upstream"`     // default "1.1.1.1:53"
		GatewayIP   string `mapstructure:"gateway_ip"`   // IPv4
		GatewayIPv6 string `mapstructure:"gateway_ipv6"` // IPv6 (F3.8)
		NSHostname  string `mapstructure:"ns_hostname"`  // default "ns1.<tld>."
		SOAEmail    string `mapstructure:"soa_email"`    // default "hostmaster.<tld>."
		DoTAddr     string `mapstructure:"dot_addr"`     // DNS-over-TLS listen addr, e.g. ":853" (F3.9)
	} `mapstructure:"dns_bridge"`

	Payment struct {
		Enabled       bool   `mapstructure:"enabled"`
		BTCPayURL     string `mapstructure:"btcpay_url"`
		BTCPayAPIKey  string `mapstructure:"btcpay_api_key"`
		BTCPayStoreID string `mapstructure:"btcpay_store_id"`
		PriceSats     int64  `mapstructure:"price_sats"`    // default 500000 (~$50)
		WebhookSecret string `mapstructure:"webhook_secret"`
	} `mapstructure:"payment"`

	Transparency struct {
		Enabled      bool   `mapstructure:"enabled"`
		LogPath      string `mapstructure:"log_path"`
		IPFSAPI      string `mapstructure:"ipfs_api"`       // Kubo HTTP API, e.g. http://127.0.0.1:5001
		PublishEvery int    `mapstructure:"publish_every"`  // events between IPFS publishes
	} `mapstructure:"transparency"`

	KeyPassphrase string `mapstructure:"key_passphrase"` // overridden by TFEP_KEY_PASSPHRASE env
}

// LoadConfig reads configuration from the given file path plus environment
// variables (prefix TFEP_).
func LoadConfig(path string) (*Config, error) {
	v := viper.New()

	v.SetDefault("domain", "localhost")
	v.SetDefault("smtp.listen_addr", ":25")
	v.SetDefault("smtp.submission_addr", ":587")
	v.SetDefault("smtp.max_msg_bytes", 25*1024*1024)
	v.SetDefault("api.listen_addr", ":8080")
	v.SetDefault("trust.pow_difficulty", 0)
	v.SetDefault("trust.permit_ttl", "8760h")
	v.SetDefault("trust.reputation_ttl", "720h")
	v.SetDefault("trust.max_message_age", "5m")
	v.SetDefault("trust.clock_skew", "1m")
	v.SetDefault("trust.send_receipts", false)
	v.SetDefault("trust.auto_approve_permits", false)
	v.SetDefault("trust.rate_limit.connections_per_minute", 20)
	v.SetDefault("trust.rate_limit.messages_per_hour", 100)
	v.SetDefault("trust.federated_reputation.enabled", false)
	v.SetDefault("trust.federated_reputation.resolver", "rep.tfep.net")
	v.SetDefault("store.path", "tfep.db")
	v.SetDefault("store.retention.verified", "2160h")   // 90 days
	v.SetDefault("store.retention.identified", "720h")  // 30 days
	v.SetDefault("store.retention.unknown", "168h")     // 7 days
	v.SetDefault("store.retention.blocked", "24h")      // 1 day
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "text")
	v.SetDefault("identity.require_dnssec", false)
	v.SetDefault("registry.enabled", false)
	v.SetDefault("registry.tld", "tpt")
	v.SetDefault("registry.dormant_days", 90)
	v.SetDefault("dns_bridge.enabled", false)
	v.SetDefault("dns_bridge.listen_addr", ":5353")
	v.SetDefault("dns_bridge.upstream", "1.1.1.1:53")
	v.SetDefault("dns_bridge.dot_addr", "") // DoT disabled by default
	v.SetDefault("payment.enabled", false)
	v.SetDefault("payment.price_sats", 500000)
	v.SetDefault("transparency.enabled", false)
	v.SetDefault("transparency.log_path", "registry.log")
	v.SetDefault("transparency.ipfs_api", "http://127.0.0.1:5001")
	v.SetDefault("transparency.publish_every", 1000)

	v.SetEnvPrefix("TFEP")
	v.AutomaticEnv()

	if path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	return &cfg, nil
}
