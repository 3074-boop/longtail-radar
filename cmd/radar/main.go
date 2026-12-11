// Command radar serves the Long Tail Radar dashboard and API.
//
//	go run ./cmd/radar -demo          # synthetic data, no key needed
//	go run ./cmd/radar               # live Coingecko data (CG_API_KEY required)
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kellyh/longtail-radar/internal/api"
	"github.com/kellyh/longtail-radar/internal/cg"
	"github.com/kellyh/longtail-radar/internal/mh"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	demo := flag.Bool("demo", false, "serve deterministic synthetic data (no API key)")
	webDir := flag.String("web", "web", "static assets directory")
	plan := flag.String("plan", "analyst", "coingecko plan: demo|pro|analyst")
	live := flag.Bool("live", false, "use Coingecko even without a key (public endpoint, rate limited)")
	flag.Parse()

	key := os.Getenv("CG_API_KEY")

	// RADAR_PROXY routes outbound calls (Coingecko, Jupiter) through a local
	// proxy. Needed where those hosts are unreachable directly; unset = direct.
	if p := os.Getenv("RADAR_PROXY"); p != "" {
		if u, err := url.Parse(p); err == nil {
			tr := http.DefaultTransport.(*http.Transport).Clone()
			tr.Proxy = http.ProxyURL(u)
			http.DefaultTransport = tr
			log.Printf("outbound proxy: %s", u.Redacted())
		} else {
			log.Printf("RADAR_PROXY ignored: %v", err)
		}
	}

	var provider api.Provider
	var minter api.Minter
	var apiBase func(string) string

	if *demo || (key == "" && !*live) {
		if !*demo {
			log.Print("CG_API_KEY not set, falling back to demo data (use -live for the keyless public endpoint)")
		}
		provider = cg.NewDemoSource(42)
		apiBase = nil // demo numbers have no upstream endpoint to point at
		*demo = true
	} else {
		client := cg.New(cg.Plan(*plan), key)
		if base := os.Getenv("CG_BASE_URL"); base != "" {
			client.BaseURL = strings.TrimRight(base, "/")
		}
		provider = client
		minter = client
		apiBase = func(id string) string {
			q := client.APIURL("/coins/"+id+"/market_chart", nil)
			return q
		}
	}

	srv := api.New(provider, *demo, apiBase)
	srv.Minter = minter
	// Optional: a MultiHopper key unlocks /api/mh/estimate. Keys are environment
	// bound (mh_test_ = devnet, mh_live_ = mainnet), so the client picks the base.
	if mhKey := os.Getenv("MULTIHOPPER_API_KEY"); mhKey != "" {
		mhc := mh.New(mhKey)
		if base := os.Getenv("MULTIHOPPER_BASE_URL"); base != "" {
			mhc.BaseURL = strings.TrimRight(base, "/")
		}
		srv.MultiHopper = mhc
		log.Printf("multihopper: %s", mhc.BaseURL)
	}

	abs, err := filepath.Abs(*webDir)
	if err != nil {
		log.Fatal(err)
	}
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Routes(abs),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Long Tail Radar listening on %s (demo=%v, web=%s)", *addr, *demo, abs)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	log.Print("bye")
}
