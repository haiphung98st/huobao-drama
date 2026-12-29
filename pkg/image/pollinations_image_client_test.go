package image

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPollinationsImageClientWithReferenceImages(t *testing.T) {
	var gotAuth string
	var gotImage string
	var uploaded bool

	mediaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/upload" {
			uploaded = true
			json.NewEncoder(w).Encode(map[string]string{
				"id":  "char-1",
				"url": "https://media.pollinations.ai/char-1",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mediaServer.Close()

	genServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotImage = r.URL.Query().Get("image")
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("fake-png"))
	}))
	defer genServer.Close()

	client := NewPollinationsImageClient(genServer.URL, "sk_test", "qwen/qwen-image-2.1-turbo")
	client.MediaBaseURL = mediaServer.URL

	tinyPNG := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	res, err := client.GenerateImage("close-up portrait", WithSize("1024x576"), WithReferenceImages([]string{tinyPNG}))
	if err != nil {
		t.Fatalf("GenerateImage failed: %v", err)
	}
	defer os.Remove(strings.TrimPrefix(res.ImageURL, "file://"))

	if !uploaded {
		t.Fatalf("expected reference image upload")
	}
	if gotAuth != "Bearer sk_test" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	if gotImage != "https://media.pollinations.ai/char-1" {
		t.Fatalf("unexpected image query param: %q", gotImage)
	}
}
