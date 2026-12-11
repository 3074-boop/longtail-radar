// Package mh is a small, dependency-free client for the MultiHopper transfer API.
//
// MultiHopper routes a payout across several intermediate hops so the receiving
// side can spend funds before the full settlement lands. The flow is:
//
//	POST /api/v1/transfers                     -> quote, status awaiting_signature
//	POST /api/v1/transfers/{id}/prepare        -> serialized transaction bundles
//	POST /api/v1/transfers/{id}/confirm-broadcast -> signatures, status processing
//	GET  /api/v1/transfers/{id}                -> lifecycle status
//
// Keys are environment bound: mh_test_ keys only work on devnet, mh_live_ keys
// only on mainnet, and the base URLs differ per environment.
package mh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Base URLs per environment. Keys are not interchangeable between them.
const (
	BaseDevnet  = "https://devnet.multihopper.com"
	BaseMainnet = "https://multihopper.com"
)

// Client talks to MultiHopper.
type Client struct {
	BaseURL string
	APIKey  string
	// HTTP is optional. When nil the shared http.DefaultClient is used, so the
	// RADAR_PROXY override on http.DefaultTransport applies here too.
	HTTP *http.Client
}

// New builds a client and picks the base URL from the key prefix:
// mh_live_ goes to mainnet, anything else (including an empty key) to devnet,
// where every call returns 401 until a real mh_test_ key is supplied.
func New(apiKey string) *Client {
	base := BaseDevnet
	if strings.HasPrefix(apiKey, "mh_live_") {
		base = BaseMainnet
	}
	return &Client{
		BaseURL: base,
		APIKey:  apiKey,
	}
}

// APIError is a non-2xx response from MultiHopper.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("multihopper: http %d", e.Status)
	}
	return fmt.Sprintf("multihopper: http %d: %s", e.Status, e.Message)
}

// Estimate is the reply to POST /api/v1/transfers/estimate.
type Estimate struct {
	Tier                 string  `json:"tier"`
	PercentFeeBps        int     `json:"percentFeeBps"`
	TotalFlatFeeLamports int64   `json:"totalFlatFeeLamports"`
	USDequivalent        float64 `json:"usdEquivalent"`
}

// EstimateRequest asks what a planned transfer would cost.
type EstimateRequest struct {
	TokenMint     string `json:"tokenMint"`
	AmountRaw     string `json:"amountRaw"`
	TokenDecimals int    `json:"tokenDecimals"`
	Hops          int    `json:"hops"`
}

// CreateRequest describes a transfer to quote.
type CreateRequest struct {
	TokenMint       string `json:"tokenMint"`
	AmountRaw       string `json:"amountRaw"`
	AmountTokens    string `json:"amountTokens,omitempty"`
	TokenDecimals   int    `json:"tokenDecimals"`
	TokenSymbol     string `json:"tokenSymbol,omitempty"`
	SourceOwner     string `json:"sourceOwner"`
	RecipientWallet string `json:"recipientWallet"`
	Hops            int    `json:"hops"`
	ArrivalSeconds  int    `json:"arrivalSeconds,omitempty"`
	ExternalID      string `json:"externalId,omitempty"`
}

// Transfer is the quoted transfer object. Only the fields this project reads are
// typed; Raw keeps the full payload for callers that need more.
type Transfer struct {
	ID     int64           `json:"id"`
	Status string          `json:"status"`
	Raw    json.RawMessage `json:"-"`
}

// PreparedTxs is the transaction bundle returned by prepare.
type PreparedTxs struct {
	RouteInitTxs         []string `json:"-"` // decoded from [{base64:...}]
	OrchestratorInitTx   string   `json:"orchestratorInitTx"`
	SessionInitTxs       []string `json:"sessionInitTxs"`
	KeeperFundingTx      string   `json:"keeperFundingTx"`
	RecentBlockhash      string   `json:"recentBlockhash"`
	LastValidBlockHeight uint64   `json:"lastValidBlockHeight"`
}

// PrepareResult bundles the (possibly updated) transfer with its transactions.
type PrepareResult struct {
	Transfer    Transfer    `json:"-"`
	PreparedTxs PreparedTxs `json:"-"`
}

// Broadcast carries the signatures collected after signing each bundle.
type Broadcast struct {
	RouteInitSignatures    []string `json:"routeInitSignatures,omitempty"`
	OrchestratorInitSig    string   `json:"orchestratorInitSignature,omitempty"`
	SessionInitSignatures  []string `json:"sessionInitSignatures,omitempty"`
	KeeperFundingSignature string   `json:"keeperFundingSignature,omitempty"`
}

func (c *Client) do(ctx context.Context, method, path string, in any, out any) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
	}
	url := strings.TrimRight(c.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("x-api-key", c.APIKey)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Estimate returns the expected cost of a transfer before creating it.
func (c *Client) Estimate(ctx context.Context, req EstimateRequest) (*Estimate, error) {
	var out Estimate
	if err := c.do(ctx, http.MethodPost, "/api/v1/transfers/estimate", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Create quotes a transfer and parks it in awaiting_signature.
func (c *Client) Create(ctx context.Context, req CreateRequest) (*Transfer, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodPost, "/api/v1/transfers", req, &raw); err != nil {
		return nil, err
	}
	var t Transfer
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	t.Raw = raw
	return &t, nil
}

// Prepare returns the serialized transaction bundles for a quoted transfer.
func (c *Client) Prepare(ctx context.Context, id int64) (*PrepareResult, error) {
	var raw struct {
		Transfer    json.RawMessage `json:"transfer"`
		PreparedTxs struct {
			RouteInitTxs []struct {
				Base64 string `json:"base64"`
			} `json:"routeInitTxs"`
			OrchestratorInitTx   string   `json:"orchestratorInitTx"`
			SessionInitTxs       []string `json:"sessionInitTxs"`
			KeeperFundingTx      string   `json:"keeperFundingTx"`
			RecentBlockhash      string   `json:"recentBlockhash"`
			LastValidBlockHeight uint64   `json:"lastValidBlockHeight"`
		} `json:"preparedTxs"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/transfers/%d/prepare", id), nil, &raw); err != nil {
		return nil, err
	}
	out := &PrepareResult{}
	if len(raw.Transfer) > 0 {
		if err := json.Unmarshal(raw.Transfer, &out.Transfer); err != nil {
			return nil, err
		}
		out.Transfer.Raw = raw.Transfer
	}
	out.PreparedTxs.OrchestratorInitTx = raw.PreparedTxs.OrchestratorInitTx
	out.PreparedTxs.SessionInitTxs = raw.PreparedTxs.SessionInitTxs
	out.PreparedTxs.KeeperFundingTx = raw.PreparedTxs.KeeperFundingTx
	out.PreparedTxs.RecentBlockhash = raw.PreparedTxs.RecentBlockhash
	out.PreparedTxs.LastValidBlockHeight = raw.PreparedTxs.LastValidBlockHeight
	for _, tx := range raw.PreparedTxs.RouteInitTxs {
		out.PreparedTxs.RouteInitTxs = append(out.PreparedTxs.RouteInitTxs, tx.Base64)
	}
	return out, nil
}

// ConfirmBroadcast reports the signatures so the keeper network can deploy.
func (c *Client) ConfirmBroadcast(ctx context.Context, id int64, b Broadcast) (*Transfer, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/transfers/%d/confirm-broadcast", id), b, &raw); err != nil {
		return nil, err
	}
	var t Transfer
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	t.Raw = raw
	return &t, nil
}

// Get returns the current lifecycle state of a transfer.
func (c *Client) Get(ctx context.Context, id int64) (*Transfer, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/transfers/%d", id), nil, &raw); err != nil {
		return nil, err
	}
	var t Transfer
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	t.Raw = raw
	return &t, nil
}
