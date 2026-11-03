package live

import (
	"net/url"
	"testing"
)

func TestWbiGoldenVector(t *testing.T) {
	mixinKey, err := BuildMixinKey(
		"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
		"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png",
	)
	if err != nil {
		t.Fatal(err)
	}
	if mixinKey != "ea1db124af3c7062474693fa704f4ff8" {
		t.Fatalf("mixin key = %s", mixinKey)
	}

	params := url.Values{"type": {"0"}, "id": {"456"}}
	signed, err := SignWbi(params, mixinKey, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	if signed.Get("wts") != "1700000000" {
		t.Fatalf("wts = %s", signed.Get("wts"))
	}
	if signed.Get("w_rid") != "16c972b56a1511bd89f23597a46ae8ed" {
		t.Fatalf("w_rid = %s", signed.Get("w_rid"))
	}
	if params.Get("wts") != "" || params.Get("w_rid") != "" {
		t.Fatal("SignWbi mutated input values")
	}
}

func TestWbiRejectsInvalidMaterial(t *testing.T) {
	if _, err := BuildMixinKey("bad", "bad"); err == nil {
		t.Fatal("invalid image URLs accepted")
	}
	if _, err := SignWbi(url.Values{}, "short", 1700000000); err == nil {
		t.Fatal("invalid mixin key accepted")
	}
}
