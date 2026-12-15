package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientFetchManifestETagAnd304(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	raw := signTestManifest(t, "k1", priv, validTestPayload())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/apps/srelm/manifest.json" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write(raw)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{
		BaseURL:    srv.URL,
		PublicKeys: map[string]ed25519.PublicKey{"k1": pub},
		HTTPClient: srv.Client(),
	})

	res1, err := client.FetchManifest(context.Background(), "", "")
	if err != nil {
		t.Fatalf("FetchManifest failed: %v", err)
	}
	if res1.NotModified || res1.ETag != `"v1"` || res1.Payload.Base.Version != "1.2.11" {
		t.Fatalf("unexpected manifest result: %+v", res1)
	}

	res2, err := client.FetchManifest(context.Background(), res1.ETag, res1.Payload.GeneratedAt)
	if err != nil {
		t.Fatalf("FetchManifest 304 failed: %v", err)
	}
	if !res2.NotModified {
		t.Fatal("expected NotModified=true on matching ETag")
	}
}

func TestClientDownloadPrimaryWithRangeResume(t *testing.T) {
	content := []byte(strings.Repeat("SRELM-UPDATE-DATA-", 256))
	sum := sha256.Sum256(content)
	shaHex := hex.EncodeToString(sum[:])

	var dlCalls atomic.Int32
	var gotTicketReq ticketRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/challenge":
			if r.URL.Query().Get("app") != "srelm" || r.URL.Query().Get("asset") != "base:1.2.11" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(challengeResponse{
				ChallengeID: "chg_1",
				App:         "srelm",
				Asset:       "base:1.2.11",
				Channel:     "stable",
				Nonce:       "nonce123",
				Difficulty:  8,
			})
		case "/v1/ticket":
			if err := json.NewDecoder(r.Body).Decode(&gotTicketReq); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !VerifyPoW("nonce123", gotTicketReq.Asset, gotTicketReq.Solution, 8) {
				http.Error(w, "invalid pow", http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(ticketResponse{
				DownloadURL: "/v1/download?ticket=t1",
				ExpiresIn:   60,
				MaxUses:     3,
			})
		case "/v1/download":
			if r.URL.Query().Get("ticket") != "t1" {
				http.Error(w, "bad ticket", http.StatusForbidden)
				return
			}
			call := dlCalls.Add(1)
			if call == 1 {
				// 第一次故意只发送一半并断流，触发第二次 Range 断点续传
				half := len(content) / 2
				w.Header().Set("Content-Length", strconv.Itoa(len(content)))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(content[:half])
				return
			}
			rng := r.Header.Get("Range")
			half := len(content) / 2
			wantRange := fmt.Sprintf("bytes=%d-", half)
			if rng != wantRange {
				http.Error(w, "unexpected range: "+rng, http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", half, len(content)-1, len(content)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(content[half:])
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	client := NewClient(ClientOptions{
		BaseURL:       srv.URL,
		PublicKeys:    map[string]ed25519.PublicKey{"k1": pub},
		HTTPClient:    srv.Client(),
		AllowFallback: true,
	})

	cacheDir := filepath.Join(t.TempDir(), "cache")
	asset := AssetSpec{
		Target:   "base",
		AssetID:  "base:1.2.11",
		Filename: "srelm-base.zip",
		Size:     int64(len(content)),
		SHA256:   shaHex,
	}

	gotPath, source, err := client.DownloadAsset(context.Background(), asset, "1.2.10", cacheDir, nil)
	if err != nil {
		t.Fatalf("DownloadAsset failed: %v", err)
	}
	if source != "primary" {
		t.Fatalf("source = %q, want primary", source)
	}
	if gotTicketReq.App != "srelm" || gotTicketReq.Channel != "stable" {
		t.Fatalf("ticket request missing app/channel: %+v", gotTicketReq)
	}
	gotData, err := os.ReadFile(gotPath)
	if err != nil || string(gotData) != string(content) {
		t.Fatalf("downloaded file mismatch, err=%v", err)
	}

	// 第二次调用应直接命中本地已校验缓存
	_, source2, err := client.DownloadAsset(context.Background(), asset, "1.2.10", cacheDir, nil)
	if err != nil || source2 != "cache" {
		t.Fatalf("expected cache hit, got source=%q err=%v", source2, err)
	}
}

func TestClientDownloadFallbackOn429AndRejectsBadSHA(t *testing.T) {
	content := []byte("FALLBACK-ZIP-BYTES-1234567890")
	sum := sha256.Sum256(content)
	shaHex := hex.EncodeToString(sum[:])

	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/challenge":
			_ = json.NewEncoder(w).Encode(challengeResponse{
				ChallengeID: "chg_2",
				Nonce:       "nonce429",
				Difficulty:  8,
			})
		case "/v1/ticket":
			w.Header().Set("Retry-After", "30")
			w.Header().Set("X-Fallback-Allowed", "1")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	}))
	defer primary.Close()

	fallbackTLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer fallbackTLS.Close()

	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	client := NewClient(ClientOptions{
		BaseURL:       primary.URL,
		PublicKeys:    map[string]ed25519.PublicKey{"k1": pub},
		HTTPClient:    fallbackTLS.Client(),
		AllowFallback: true,
	})

	cacheDir := filepath.Join(t.TempDir(), "cache")
	asset := AssetSpec{
		Target:       "pluginA",
		AssetID:      "plugin:a:1.0.1",
		Filename:     "plugin-a.zip",
		Size:         int64(len(content)),
		SHA256:       shaHex,
		FallbackURLs: []string{fallbackTLS.URL + "/plugin-a.zip"},
	}

	gotPath, source, err := client.DownloadAsset(context.Background(), asset, "1.2.10", cacheDir, nil)
	if err != nil {
		t.Fatalf("fallback download failed: %v", err)
	}
	if source != "fallback" {
		t.Fatalf("source = %q, want fallback", source)
	}
	b, _ := os.ReadFile(gotPath)
	if string(b) != string(content) {
		t.Fatal("fallback content mismatch")
	}

	// SHA 不匹配必须报错并清理
	badAsset := asset
	badAsset.Filename = "bad.zip"
	badAsset.SHA256 = strings.Repeat("0", 64)
	if _, _, err := client.DownloadAsset(context.Background(), badAsset, "1.2.10", cacheDir, nil); err == nil {
		t.Fatal("expected sha256 mismatch error")
	}
}
