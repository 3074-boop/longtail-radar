package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kellyh/longtail-radar/internal/cg"
	"github.com/kellyh/longtail-radar/internal/mh"
)

type fakeMH struct {
	got  mh.EstimateRequest
	fail error
}

func (f *fakeMH) Estimate(_ context.Context, req mh.EstimateRequest) (*mh.Estimate, error) {
	f.got = req
	if f.fail != nil {
		return nil, f.fail
	}
	return &mh.Estimate{Tier: "standard", PercentFeeBps: 50, TotalFlatFeeLamports: 42000}, nil
}

func newDemoServer() *Server {
	return New(cg.NewDemoSource(42), true, nil)
}

func TestMHEstimateUnconfigured(t *testing.T) {
	srv := newDemoServer()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/mh/estimate?id=aurora&amount=1000000", nil)
	srv.handleMHEstimate(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503", rec.Code)
	}
}

func TestMHEstimateRequiresAmount(t *testing.T) {
	srv := newDemoServer()
	srv.MultiHopper = &fakeMH{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/mh/estimate?id=aurora", nil)
	srv.handleMHEstimate(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", rec.Code)
	}
}

func TestMHEstimateDemoUsesSolMint(t *testing.T) {
	fake := &fakeMH{}
	srv := newDemoServer()
	srv.MultiHopper = fake
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/mh/estimate?id=aurora&amount=1000000&hops=5&decimals=6", nil)
	// path params are only filled by the mux; set it so Query works as in prod
	srv.handleMHEstimate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body %s", rec.Code, rec.Body.String())
	}
	if fake.got.TokenMint != solMint {
		t.Fatalf("mint = %q, want %q", fake.got.TokenMint, solMint)
	}
	if fake.got.Hops != 5 || fake.got.TokenDecimals != 6 || fake.got.AmountRaw != "1000000" {
		t.Fatalf("request = %+v", fake.got)
	}
	var out struct {
		Estimate mh.Estimate `json:"estimate"`
		Demo     bool        `json:"demo"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Demo || out.Estimate.PercentFeeBps != 50 {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMHEstimateMapsUnauthorized(t *testing.T) {
	srv := newDemoServer()
	srv.MultiHopper = &fakeMH{fail: &mh.APIError{Status: http.StatusUnauthorized, Message: "invalid api key"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/mh/estimate?id=aurora&amount=1", nil)
	srv.handleMHEstimate(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503", rec.Code)
	}
}
