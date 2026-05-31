// Package transparency implements an append-only Merkle log of registry events
// published to IPFS for tamper-evident federation.
//
// Every registration and transfer is appended to a newline-delimited JSON log file.
// After every N events (or on demand), a SHA-256 Merkle tree is computed over all
// log lines, the root is signed with the operator's Ed25519 key, and the signed
// root document is published to IPFS via the Kubo HTTP API.
//
// Other registry operators can pin the IPFS CID and verify the log independently.
package transparency

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"sync"
	"time"
)

// LogEvent is a single registry event written to the log.
type LogEvent struct {
	Seq       int64  `json:"seq"`
	Type      string `json:"type"`       // "register" | "transfer" | "abandon"
	Name      string `json:"name"`
	DID       string `json:"did"`
	Timestamp int64  `json:"ts"`
}

// RootDocument is the signed Merkle root published to IPFS.
type RootDocument struct {
	SeqRange    [2]int64 `json:"seq_range"`    // [first, last] seq covered
	MerkleRoot  string   `json:"merkle_root"`  // hex SHA-256 root
	Signature   string   `json:"sig"`          // hex Ed25519 sig over merkle_root
	OperatorDID string   `json:"operator_did"`
	PublishedAt string   `json:"published_at"` // RFC3339
}

// Logger manages the transparency log.
type Logger struct {
	mu           sync.Mutex
	logPath      string
	ipfsAPI      string
	publishEvery int
	signingKey   ed25519.PrivateKey
	operatorDID  string
	seq          int64
	lines        [][]byte   // in-memory log lines since last publish
	latestCID    string
	httpClient   *http.Client
}

// New creates a Logger. publishEvery=0 disables automatic IPFS publishing.
func New(logPath, ipfsAPI string, publishEvery int, signingKey ed25519.PrivateKey, operatorDID string) (*Logger, error) {
	l := &Logger{
		logPath:      logPath,
		ipfsAPI:      ipfsAPI,
		publishEvery: publishEvery,
		signingKey:   signingKey,
		operatorDID:  operatorDID,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
	}
	// Load existing log to resume seq counter.
	if err := l.loadExisting(); err != nil {
		return nil, err
	}
	return l, nil
}

// Append adds a registry event to the log and optionally triggers IPFS publish.
func (l *Logger) Append(eventType, name, did string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.seq++
	event := LogEvent{
		Seq:       l.seq,
		Type:      eventType,
		Name:      name,
		DID:       did,
		Timestamp: time.Now().UTC().Unix(),
	}
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}

	// Append to file.
	f, err := os.OpenFile(l.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	_, err = fmt.Fprintf(f, "%s\n", line)
	f.Close()
	if err != nil {
		return err
	}

	l.lines = append(l.lines, line)

	// Publish to IPFS if threshold reached.
	if l.publishEvery > 0 && len(l.lines) >= l.publishEvery {
		go l.publishToIPFS()
	}
	return nil
}

// PublishNow triggers an immediate IPFS publish regardless of threshold.
func (l *Logger) PublishNow() (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.publish()
}

// LatestCID returns the most recently published IPFS CID.
func (l *Logger) LatestCID() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.latestCID
}

func (l *Logger) publishToIPFS() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.publish()
}

func (l *Logger) publish() (string, error) {
	if len(l.lines) == 0 {
		return l.latestCID, nil
	}

	// Compute Merkle root over current lines.
	root := merkleRoot(l.lines)

	firstSeq := l.seq - int64(len(l.lines)) + 1
	doc := RootDocument{
		SeqRange:    [2]int64{firstSeq, l.seq},
		MerkleRoot:  root,
		OperatorDID: l.operatorDID,
		PublishedAt: time.Now().UTC().Format(time.RFC3339),
	}

	// Sign the Merkle root.
	if l.signingKey != nil {
		rootBytes, _ := hex.DecodeString(root)
		sig := ed25519.Sign(l.signingKey, rootBytes)
		doc.Signature = hex.EncodeToString(sig)
	}

	docJSON, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}

	// POST to Kubo /api/v0/add.
	cid, err := l.ipfsAdd(docJSON)
	if err != nil {
		return "", fmt.Errorf("ipfs add: %w", err)
	}
	l.latestCID = cid
	l.lines = nil // reset pending lines
	return cid, nil
}

func (l *Logger) ipfsAdd(data []byte) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "transparency-root.json")
	if err != nil {
		return "", err
	}
	fw.Write(data)
	mw.Close()

	resp, err := l.httpClient.Post(
		l.ipfsAPI+"/api/v0/add?pin=true",
		mw.FormDataContentType(),
		&buf,
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("kubo %d: %s", resp.StatusCode, string(b))
	}

	var result struct{ Hash string `json:"Hash"` }
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.Hash, nil
}

func (l *Logger) loadExisting() error {
	data, err := os.ReadFile(l.logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var ev LogEvent
		if json.Unmarshal(line, &ev) == nil && ev.Seq > l.seq {
			l.seq = ev.Seq
		}
		l.lines = append(l.lines, line)
	}
	return nil
}

// merkleRoot computes a SHA-256 binary Merkle tree root over the given leaves.
func merkleRoot(leaves [][]byte) string {
	if len(leaves) == 0 {
		return hex.EncodeToString(sha256.New().Sum(nil))
	}
	// Hash each leaf.
	hashes := make([][]byte, len(leaves))
	for i, leaf := range leaves {
		h := sha256.Sum256(leaf)
		hashes[i] = h[:]
	}
	// Reduce up the tree.
	for len(hashes) > 1 {
		var next [][]byte
		for i := 0; i < len(hashes); i += 2 {
			if i+1 >= len(hashes) {
				// Odd leaf — duplicate it.
				combined := append(hashes[i], hashes[i]...)
				h := sha256.Sum256(combined)
				next = append(next, h[:])
			} else {
				combined := append(hashes[i], hashes[i+1]...)
				h := sha256.Sum256(combined)
				next = append(next, h[:])
			}
		}
		hashes = next
	}
	return hex.EncodeToString(hashes[0])
}
