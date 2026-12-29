package video

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFalVideoClientFlow(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Key test-fal-key" {
			t.Errorf("unexpected Authorization header: %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/fal-ai/wan/v2.1/text-to-video":
			json.NewEncoder(w).Encode(map[string]string{
				"request_id":   "req-123",
				"status_url":   server.URL + "/status/req-123",
				"response_url": server.URL + "/result/req-123",
			})
		case r.Method == "GET" && r.URL.Path == "/status/req-123":
			json.NewEncoder(w).Encode(map[string]string{
				"status": "COMPLETED",
			})
		case r.Method == "GET" && r.URL.Path == "/result/req-123":
			json.NewEncoder(w).Encode(map[string]interface{}{
				"video": map[string]interface{}{
					"url":    "https://cdn.fal.ai/video.mp4",
					"width":  1280,
					"height": 720,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewFalVideoClient(server.URL, "test-fal-key", "fal-ai/wan/v2.1/text-to-video")
	res, err := client.GenerateVideo("", "a dramatic sunrise", WithAspectRatio("16:9"), WithDuration(5))
	if err != nil {
		t.Fatalf("GenerateVideo failed: %v", err)
	}
	if !strings.Contains(res.TaskID, "/status/req-123|") {
		t.Fatalf("unexpected taskID: %q", res.TaskID)
	}

	status, err := client.GetTaskStatus(res.TaskID)
	if err != nil {
		t.Fatalf("GetTaskStatus failed: %v", err)
	}
	if !status.Completed || status.VideoURL != "https://cdn.fal.ai/video.mp4" {
		t.Fatalf("unexpected completed status: %+v", status)
	}
}
