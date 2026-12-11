package mh

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewPicksBaseByKeyPrefix(t *testing.T) {
	if got := New("mh_live_abc").BaseURL; got != BaseMainnet {
		t.Fatalf("live key base = %q, want %q", got, BaseMainnet)
	}
	for _, key := range []string{"mh_test_abc", ""} {
		if got := New(key).BaseURL; got != BaseDevnet {
			t.Fatalf("key %q base = %q, want devnet", key, got)
		}
	}
}

func TestEstimateSendsKeyAndParsesFees(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/transfers/estimate" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "mh_test_key" {
			t.Errorf("x-api-key = %q", got)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type = %q", ct)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"tier":"standard","percentFeeBps":50,"totalFlatFeeLamports":42000,"usdEquivalent":1502.5}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "mh_test_key", HTTP: srv.Client()}
	est, err := c.Estimate(context.Background(), EstimateRequest{
		TokenMint: "So11111111111111111111111111111111111111112",
		AmountRaw: "1000000000", TokenDecimals: 9, Hops: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if est.PercentFeeBps != 50 || est.TotalFlatFeeLamports != 42000 || est.Tier != "standard" {
		t.Fatalf("unexpected estimate %+v", est)
	}
}

func TestUnauthorizedIsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "nope", HTTP: srv.Client()}
	_, err := c.Create(context.Background(), CreateRequest{TokenMint: "x", Hops: 1})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *APIError", err)
	}
	if apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d", apiErr.Status)
	}
}

func TestPrepareFlattensRouteInitTxs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/transfers/42/prepare" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Write([]byte(`{
			"transfer":{"id":42,"status":"awaiting_signature"},
			"preparedTxs":{
				"routeInitTxs":[{"base64":"AAA"},{"base64":"BBB"}],
				"orchestratorInitTx":"CCC",
				"sessionInitTxs":["DDD"],
				"keeperFundingTx":"EEE",
				"recentBlockhash":"HHH",
				"lastValidBlockHeight":291182440
			}
		}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "mh_test_key", HTTP: srv.Client()}
	pr, err := c.Prepare(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Transfer.ID != 42 || pr.Transfer.Status != "awaiting_signature" {
		t.Fatalf("transfer = %+v", pr.Transfer)
	}
	if len(pr.PreparedTxs.RouteInitTxs) != 2 || pr.PreparedTxs.RouteInitTxs[1] != "BBB" {
		t.Fatalf("routeInitTxs = %v", pr.PreparedTxs.RouteInitTxs)
	}
	if pr.PreparedTxs.KeeperFundingTx != "EEE" || pr.PreparedTxs.LastValidBlockHeight != 291182440 {
		t.Fatalf("preparedTxs = %+v", pr.PreparedTxs)
	}
}

func TestBroadcastAndGet(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		if r.Method == http.MethodPost {
			w.Write([]byte(`{"id":42,"status":"processing"}`))
			return
		}
		w.Write([]byte(`{"id":42,"status":"completed"}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "mh_test_key", HTTP: srv.Client()}
	tr, err := c.ConfirmBroadcast(context.Background(), 42, Broadcast{
		RouteInitSignatures: []string{"sig1"}, KeeperFundingSignature: "sig2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/v1/transfers/42/confirm-broadcast" {
		t.Fatalf("call = %s %s", gotMethod, gotPath)
	}
	if tr.Status != "processing" {
		t.Fatalf("status = %s", tr.Status)
	}
	tr, err = c.Get(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodGet || tr.Status != "completed" {
		t.Fatalf("get = %s %s", gotMethod, tr.Status)
	}
}
