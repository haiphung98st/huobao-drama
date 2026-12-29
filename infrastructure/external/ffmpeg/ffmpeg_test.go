package ffmpeg

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drama-generator/backend/pkg/logger"
)

func TestMergeVideosNormalizesMixedClips(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	tmp := t.TempDir()
	silentClip := filepath.Join(tmp, "silent.mp4")
	audioClip := filepath.Join(tmp, "audio.mp4")
	outClip := filepath.Join(tmp, "merged.mp4")

	// Clip 1: 640x360, 30fps, no audio, 1s
	cmd1 := exec.Command("ffmpeg", "-f", "lavfi", "-i", "color=c=blue:s=640x360:d=1:r=30",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", silentClip)
	if out, err := cmd1.CombinedOutput(); err != nil {
		t.Fatalf("failed to create silent clip: %v (%s)", err, string(out))
	}

	// Clip 2: 853x480 (odd width to test even-dimension rounding), 25fps, 44.1kHz mono audio, 1s
	cmd2 := exec.Command("ffmpeg",
		"-f", "lavfi", "-i", "color=c=red:s=854x480:d=1:r=25",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ac", "1", "-y", audioClip)
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("failed to create audio clip: %v (%s)", err, string(out))
	}

	log := logger.NewLogger(false)
	ff := NewFFmpeg(log)
	merged, err := ff.MergeVideos(&MergeOptions{
		OutputPath: outClip,
		Clips: []VideoClip{
			{URL: silentClip, Duration: 1},
			{URL: audioClip, Duration: 1},
		},
	})
	if err != nil {
		t.Fatalf("MergeVideos failed: %v", err)
	}
	if !ff.hasAudioStream(merged) {
		t.Fatalf("expected merged video to include normalized audio stream")
	}

	w, h := ff.getVideoResolution(merged)
	if w != 854 || h != 480 {
		t.Fatalf("expected merged resolution 854x480, got %dx%d", w, h)
	}

	probe := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=sample_rate,channels", "-of", "default=noprint_wrappers=1:nokey=1", merged)
	out, err := probe.Output()
	if err != nil {
		t.Fatalf("ffprobe failed: %v", err)
	}
	lines := strings.Fields(string(out))
	if len(lines) < 2 || lines[0] != "48000" || lines[1] != "2" {
		t.Fatalf("expected 48000Hz stereo audio, got %q", string(out))
	}

	dur, err := ff.GetVideoDuration(merged)
	if err != nil || dur < 1.8 || dur > 2.3 {
		t.Fatalf("expected merged duration ~2.0s, got %.2fs (err=%v)", dur, err)
	}
}
