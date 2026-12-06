package attestation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDstackClientHonorsTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"quote":"quote","event_log":"[]"}`))
	}))
	t.Cleanup(server.Close)

	start := time.Now()
	client := NewDstackClient(server.URL, 20*time.Millisecond)
	_, err := client.GetQuote(context.Background(), []byte{1})
	if err == nil {
		t.Fatal("GetQuote succeeded after the configured timeout")
	}
	if elapsed := time.Since(start); elapsed >= 200*time.Millisecond {
		t.Fatalf("GetQuote took %s, want it to honor the 20ms timeout", elapsed)
	}
}
