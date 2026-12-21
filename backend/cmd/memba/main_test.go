package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/rs/cors"
	"github.com/samouraiworld/memba/backend/internal/attestation"
	"github.com/samouraiworld/memba/backend/internal/indexer"
	"github.com/samouraiworld/memba/backend/internal/metrics"
)

// SEC-2: /metrics is gated by METRICS_BEARER when set. When unset it stays open
// OFF-Fly (dev convenience) but fails closed in prod (FLY_APP_NAME set), so a
// missing bearer can never silently expose the endpoint publicly.
func TestMetricsAuthMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	// MEMBA_ENV=production in the caller's shell would also fail closed: pin it.
	t.Setenv("MEMBA_ENV", "")

	t.Run("unset env off-Fly leaves metrics open (dev convenience)", func(t *testing.T) {
		t.Setenv("METRICS_BEARER", "")
		t.Setenv("FLY_APP_NAME", "") // not on Fly
		rr := httptest.NewRecorder()
		metricsAuthMiddleware(ok).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("unset off-Fly: want 200, got %d", rr.Code)
		}
	})

	t.Run("unset env on Fly fails closed", func(t *testing.T) {
		// Prod (FLY_APP_NAME set) must NOT serve metrics unauthenticated: a missing
		// bearer disables the endpoint rather than exposing it publicly.
		t.Setenv("METRICS_BEARER", "")
		t.Setenv("FLY_APP_NAME", "memba-backend")
		rr := httptest.NewRecorder()
		metricsAuthMiddleware(ok).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("unset on Fly: want 503 (fail-closed), got %d", rr.Code)
		}
	})

	t.Run("set env requires the exact bearer token", func(t *testing.T) {
		t.Setenv("METRICS_BEARER", "s3cret")
		mw := metricsAuthMiddleware(ok)
		cases := []struct {
			name, header string
			want         int
		}{
			{"missing", "", http.StatusUnauthorized},
			{"wrong", "Bearer nope", http.StatusUnauthorized},
			{"correct", "Bearer s3cret", http.StatusOK},
		}
		for _, c := range cases {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			if c.header != "" {
				req.Header.Set("Authorization", c.header)
			}
			mw.ServeHTTP(rr, req)
			if rr.Code != c.want {
				t.Errorf("%s: want %d, got %d", c.name, c.want, rr.Code)
			}
		}
	})
}

// The certify endpoint (/api/arcade/submit) authenticates with a raw
// `Authorization: Bearer` header. That header is NOT in connectcors.AllowedHeaders(),
// so a browser's cross-origin preflight for it must still be allowed by our CORS
// config — otherwise rs/cors rejects the preflight (no Access-Control-Allow-Origin)
// and the browser blocks the submit ("Failed to fetch"). Regression guard for the
// prod CORS breakage on 2026-07-15.
func TestCORSOptionsAllowAuthorizationHeader(t *testing.T) {
	const origin = "https://memba.samourai.app"
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := cors.New(corsOptions(origin)).Handler(next)

	req := httptest.NewRequest(http.MethodOptions, "/api/arcade/submit", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Fatalf("preflight requesting the Authorization header was rejected: "+
			"Access-Control-Allow-Origin = %q, want %q (Authorization missing from AllowedHeaders)", got, origin)
	}
	if allowed := rr.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(strings.ToLower(allowed), "authorization") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want it to include authorization", allowed)
	}
}

func TestParseSeedCursorSpec(t *testing.T) {
	t.Run("empty input returns nil slice and no errors", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("")
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		if len(got) != 0 {
			t.Errorf("expected empty slice, got %v", got)
		}
	})

	t.Run("whitespace-only input returns nil slice and no errors", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("   ")
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		if len(got) != 0 {
			t.Errorf("expected empty slice, got %v", got)
		}
	})

	t.Run("single valid pair", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("gno.land/r/samcrew/memba_nft_market_v3@280000")
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		if len(got) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(got))
		}
		if got[0].Realm != "gno.land/r/samcrew/memba_nft_market_v3" {
			t.Errorf("realm: got %q, want %q", got[0].Realm, "gno.land/r/samcrew/memba_nft_market_v3")
		}
		if got[0].Height != 280000 {
			t.Errorf("height: got %d, want 280000", got[0].Height)
		}
	})

	t.Run("multiple valid pairs", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("gno.land/r/a/b@100,gno.land/r/c/d@200")
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 entries, got %d", len(got))
		}
		if got[0].Realm != "gno.land/r/a/b" || got[0].Height != 100 {
			t.Errorf("entry 0: got %+v", got[0])
		}
		if got[1].Realm != "gno.land/r/c/d" || got[1].Height != 200 {
			t.Errorf("entry 1: got %+v", got[1])
		}
	})

	t.Run("malformed entry (no @) returns error and is skipped; valid entries still returned", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("gno.land/r/a/b@100,no-at-sign,gno.land/r/c/d@200")
		if len(errs) != 1 {
			t.Errorf("expected 1 parse error, got %d: %v", len(errs), errs)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 valid entries, got %d", len(got))
		}
		if got[0].Realm != "gno.land/r/a/b" || got[0].Height != 100 {
			t.Errorf("entry 0: got %+v", got[0])
		}
		if got[1].Realm != "gno.land/r/c/d" || got[1].Height != 200 {
			t.Errorf("entry 1: got %+v", got[1])
		}
	})

	t.Run("non-integer height returns error for that entry and skips it", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("gno.land/r/a/b@notanumber")
		if len(errs) != 1 {
			t.Errorf("expected 1 parse error, got %d: %v", len(errs), errs)
		}
		if len(got) != 0 {
			t.Errorf("expected empty valid slice, got %v", got)
		}
	})

	t.Run("empty realm returns error and is skipped", func(t *testing.T) {
		got, errs := parseSeedCursorSpec("@12345")
		if len(errs) != 1 {
			t.Errorf("expected 1 parse error, got %d: %v", len(errs), errs)
		}
		if len(got) != 0 {
			t.Errorf("expected empty valid slice for empty realm, got %v", got)
		}
	})

	t.Run("spaces around entries are trimmed", func(t *testing.T) {
		got, errs := parseSeedCursorSpec(" gno.land/r/a/b@100 , gno.land/r/c/d@200 ")
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 entries after trim, got %d", len(got))
		}
		if got[0].Realm != "gno.land/r/a/b" || got[0].Height != 100 {
			t.Errorf("entry 0: got %+v", got[0])
		}
	})
}

// W0.6: production hygiene warnings. When FLY_APP_NAME is set the server warns on a
// missing METRICS_BEARER (/metrics disabled) or QUEST_ADMIN_ADDRESSES (quest claim
// review is disabled). Off Fly (dev) none of these are reported.
func TestValidateProductionConfig(t *testing.T) {
	base := map[string]string{
		"FLY_APP_NAME":              "memba-backend",
		"QUEST_ADMIN_ADDRESSES":     "g1admin",
		"METRICS_BEARER":            "s3cret",
		"MEMBA_ALLOW_UNSIGNED_AUTH": "",
	}
	getenv := func(over map[string]string) func(string) string {
		m := maps.Clone(base)
		maps.Copy(m, over)
		return func(k string) string { return m[k] }
	}
	has := func(errs []string, sub string) bool {
		for _, e := range errs {
			if strings.Contains(e, sub) {
				return true
			}
		}
		return false
	}

	// W0.6 is warnings-only — never boot-blocking. The login settings that do
	// stop startup are in productionConfigErrors (TestProductionConfigErrors).
	t.Run("not production: no warnings even when unsafe", func(t *testing.T) {
		warns := productionConfigWarnings(getenv(map[string]string{
			"FLY_APP_NAME": "", "QUEST_ADMIN_ADDRESSES": "", "METRICS_BEARER": "", "MEMBA_ALLOW_UNSIGNED_AUTH": "1",
		}))
		if len(warns) != 0 {
			t.Fatalf("non-prod should have no warnings, got %v", warns)
		}
	})
	t.Run("production, safe config: no warnings", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(nil)); len(warns) != 0 {
			t.Fatalf("safe prod config should have no warnings, got %v", warns)
		}
	})
	t.Run("production + unsigned auth enabled: an error, not a warning", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(map[string]string{"MEMBA_ALLOW_UNSIGNED_AUTH": "1"})); has(warns, "MEMBA_ALLOW_UNSIGNED_AUTH") {
			t.Fatalf("unsigned auth is a startup error now (productionConfigErrors), got warning %v", warns)
		}
	})
	t.Run("production + whitespace quest admin: warned", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(map[string]string{"QUEST_ADMIN_ADDRESSES": " "})); !has(warns, "QUEST_ADMIN_ADDRESSES") {
			t.Fatalf("expected quest-admin warning, got %v", warns)
		}
	})
	t.Run("production + separators-only quest admin: warned", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(map[string]string{"QUEST_ADMIN_ADDRESSES": " , ,"})); !has(warns, "QUEST_ADMIN_ADDRESSES") {
			t.Fatalf("expected quest-admin warning, got %v", warns)
		}
	})
	t.Run("production + truly-unset quest admin: warned", func(t *testing.T) {
		// Distinct from whitespace: the key is absent entirely (map returns "").
		env := getenv(nil)
		unset := func(k string) string {
			if k == "QUEST_ADMIN_ADDRESSES" {
				return ""
			}
			return env(k)
		}
		if warns := productionConfigWarnings(unset); !has(warns, "QUEST_ADMIN_ADDRESSES") {
			t.Fatalf("expected quest-admin warning for truly-unset key, got %v", warns)
		}
	})
	t.Run("production + missing metrics bearer: warned", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(map[string]string{"METRICS_BEARER": ""})); !has(warns, "METRICS_BEARER") {
			t.Fatalf("expected metrics-bearer warning, got %v", warns)
		}
	})
	t.Run("production + Safe proxy on without a key: warned; with a key or off: not", func(t *testing.T) {
		if warns := productionConfigWarnings(getenv(map[string]string{"MEMBA_EVM_SAFE_CHAINS": "84532"})); !has(warns, "SAFE_TX_SERVICE_API_KEY") {
			t.Fatalf("expected keyless Safe proxy warning, got %v", warns)
		}
		if warns := productionConfigWarnings(getenv(map[string]string{"MEMBA_EVM_SAFE_CHAINS": "84532", "SAFE_TX_SERVICE_API_KEY": "k"})); len(warns) != 0 {
			t.Fatalf("keyed Safe proxy should not warn, got %v", warns)
		}
		if warns := productionConfigWarnings(getenv(map[string]string{"SAFE_TX_SERVICE_API_KEY": ""})); len(warns) != 0 {
			t.Fatalf("Safe proxy off should not warn, got %v", warns)
		}
	})
}

// Checkpoint ownership: the app self-checkpoints ONLY when Litestream does not
// manage the database. Anything but the exact "1" must fall back to
// self-checkpointing (the safe standalone default).
func TestLitestreamManaged(t *testing.T) {
	cases := map[string]bool{
		"1":    true,
		"":     false,
		"0":    false,
		"true": false,
		" 1":   false,
	}
	for val, want := range cases {
		got := litestreamManaged(func(k string) string {
			if k == "LITESTREAM_MANAGED" {
				return val
			}
			return ""
		})
		if got != want {
			t.Errorf("litestreamManaged(%q) = %v, want %v", val, got, want)
		}
	}
}

// The NFT tailer's default realm sets are an operator contract: a machine
// booted with NFT_WATCHED_REALMS / NFT_SALE_VOLUME_REALMS unset must index the
// engines that are actually live. The old default kept pointing at
// memba_nft_market_v3 (deauthorized 2026-06-27), so prod silently indexed a
// dead realm and missed every v3.1 sale until 2026-07-11. Changing these sets
// means changing this test AND backend/fly.toml [env] — deliberately.
// The NFT poller's built-in RPC must be a gnoland-1 mainnet node — and OUR
// dedicated node, not the public canonical: it polls continuously, and the public node 403s the Fly
// egress IP under sustained polling (#466). A retired-chain host here is dead
// at best and answers from the wrong chain at worst.
func TestDefaultNFTRPCURL_IsTheMainnetDedicatedNode(t *testing.T) {
	const want = "https://rpc.mainnet.samourai.live"
	if defaultNFTRPCURL != want {
		t.Fatalf("defaultNFTRPCURL = %q, want the samourai mainnet node %q", defaultNFTRPCURL, want)
	}
	for _, retired := range []string{"pearl", "sapphire", "topaz", "test13", "testnet13", "test-13", "test12"} {
		if strings.Contains(defaultNFTRPCURL, retired) {
			t.Fatalf("defaultNFTRPCURL %q names retired chain marker %q", defaultNFTRPCURL, retired)
		}
	}
}

// A backend booted without FEED_START_BLOCK / NFT_START_BLOCK must start
// tailing at the gno.land MAINNET (gnoland-1) deploy heights. A default above
// the chain head is the "silently indexes nothing" trap: the 260000 test13-era
// NFT default sat above pearl's head (~249k on 2026-09-06), and the 187503 feed
// default was the retired sapphire height. Production sets FEED_START_BLOCK
// explicitly, so this pins the fresh-machine contract, not prod. Heights come
// from realm-versions.json `mainnet` (memba_feed_v1 seq 6; the NFT floor is
// the first samcrew deploy, seq 0, as no NFT market ships on mainnet yet); the
// mainnet head at pin time bounds the NFT default from above.
func TestDefaultStartHeightsAreMainnetEra(t *testing.T) {
	const (
		mainnetFeedDeployHeight   = int64(265728)
		mainnetFirstSamcrewDeploy = int64(265293)
		mainnetHeadAtPin          = int64(267000) // 2026-09-23
	)
	if defaultFeedStartBlock != mainnetFeedDeployHeight {
		t.Fatalf("defaultFeedStartBlock = %d, want the mainnet memba_feed_v1 deploy height %d", defaultFeedStartBlock, mainnetFeedDeployHeight)
	}
	if defaultNFTStartBlock < mainnetFirstSamcrewDeploy || defaultNFTStartBlock >= mainnetHeadAtPin {
		t.Fatalf("defaultNFTStartBlock = %d, want %d <= h < mainnet head %d (a default above the head indexes nothing)", defaultNFTStartBlock, mainnetFirstSamcrewDeploy, mainnetHeadAtPin)
	}
	if defaultNFTStartBlock != indexer.DefaultNFTStartBlock {
		t.Fatalf("defaultNFTStartBlock = %d but indexer.DefaultNFTStartBlock = %d — one shared constant, not two literals", defaultNFTStartBlock, indexer.DefaultNFTStartBlock)
	}
}

func TestDefaultNFTTailerRealms(t *testing.T) {
	const (
		market     = "gno.land/r/samcrew/memba_nft_market_v2"
		collection = "gno.land/r/samcrew/memba_nft_v2"
		retiredV3  = "gno.land/r/samcrew/memba_nft_market_v3"
	)

	watched := splitOrigins(defaultNFTWatchedRealms(market, collection))
	wantWatched := []string{
		market,
		collection,
		"gno.land/r/samcrew/memba_nft_market_v3_1",
		"gno.land/r/samcrew/memba_nft_market_v3_2",
		// Launchpad registry: CollectionCreated / Mint / MintPublic /
		// MintAllowlist / RoyaltySet all come from this realm.
		"gno.land/r/samcrew/memba_collections",
	}
	if !slices.Equal(watched, wantWatched) {
		t.Errorf("default watched realms = %v, want %v", watched, wantWatched)
	}

	saleVolume := splitOrigins(defaultNFTSaleVolumeRealms())
	wantSaleVolume := []string{
		"gno.land/r/samcrew/memba_nft_market_v3_1",
		"gno.land/r/samcrew/memba_nft_market_v3_2",
	}
	if !slices.Equal(saleVolume, wantSaleVolume) {
		t.Errorf("default sale-volume realms = %v, want %v", saleVolume, wantSaleVolume)
	}

	// The retired engine must never re-enter either default.
	if slices.Contains(watched, retiredV3) || slices.Contains(saleVolume, retiredV3) {
		t.Errorf("retired realm %s must not appear in the default sets", retiredV3)
	}
}

// fakeAttestationSvc records what configureAttestation installs.
type fakeAttestationSvc struct {
	signer   *attestation.Signer
	disabled attestation.State
	setCalls int
}

func (f *fakeAttestationSvc) SetAttestationSigner(s *attestation.Signer) { f.signer = s; f.setCalls++ }
func (f *fakeAttestationSvc) DisableAttestation(st attestation.State)    { f.disabled = st }

// O4 boot wiring: only a seed bound to GNO_CHAIN_ID installs a signer; the
// current prod shape (a Pearl-era seed with no QUEST_SIGNER_CHAIN_ID on
// gnoland-1) must end up disabled, and nothing here may exit the process.
func TestConfigureAttestation(t *testing.T) {
	const seed = "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
	cases := []struct {
		name        string
		env         map[string]string
		want        attestation.State
		wantSigner  bool
		wantDisable bool
	}{
		{"bound and matching", map[string]string{"MEMBA_ATTESTATION_SEED": seed, "QUEST_SIGNER_CHAIN_ID": "gnoland-1", "GNO_CHAIN_ID": "gnoland-1"}, attestation.StateEnabled, true, false},
		{"prod today: seed, no binding", map[string]string{"MEMBA_ATTESTATION_SEED": seed, "GNO_CHAIN_ID": "gnoland-1"}, attestation.StateDisabledUnbound, false, true},
		{"bound to pearl, running mainnet", map[string]string{"MEMBA_ATTESTATION_SEED": seed, "QUEST_SIGNER_CHAIN_ID": "pearl-1", "GNO_CHAIN_ID": "gnoland-1"}, attestation.StateDisabledChainMismatch, false, true},
		{"seed without chain", map[string]string{"MEMBA_ATTESTATION_SEED": seed, "QUEST_SIGNER_CHAIN_ID": "gnoland-1"}, attestation.StateDisabledNoRuntimeChain, false, true},
		{"invalid seed no longer exits", map[string]string{"MEMBA_ATTESTATION_SEED": "nope", "QUEST_SIGNER_CHAIN_ID": "gnoland-1", "GNO_CHAIN_ID": "gnoland-1"}, attestation.StateDisabledInvalidSeed, false, true},
		{"nothing configured", map[string]string{"GNO_CHAIN_ID": "gnoland-1"}, attestation.StateOff, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeAttestationSvc{}
			got := configureAttestation(svc, func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Fatalf("state = %s, want %s", got, tc.want)
			}
			if (svc.signer != nil) != tc.wantSigner {
				t.Fatalf("signer installed = %v, want %v", svc.signer != nil, tc.wantSigner)
			}
			if (svc.disabled != "") != tc.wantDisable || (tc.wantDisable && svc.disabled != tc.want) {
				t.Fatalf("disabled = %q, want disable=%v (%s)", svc.disabled, tc.wantDisable, tc.want)
			}
			if tc.wantSigner && svc.signer.ChainID() != "gnoland-1" {
				t.Fatalf("installed signer bound to %q", svc.signer.ChainID())
			}
			if v := testutil.ToFloat64(metrics.QuestAttestationSignerState.WithLabelValues(string(tc.want))); v != 1 {
				t.Fatalf("gauge for %s = %v, want 1", tc.want, v)
			}
			for _, st := range attestation.AllStates {
				if st != tc.want && testutil.ToFloat64(metrics.QuestAttestationSignerState.WithLabelValues(string(st))) != 0 {
					t.Fatalf("gauge for %s must be 0 when state is %s", st, tc.want)
				}
			}
		})
	}
}

// A refused watcher configuration must leave the enabled gauge at 1 with no reading
// series, which is what MembaLaunchpadWatcherDown pages on; off leaves the gauge at 0.
func TestStartLaunchpadWatcherFailsLoud(t *testing.T) {
	cases := []struct {
		name        string
		env         map[string]string
		wantStarted bool
		wantEnabled float64
	}{
		{"off", map[string]string{"LAUNCHPAD_WATCH_WEBHOOK_URL": "https://hook.example"}, false, 0},
		{"no webhook", map[string]string{"LAUNCHPAD_WATCH_ENABLED": "1", "GNO_CHAIN_ID": "gnoland-1"}, false, 1},
		{"bad offset", map[string]string{"LAUNCHPAD_WATCH_ENABLED": "1", "GNO_CHAIN_ID": "onyx-1", "LAUNCHPAD_WATCH_WEBHOOK_URL": "https://hook.example", "LAUNCHPAD_WATCH_INJECT_BALANCE_OFFSET": "x"}, false, 1},
		{"offset off rehearsal", map[string]string{"LAUNCHPAD_WATCH_ENABLED": "1", "GNO_CHAIN_ID": "gnoland-1", "LAUNCHPAD_WATCH_WEBHOOK_URL": "https://hook.example", "LAUNCHPAD_WATCH_INJECT_BALANCE_OFFSET": "-5"}, false, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metrics.LaunchpadWatcherEnabled.Set(0)
			metrics.LaunchpadLastStableReading.Reset()
			if got := startLaunchpadWatcher(t.Context(), nil, func(k string) string { return tc.env[k] }); got != tc.wantStarted {
				t.Fatalf("started = %v, want %v", got, tc.wantStarted)
			}
			if v := testutil.ToFloat64(metrics.LaunchpadWatcherEnabled); v != tc.wantEnabled {
				t.Fatalf("enabled gauge = %v, want %v", v, tc.wantEnabled)
			}
			if n := testutil.CollectAndCount(metrics.LaunchpadLastStableReading); n != 0 {
				t.Fatalf("a refused watcher exported %d reading series; the alert needs none", n)
			}
		})
	}
}

// A production server refuses to start when unsigned logins are allowed or
// ED25519_SEED is missing; off Fly (dev) both stay allowed.
func TestProductionConfigErrors(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	prod := func(over map[string]string) func(string) string {
		m := map[string]string{"FLY_APP_NAME": "memba-backend", "ED25519_SEED": strings.Repeat("ab", 32)}
		maps.Copy(m, over)
		return env(m)
	}
	has := func(errs []string, sub string) bool {
		return slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, sub) })
	}

	if errs := productionConfigErrors(prod(nil)); len(errs) != 0 {
		t.Fatalf("safe production config: want no error, got %v", errs)
	}
	for _, v := range []string{"1", "true", "TRUE"} {
		if errs := productionConfigErrors(prod(map[string]string{"MEMBA_ALLOW_UNSIGNED_AUTH": v})); !has(errs, "MEMBA_ALLOW_UNSIGNED_AUTH") {
			t.Fatalf("MEMBA_ALLOW_UNSIGNED_AUTH=%s in production must fail startup, got %v", v, errs)
		}
	}
	for _, v := range []string{"0", "false", ""} {
		if errs := productionConfigErrors(prod(map[string]string{"MEMBA_ALLOW_UNSIGNED_AUTH": v})); len(errs) != 0 {
			t.Fatalf("MEMBA_ALLOW_UNSIGNED_AUTH=%q must not fail startup, got %v", v, errs)
		}
	}
	if errs := productionConfigErrors(prod(map[string]string{"ED25519_SEED": ""})); !has(errs, "ED25519_SEED") {
		t.Fatalf("missing ED25519_SEED in production must fail startup, got %v", errs)
	}
	for _, v := range []string{"memba.club,localhost:5173", "LOCALHOST", "app.localhost:8080", "127.0.0.1:5173"} {
		if errs := productionConfigErrors(prod(map[string]string{"MEMBA_LOGIN_DOMAINS": v})); !has(errs, "MEMBA_LOGIN_DOMAINS") {
			t.Fatalf("MEMBA_LOGIN_DOMAINS=%q in production must fail startup, got %v", v, errs)
		}
	}
	for _, v := range []string{"", "memba.club", "memba.club,www.memba.club"} {
		if errs := productionConfigErrors(prod(map[string]string{"MEMBA_LOGIN_DOMAINS": v})); len(errs) != 0 {
			t.Fatalf("MEMBA_LOGIN_DOMAINS=%q must not fail startup, got %v", v, errs)
		}
	}
	if errs := productionConfigErrors(env(map[string]string{"MEMBA_ALLOW_UNSIGNED_AUTH": "1", "MEMBA_LOGIN_DOMAINS": "localhost:5173"})); len(errs) != 0 {
		t.Fatalf("off Fly (dev): unsigned auth and no seed stay allowed, got %v", errs)
	}
}

// MEMBA_ENV=production turns on every production gate FLY_APP_NAME turns on,
// so a host other than Fly never boots fail-open. FLY_APP_NAME alone and a dev
// environment (neither set) keep their behavior (TestProductionConfigErrors,
// TestValidateProductionConfig).
func TestProductionConfigErrors_MembaEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	has := func(errs []string, sub string) bool {
		return slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, sub) })
	}
	seed := strings.Repeat("ab", 32)

	if errs := productionConfigErrors(env(map[string]string{"MEMBA_ENV": "production", "ED25519_SEED": seed})); len(errs) != 0 {
		t.Fatalf("safe MEMBA_ENV=production config: want no error, got %v", errs)
	}
	if errs := productionConfigErrors(env(map[string]string{
		"MEMBA_ENV": "production", "ED25519_SEED": seed, "MEMBA_ALLOW_UNSIGNED_AUTH": "1",
	})); !has(errs, "MEMBA_ALLOW_UNSIGNED_AUTH") {
		t.Fatalf("MEMBA_ENV=production with unsigned auth must fail startup, got %v", errs)
	}
	if errs := productionConfigErrors(env(map[string]string{"MEMBA_ENV": "production"})); !has(errs, "ED25519_SEED") {
		t.Fatalf("MEMBA_ENV=production without ED25519_SEED must fail startup, got %v", errs)
	}
	if errs := productionConfigErrors(env(map[string]string{
		"MEMBA_ENV": "production", "ED25519_SEED": seed, "MEMBA_LOGIN_DOMAINS": "memba.club,localhost:5173",
	})); !has(errs, "localhost:5173") {
		t.Fatalf("MEMBA_ENV=production with a local login domain must fail startup, got %v", errs)
	}
	if errs := productionConfigErrors(env(map[string]string{
		"MEMBA_ENV": "production", "ED25519_SEED": seed, "MEMBA_IDP_ISSUER": "http://wallet-idp.example",
	})); !has(errs, "IdP: ") {
		t.Fatalf("MEMBA_ENV=production with an incomplete IdP must fail startup, got %v", errs)
	}
	// Any other MEMBA_ENV value is dev, as with MEMBA_ENV unset.
	if errs := productionConfigErrors(env(map[string]string{"MEMBA_ENV": "development", "MEMBA_ALLOW_UNSIGNED_AUTH": "1"})); len(errs) != 0 {
		t.Fatalf("MEMBA_ENV=development: want dev behavior, got %v", errs)
	}

	if warns := productionConfigWarnings(env(map[string]string{"MEMBA_ENV": "production"})); !has(warns, "METRICS_BEARER") || !has(warns, "QUEST_ADMIN_ADDRESSES") {
		t.Fatalf("MEMBA_ENV=production: want the production warnings, got %v", warns)
	}
	// A typo must not leave the checks off: an unknown value stops startup,
	// on Fly or not.
	for _, v := range []string{"prod", `"production"`, "staging"} {
		if errs := productionConfigErrors(env(map[string]string{"MEMBA_ENV": v})); !has(errs, "MEMBA_ENV") {
			t.Fatalf("MEMBA_ENV=%s must fail startup, got %v", v, errs)
		}
		if errs := productionConfigErrors(env(map[string]string{"MEMBA_ENV": v, "FLY_APP_NAME": "memba-backend", "ED25519_SEED": seed})); !has(errs, "MEMBA_ENV") {
			t.Fatalf("MEMBA_ENV=%s on Fly must fail startup, got %v", v, errs)
		}
	}
	if warns := productionConfigWarnings(env(nil)); len(warns) != 0 {
		t.Fatalf("dev: want no warnings, got %v", warns)
	}
	// FLY_APP_NAME wins over MEMBA_ENV=development, and says so.
	flyDev := env(map[string]string{"FLY_APP_NAME": "memba-backend", "MEMBA_ENV": "development", "ED25519_SEED": seed, "MEMBA_ALLOW_UNSIGNED_AUTH": "1"})
	if errs := productionConfigErrors(flyDev); !has(errs, "MEMBA_ALLOW_UNSIGNED_AUTH") {
		t.Fatalf("Fly with MEMBA_ENV=development must stay production, got %v", errs)
	}
	if warns := productionConfigWarnings(flyDev); !has(warns, "MEMBA_ENV=development is ignored") {
		t.Fatalf("Fly with MEMBA_ENV=development: want a warning, got %v", warns)
	}
	// Off Fly, production without TRUSTED_PROXY is warned about (rate limits
	// would key on the proxy address); on Fly or with the opt-in it is not.
	if warns := productionConfigWarnings(env(map[string]string{"MEMBA_ENV": "production"})); !has(warns, "TRUSTED_PROXY") {
		t.Fatalf("off Fly without TRUSTED_PROXY: want a warning, got %v", warns)
	}
	// A value that leaves proxy trust off (an explicit 0 or a typo) is warned
	// about too: the warning follows trustProxyFrom, not the variable's presence.
	for _, v := range []string{"0", "ture"} {
		if warns := productionConfigWarnings(env(map[string]string{"MEMBA_ENV": "production", "TRUSTED_PROXY": v})); !has(warns, "TRUSTED_PROXY") {
			t.Fatalf("off Fly with TRUSTED_PROXY=%q: want a warning, got %v", v, warns)
		}
	}
	if warns := productionConfigWarnings(env(map[string]string{"MEMBA_ENV": "production", "TRUSTED_PROXY": "1"})); has(warns, "TRUSTED_PROXY") {
		t.Fatalf("off Fly with TRUSTED_PROXY=1: no proxy warning wanted, got %v", warns)
	}
	if warns := productionConfigWarnings(env(map[string]string{"FLY_APP_NAME": "memba-backend"})); has(warns, "TRUSTED_PROXY") {
		t.Fatalf("on Fly: no proxy warning wanted, got %v", warns)
	}
}

// /metrics fails closed under MEMBA_ENV=production as it does on Fly.
func TestMetricsAuthMiddleware_MembaEnv(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	t.Setenv("METRICS_BEARER", "")
	t.Setenv("FLY_APP_NAME", "")
	t.Setenv("MEMBA_ENV", "production")
	rr := httptest.NewRecorder()
	metricsAuthMiddleware(ok).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("MEMBA_ENV=production, no bearer: want 503, got %d", rr.Code)
	}
}

// Proxy headers are trusted on Fly or with TRUSTED_PROXY, never because of
// MEMBA_ENV: off Fly a proxy is trusted only when the operator says so.
func TestTrustProxyFrom(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"dev", nil, false},
		{"Fly", map[string]string{"FLY_APP_NAME": "memba-backend"}, true},
		{"MEMBA_ENV alone", map[string]string{"MEMBA_ENV": "production"}, false},
		{"MEMBA_ENV and TRUSTED_PROXY", map[string]string{"MEMBA_ENV": "production", "TRUSTED_PROXY": "1"}, true},
		{"Fly with TRUSTED_PROXY=0", map[string]string{"FLY_APP_NAME": "memba-backend", "TRUSTED_PROXY": "0"}, false},
	}
	for _, c := range cases {
		if got := trustProxyFrom(env(c.env)); got != c.want {
			t.Fatalf("%s: trustProxyFrom = %v, want %v", c.name, got, c.want)
		}
	}
}
