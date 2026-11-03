package live

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveRoomMapsShortIDAndFlags(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "123" {
			t.Errorf("room query = %q", r.URL.Query().Get("id"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 0,
			"data": {
				"room_id": 456,
				"short_id": 123,
				"uid": 789,
				"live_status": 1,
				"is_hidden": true,
				"is_locked": false,
				"encrypted": false,
				"pwd_verified": false
			}
		}`))
	}))
	defer server.Close()

	info, err := ResolveRoom(context.Background(), server.Client(), server.URL, "123")
	if err != nil {
		t.Fatal(err)
	}
	if info.RoomID != 456 || info.ShortID != 123 || info.AnchorUID != 789 {
		t.Fatalf("unexpected room info: %+v", info)
	}
	if info.LiveStatus != 1 || !info.IsHidden {
		t.Fatalf("room flags not parsed: %+v", info)
	}
}

func TestResolveRoomRejectsEncryptedRoomWithoutLeakingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"code": 0,
			"data": {
				"room_id": 456,
				"short_id": 0,
				"uid": 789,
				"encrypted": true,
				"pwd_verified": false
			}
		}`))
	}))
	defer server.Close()

	_, err := ResolveRoom(context.Background(), server.Client(), server.URL, "123")
	var liveErr *LiveError
	if !errors.As(err, &liveErr) || liveErr.Code != CodeRoomEncrypted {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), server.URL) || strings.Contains(err.Error(), "pwd") {
		t.Fatalf("unsafe room error: %v", err)
	}
}
