package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/db"
)

type fakeClaimer struct {
	address, chainID string
	err              error
	gotToken         string
	gotLifetime      time.Duration
	// skipCheck ignores checkChain, as a claimer that forgot it would.
	skipCheck bool
	claimed   bool
}

func (f *fakeClaimer) ClaimWalletSession(_ context.Context, token string, lifetime time.Duration, checkChain func(string) error) (string, string, error) {
	f.gotToken, f.gotLifetime = token, lifetime
	if f.err != nil {
		return "", "", f.err
	}
	if !f.skipCheck {
		if err := checkChain(f.chainID); err != nil {
			return "", "", err
		}
	}
	f.claimed = true
	return f.address, f.chainID, nil
}

func walletSessionService(t *testing.T) *MultisigService {
	t.Helper()
	t.Setenv("GNO_CHAIN_ID", "gnoland-1")
	t.Setenv("MEMBA_ACCEPTED_CHAIN_IDS", "gnoland-1")
	t.Setenv("ED25519_SEED", strings.Repeat("00", 32))
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatal(err)
	}
	svc, err := NewMultisigService(database)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func exchangeWalletSession(svc *MultisigService, token string) (*membav1.Token, error) {
	resp, err := svc.GetWalletSessionToken(context.Background(), connect.NewRequest(&membav1.GetWalletSessionTokenRequest{KeycloakIdToken: token}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetAuthToken(), nil
}

func TestGetWalletSessionToken(t *testing.T) {
	const addr = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"
	svc := walletSessionService(t)
	if _, err := exchangeWalletSession(svc, "x"); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("off: want unimplemented, got %v", err)
	}

	claimer := &fakeClaimer{address: addr, chainID: "gnoland-1"}
	svc.SetWalletSessions(claimer)
	token, err := exchangeWalletSession(svc, "kc-id-token")
	if err != nil {
		t.Fatal(err)
	}
	if claimer.gotToken != "kc-id-token" || claimer.gotLifetime != auth.DefaultTokenDuration {
		t.Fatalf("claimer got %q, %s", claimer.gotToken, claimer.gotLifetime)
	}
	if got, err := svc.authenticate(token); err != nil || got != addr || token.GetChainId() != "gnoland-1" {
		t.Fatalf("minted token: %s %v", got, err)
	}

	cases := map[string]struct {
		err       error
		chain     string
		skipCheck bool
		want      connect.Code
	}{
		"refused":                {fmt.Errorf("%w: expired", auth.ErrWalletSessionRefused), "gnoland-1", false, connect.CodePermissionDenied},
		"realm unavailable":      {fmt.Errorf("%w: discovery", auth.ErrWalletSessionUnavailable), "gnoland-1", false, connect.CodeUnavailable},
		"store failure":          {errors.New("database is locked"), "gnoland-1", false, connect.CodeInternal},
		"chain no longer served": {nil, "test13", false, connect.CodePermissionDenied},
		"EVM chain":              {nil, "eip155:1", false, connect.CodePermissionDenied},
		"chain past the claimer": {nil, "test13", true, connect.CodePermissionDenied},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			claimer := &fakeClaimer{address: addr, chainID: c.chain, err: c.err, skipCheck: c.skipCheck}
			svc.SetWalletSessions(claimer)
			token, err := exchangeWalletSession(svc, "kc-id-token")
			if token != nil || connect.CodeOf(err) != c.want {
				t.Fatalf("want %v and no token, got %v", c.want, err)
			}
			if claimer.claimed && !c.skipCheck {
				t.Fatal("the session was spent before its chain was checked")
			}
			var ce *connect.Error
			if errors.As(err, &ce) && c.err != nil && ce.Message() != "" {
				t.Fatalf("error detail on the wire: %q", ce.Message())
			}
		})
	}
}
