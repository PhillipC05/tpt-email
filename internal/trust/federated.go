package trust

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// FederatedReputationConfig controls federated DNS reputation lookups.
type FederatedReputationConfig struct {
	Enabled  bool
	Resolver string // e.g. "rep.tfep.net"
}

// FederatedScore queries the community reputation DNS zone for a sender domain.
// Returns a score in [0.0, 1.0] and a report count.
// A score < 0.3 indicates the domain is considered bad by the community.
// Returns (0, 0, nil) if no record exists or the feature is disabled.
func FederatedScore(ctx context.Context, cfg FederatedReputationConfig, senderDomain string) (score float64, reports int, err error) {
	if !cfg.Enabled || cfg.Resolver == "" {
		return 0, 0, nil
	}

	// Query: _tfep-rep.<senderDomain>.<resolver>
	qname := fmt.Sprintf("_tfep-rep.%s.%s.", senderDomain, cfg.Resolver)
	client := &dns.Client{Timeout: 3 * time.Second}
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(qname), dns.TypeTXT)

	in, _, err := client.ExchangeContext(ctx, msg, "8.8.8.8:53")
	if err != nil {
		return 0, 0, nil // non-fatal: treat as no record
	}

	for _, rr := range in.Answer {
		txt, ok := rr.(*dns.TXT)
		if !ok {
			continue
		}
		joined := strings.Join(txt.Txt, "")
		for _, field := range strings.Split(joined, ";") {
			kv := strings.SplitN(strings.TrimSpace(field), "=", 2)
			if len(kv) != 2 {
				continue
			}
			switch kv[0] {
			case "score":
				fmt.Sscanf(kv[1], "%f", &score)
			case "reports":
				fmt.Sscanf(kv[1], "%d", &reports)
			}
		}
		return score, reports, nil
	}
	return 0, 0, nil
}
