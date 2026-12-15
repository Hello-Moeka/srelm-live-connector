package updater

import (
	"context"
	"testing"
)

func TestSolveAndVerifyPoW(t *testing.T) {
	nonce := "mK8xPtestNonce123"
	asset := "base:1.2.11"
	difficulty := 12

	sol, err := SolvePoW(context.Background(), nonce, asset, difficulty)
	if err != nil {
		t.Fatalf("SolvePoW failed: %v", err)
	}
	if !VerifyPoW(nonce, asset, sol, difficulty) {
		t.Fatalf("VerifyPoW rejected valid solution %q", sol)
	}
	if VerifyPoW(nonce, "plugin:other:1.0.0", sol, difficulty) {
		t.Fatal("VerifyPoW must bind to asset")
	}
	if VerifyPoW(nonce, asset, sol, 31) {
		// 极小概率偶然满足 31 bit，通常必为 false；主要检查边界 0 与 33 拒绝
	}
	if VerifyPoW(nonce, asset, sol, 0) || VerifyPoW(nonce, asset, sol, 33) {
		t.Fatal("VerifyPoW must reject invalid difficulty")
	}
}

func TestSolvePoWCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SolvePoW(ctx, "nonce", "base:1.2.11", 28); err == nil {
		t.Fatal("expected cancellation error")
	}
}
