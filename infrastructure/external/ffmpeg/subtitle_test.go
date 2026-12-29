package ffmpeg

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drama-generator/backend/pkg/logger"
)

func TestBuildSRT(t *testing.T) {
	got := BuildSRT([]SubtitleEntry{
		{StartSec: 0, EndSec: 4.5, Text: "Hello, brother."},
		{StartSec: 4.5, EndSec: 4.5, Text: "Skip zero duration"},
		{StartSec: 4.5, EndSec: 9.25, Text: "   "},
		{StartSec: 9.25, EndSec: 14.0, Text: "The starfruit tree belongs to you."},
	})

	want := "1\n00:00:00,000 --> 00:00:04,500\nHello, brother.\n\n2\n00:00:09,250 --> 00:00:14,000\nThe starfruit tree belongs to you.\n\n"
	if got != want {
		t.Fatalf("BuildSRT mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
}

func TestExtractLastFrameAndMixBGM(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}

	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "clip.mp4")
	bgmPath := filepath.Join(tmp, "bgm.mp3")
	framePath := filepath.Join(tmp, "last.jpg")
	mixedPath := filepath.Join(tmp, "mixed.mp4")

	// Synthetic video with dialogue-like sine tone (2s)
	cmdV := exec.Command("ffmpeg",
		"-f", "lavfi", "-i", "color=c=green:s=640x360:d=2:r=24",
		"-f", "lavfi", "-i", "sine=frequency=520:sample_rate=48000:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", videoPath)
	if out, err := cmdV.CombinedOutput(); err != nil {
		t.Fatalf("create synthetic video: %v (%s)", err, string(out))
	}

	// Synthetic BGM loop (1s)
	cmdB := exec.Command("ffmpeg",
		"-f", "lavfi", "-i", "sine=frequency=220:sample_rate=44100:duration=1",
		"-c:a", "libmp3lame", "-y", bgmPath)
	if out, err := cmdB.CombinedOutput(); err != nil {
		t.Fatalf("create synthetic bgm: %v (%s)", err, string(out))
	}

	ff := NewFFmpeg(logger.NewLogger(false))

	extracted, err := ff.ExtractLastFrame(videoPath, framePath)
	if err != nil {
		t.Fatalf("ExtractLastFrame failed: %v", err)
	}
	if !strings.HasSuffix(extracted, "last.jpg") {
		t.Fatalf("unexpected frame path: %s", extracted)
	}

	mixed, err := ff.MixBackgroundMusic(videoPath, bgmPath, mixedPath, 0.25)
	if err != nil {
		t.Fatalf("MixBackgroundMusic failed: %v", err)
	}
	if !ff.hasAudioStream(mixed) {
		t.Fatalf("expected mixed output to contain audio stream")
	}
	dur, err := ff.GetVideoDuration(mixed)
	if err != nil || dur < 1.8 || dur > 2.3 {
		t.Fatalf("expected mixed duration ~2.0s, got %.2fs (err=%v)", dur, err)
	}
}

func TestCheckAudioWaveform(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}

	tmp := t.TempDir()
	fullAudio := filepath.Join(tmp, "full.mp4")
	dropAudio := filepath.Join(tmp, "drop.mp4")

	// Healthy clip: 2s full tone
	cmd1 := exec.Command("ffmpeg",
		"-f", "lavfi", "-i", "color=c=white:s=360x640:d=2:r=24",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", fullAudio)
	if out, err := cmd1.CombinedOutput(); err != nil {
		t.Fatalf("create healthy clip: %v (%s)", err, string(out))
	}

	// Broken clip: 1s tone followed by 2s silence (mimics amix dropout bug)
	cmd2 := exec.Command("ffmpeg",
		"-f", "lavfi", "-i", "color=c=black:s=360x640:d=3:r=24",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-af", "apad=whole_dur=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", "-y", dropAudio)
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("create drop clip: %v (%s)", err, string(out))
	}

	ff := NewFFmpeg(logger.NewLogger(false))

	r1, err := ff.CheckAudioWaveform(fullAudio)
	if err != nil {
		t.Fatalf("CheckAudioWaveform full failed: %v", err)
	}
	if !r1.Healthy || !r1.HasAudio || r1.HasTrailingDrop || r1.AudioCoveragePct < 90 {
		t.Fatalf("expected healthy clip, got %+v", r1)
	}

	r2, err := ff.CheckAudioWaveform(dropAudio)
	if err != nil {
		t.Fatalf("CheckAudioWaveform drop failed: %v", err)
	}
	if r2.Healthy || !r2.HasTrailingDrop {
		t.Fatalf("expected trailing dropout detected, got %+v", r2)
	}
}
