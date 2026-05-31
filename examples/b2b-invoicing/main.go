// B2B invoicing example — sends a TFEP-signed invoice from vendor to buyer.
//
// Requires a running TFEP gateway. Sends the invoice via the gateway's
// REST API, which signs it with the gateway's Ed25519 key and delivers it
// over SMTP to the buyer's gateway.
//
// Usage:
//
//	go run ./examples/b2b-invoicing \
//	  --gateway http://localhost:8080 \
//	  --api-key your-api-key \
//	  --to did:web:buyer.example \
//	  --invoice-number INV-2026-001 \
//	  --amount 4999 \
//	  --currency USD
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

type lineItem struct {
	Description string  `json:"description"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Total       float64 `json:"total"`
}

type invoiceMeta struct {
	InvoiceNumber string     `json:"invoice_number"`
	IssueDate     string     `json:"issue_date"`
	DueDate       string     `json:"due_date"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	LineItems     []lineItem `json:"line_items"`
	Notes         string     `json:"notes,omitempty"`
}

func main() {
	gateway := flag.String("gateway", "http://localhost:8080", "TFEP gateway base URL")
	apiKey := flag.String("api-key", os.Getenv("TFEP_API_KEY"), "gateway API key")
	recipientDID := flag.String("to", "", "buyer DID, e.g. did:web:buyer.example")
	invoiceNum := flag.String("invoice-number", "INV-2026-001", "invoice number")
	amount := flag.Float64("amount", 4999.00, "invoice total amount")
	currency := flag.String("currency", "USD", "currency code")
	flag.Parse()

	if *recipientDID == "" {
		fmt.Fprintln(os.Stderr, "error: --to is required")
		flag.Usage()
		os.Exit(1)
	}

	now := time.Now()
	meta := invoiceMeta{
		InvoiceNumber: *invoiceNum,
		IssueDate:     now.Format("2006-01-02"),
		DueDate:       now.AddDate(0, 0, 30).Format("2006-01-02"),
		Amount:        *amount,
		Currency:      *currency,
		LineItems: []lineItem{
			{
				Description: "Professional services — Q2 2026",
				Quantity:    1,
				UnitPrice:   *amount,
				Total:       *amount,
			},
		},
		Notes: "Payment due within 30 days. Thank you for your business.",
	}

	metaJSON, _ := json.Marshal(meta)

	body := fmt.Sprintf("INVOICE %s\n\nAmount due: %.2f %s\nDue: %s\n\nPlease remit payment within 30 days.",
		meta.InvoiceNumber, meta.Amount, meta.Currency, meta.DueDate)

	payload := map[string]any{
		"recipient_did": *recipientDID,
		"type":          "invoice",
		"subject":       fmt.Sprintf("Invoice %s — %.2f %s", meta.InvoiceNumber, meta.Amount, meta.Currency),
		"body":          body,
		"metadata":      json.RawMessage(metaJSON),
	}
	payloadBytes, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, *gateway+"/api/v1/documents/send", bytes.NewReader(payloadBytes))
	if err != nil {
		fmt.Fprintf(os.Stderr, "create request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	if *apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+*apiKey)
	}

	fmt.Printf("Sending invoice %s to %s via %s\n", meta.InvoiceNumber, *recipientDID, *gateway)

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

	fmt.Printf("\nInvoice sent successfully!\n")
	fmt.Printf("  Message ID: %s\n", result["message_id"])
	fmt.Printf("  Status:     %s\n", result["status"])
	fmt.Printf("\nThe invoice was cryptographically signed with your gateway's Ed25519 key.\n")
	fmt.Printf("The buyer can verify the signature against your DID document.\n")
}
