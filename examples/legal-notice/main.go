// Legal notice example — sends a non-repudiable regulatory notice with delivery receipt tracking.
//
// The notice is cryptographically signed by the sender's DID, delivered to the
// recipient's gateway, and a receipt is automatically requested. The sender polls
// until the receipt is confirmed or the timeout expires.
//
// Usage:
//
//	go run ./examples/legal-notice \
//	  --gateway http://localhost:8080 \
//	  --api-key your-api-key \
//	  --to did:web:respondent.example \
//	  --subject "Notice of Compliance Requirement — Case 2026-001" \
//	  --body-file notice.txt \
//	  --case-number CASE-2026-001 \
//	  --deadline 2026-08-01
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type noticeMeta struct {
	CaseNumber  string `json:"case_number"`
	Issuer      string `json:"issuer"`
	IssueDate   string `json:"issue_date"`
	Deadline    string `json:"deadline,omitempty"`
	NoticeType  string `json:"notice_type"`
	ResponseURL string `json:"response_url,omitempty"`
}

func main() {
	gateway := flag.String("gateway", "http://localhost:8080", "TFEP gateway base URL")
	apiKey := flag.String("api-key", os.Getenv("TFEP_API_KEY"), "gateway API key")
	recipientDID := flag.String("to", "", "recipient DID")
	subject := flag.String("subject", "", "notice subject")
	bodyFile := flag.String("body-file", "", "path to notice body text file (optional)")
	bodyText := flag.String("body", "", "notice body text (used if --body-file not set)")
	caseNumber := flag.String("case-number", "", "case or reference number")
	deadline := flag.String("deadline", "", "response deadline (YYYY-MM-DD)")
	noticeType := flag.String("notice-type", "compliance", "notice type (compliance|subpoena|audit|regulatory)")
	responseURL := flag.String("response-url", "", "URL where responses should be submitted")
	pollTimeout := flag.Duration("timeout", 5*time.Minute, "how long to poll for delivery receipt")
	issuer := flag.String("issuer", "", "issuing authority name (e.g. 'Acme Regulatory Authority')")
	flag.Parse()

	if *recipientDID == "" || *subject == "" {
		fmt.Fprintln(os.Stderr, "error: --to and --subject are required")
		flag.Usage()
		os.Exit(1)
	}

	body := *bodyText
	if *bodyFile != "" {
		b, err := os.ReadFile(*bodyFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read body file: %v\n", err)
			os.Exit(1)
		}
		body = string(b)
	}
	if body == "" {
		body = *subject
	}

	meta := noticeMeta{
		CaseNumber: *caseNumber,
		Issuer:     *issuer,
		IssueDate:  time.Now().Format("2006-01-02"),
		Deadline:   *deadline,
		NoticeType: *noticeType,
		ResponseURL: *responseURL,
	}
	metaJSON, _ := json.Marshal(meta)

	payload := map[string]any{
		"recipient_did": *recipientDID,
		"subject":       *subject,
		"body":          body,
		"metadata":      json.RawMessage(metaJSON),
	}
	payloadBytes, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, *gateway+"/api/v1/notices/send", bytes.NewReader(payloadBytes))
	if err != nil {
		fmt.Fprintf(os.Stderr, "create request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	if *apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+*apiKey)
	}

	fmt.Printf("Sending legal notice to %s\n", *recipientDID)
	if *caseNumber != "" {
		fmt.Printf("  Case:     %s\n", *caseNumber)
	}
	fmt.Printf("  Subject:  %s\n", *subject)
	fmt.Printf("  Signed by: your gateway's Ed25519 key (non-repudiable)\n")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "error %d: %s\n", resp.StatusCode, respBody)
		os.Exit(1)
	}

	var result map[string]string
	json.Unmarshal(respBody, &result)
	noticeID := result["message_id"]

	fmt.Printf("\nNotice delivered!\n")
	fmt.Printf("  Notice ID:  %s\n", noticeID)
	if relayErr := result["relay_error"]; relayErr != "" {
		fmt.Printf("  Relay note: %s\n", relayErr)
	}

	if *pollTimeout == 0 || noticeID == "" {
		fmt.Println("\nSkipping receipt poll (set --timeout to enable).")
		return
	}

	// Poll for delivery receipt.
	fmt.Printf("\nPolling for delivery receipt (timeout: %s)…\n", *pollTimeout)
	deadline2 := time.Now().Add(*pollTimeout)
	for time.Now().Before(deadline2) {
		time.Sleep(10 * time.Second)

		check, err := http.NewRequest(http.MethodGet, *gateway+"/api/v1/notices/"+noticeID, nil)
		if err != nil {
			continue
		}
		if *apiKey != "" {
			check.Header.Set("Authorization", "Bearer "+*apiKey)
		}
		cr, err := http.DefaultClient.Do(check)
		if err != nil {
			continue
		}
		body2, _ := io.ReadAll(cr.Body)
		cr.Body.Close()

		var noticeResult map[string]any
		json.Unmarshal(body2, &noticeResult)
		if _, hasReceipt := noticeResult["receipt"]; hasReceipt {
			fmt.Printf("\nDelivery receipt confirmed!\n")
			b, _ := json.MarshalIndent(noticeResult["receipt"], "  ", "  ")
			fmt.Printf("  %s\n", b)
			fmt.Printf("\nThis receipt, combined with the original signed notice, constitutes\n")
			fmt.Printf("cryptographic proof of delivery accepted under TFEP §16.9.\n")
			return
		}
		fmt.Print(".")
	}

	fmt.Printf("\n\nReceipt not yet received within timeout. The notice ID is:\n  %s\n", noticeID)
	fmt.Println("Check again later with: GET /api/v1/notices/" + noticeID)
}
