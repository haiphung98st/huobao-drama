package tts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestOpenAITTSClientSynthesize(t *testing.T) {
	var gotAuth string
	var gotPath string
	var gotPayload map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("fake-mp3-bytes"))
	}))
	defer srv.Close()

	client := NewOpenAITTSClient(srv.URL, "test-key", "tts-1-hd", "nova", t.TempDir())
	outPath, err := client.Synthesize("Hello, world!", WithVoice("onyx"), WithSpeed(1.1))
	if err != nil {
		t.Fatalf("Synthesize failed: %v", err)
	}

	if gotPath != "/audio/speech" {
		t.Fatalf("expected /audio/speech, got %s", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	if gotPayload["voice"] != "onyx" {
		t.Fatalf("expected voice onyx, got %v", gotPayload["voice"])
	}
	if !strings.HasSuffix(outPath, ".mp3") {
		t.Fatalf("expected .mp3 output, got %s", outPath)
	}
	data, err := os.ReadFile(outPath)
	if err != nil || string(data) != "fake-mp3-bytes" {
		t.Fatalf("unexpected audio output: %q (err=%v)", string(data), err)
	}
}
