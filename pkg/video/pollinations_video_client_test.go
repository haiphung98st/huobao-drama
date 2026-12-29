package video

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPollinationsVideoClientUploadsAndGenerates(t *testing.T) {
	var gotAuth string
	var gotImage string
	var gotRefs string
	var gotDuration string
	var gotAspect string
	var gotAudio string
	var uploadedFile bool

	mediaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/upload" {
			if r.Header.Get("Authorization") != "Bearer sk_test" {
				t.Errorf("unexpected upload auth header: %q", r.Header.Get("Authorization"))
			}
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				t.Errorf("parse multipart failed: %v", err)
			}
			if _, _, err := r.FormFile("file"); err != nil {
				t.Errorf("missing multipart file field: %v", err)
			} else {
				uploadedFile = true
			}
			json.NewEncoder(w).Encode(map[string]string{
				"id":  "hash-1",
				"url": "https://media.pollinations.ai/hash-1",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mediaServer.Close()

	genServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		q := r.URL.Query()
		gotImage = q.Get("image")
		gotRefs = q.Get("reference_images")
		gotDuration = q.Get("duration")
		gotAspect = q.Get("aspectRatio")
		gotAudio = q.Get("audio")
		w.Header().Set("Content-Type", "video/mp4")
		w.Write([]byte("fake-pollinations-mp4"))
	}))
	defer genServer.Close()

	storageDir := t.TempDir()
	client := NewPollinationsVideoClient(genServer.URL, "sk_test", "alibaba/wan-2.2-fast", storageDir)
	client.MediaBaseURL = mediaServer.URL

	tinyPNGDataURI := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	res, err := client.GenerateVideo(
		tinyPNGDataURI,
		"sunset over ocean",
		WithDuration(5),
		WithAspectRatio("16:9"),
		WithGenerateAudio(true),
		WithReferenceImages([]string{"https://example.com/ref1.png"}),
	)
	if err != nil {
		t.Fatalf("GenerateVideo failed: %v", err)
	}
	if !uploadedFile {
		t.Fatalf("expected base64 image to be uploaded to media storage")
	}
	if gotAuth != "Bearer sk_test" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	if gotImage != "https://media.pollinations.ai/hash-1" {
		t.Fatalf("unexpected image param: %q", gotImage)
	}
	if gotRefs != "https://example.com/ref1.png" {
		t.Fatalf("unexpected reference_images param: %q", gotRefs)
	}
	if gotDuration != "5" || gotAspect != "16:9" || gotAudio != "true" {
		t.Fatalf("unexpected duration/aspectRatio/audio: %q / %q / %q", gotDuration, gotAspect, gotAudio)
	}
	if !res.Completed || !strings.HasPrefix(res.VideoURL, "videos/pollinations_") {
		t.Fatalf("unexpected result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(storageDir, res.VideoURL)); err != nil {
		t.Fatalf("expected saved video file: %v", err)
	}
}
