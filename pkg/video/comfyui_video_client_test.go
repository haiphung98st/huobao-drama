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

func TestComfyUIVideoClientFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/prompt":
			json.NewEncoder(w).Encode(map[string]interface{}{
				"prompt_id": "prompt-abc",
			})
		case r.Method == "GET" && r.URL.Path == "/history/prompt-abc":
			json.NewEncoder(w).Encode(map[string]interface{}{
				"prompt-abc": map[string]interface{}{
					"status": map[string]interface{}{
						"status_str": "success",
						"completed":  true,
					},
					"outputs": map[string]interface{}{
						"9": map[string]interface{}{
							"gifs": []map[string]string{
								{"filename": "out.mp4", "subfolder": "", "type": "output"},
							},
						},
					},
				},
			})
		case r.Method == "GET" && r.URL.Path == "/view":
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte("fake-mp4-data"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	storageDir := t.TempDir()
	wf := `{"1":{"inputs":{"text":"{{PROMPT}}","seed":{{SEED}},"width":{{WIDTH}},"height":{{HEIGHT}}}}}`
	client := NewComfyUIVideoClient(server.URL, "", "wan2.1", storageDir, wf)

	res, err := client.GenerateVideo("", "ocean waves", WithAspectRatio("16:9"), WithSeed(42))
	if err != nil {
		t.Fatalf("GenerateVideo failed: %v", err)
	}
	if res.TaskID != "prompt-abc" {
		t.Fatalf("unexpected taskID: %q", res.TaskID)
	}

	status, err := client.GetTaskStatus(res.TaskID)
	if err != nil {
		t.Fatalf("GetTaskStatus failed: %v", err)
	}
	if !status.Completed || !strings.HasPrefix(status.VideoURL, "videos/comfyui_") {
		t.Fatalf("unexpected status: %+v", status)
	}

	savedPath := filepath.Join(storageDir, status.VideoURL)
	content, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("expected saved video file at %s: %v", savedPath, err)
	}
	if string(content) != "fake-mp4-data" {
		t.Fatalf("unexpected video bytes: %q", string(content))
	}
}
