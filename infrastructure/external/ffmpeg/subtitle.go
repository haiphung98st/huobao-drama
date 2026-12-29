package ffmpeg

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SubtitleEntry represents one dialogue/narration cue for SRT generation.
type SubtitleEntry struct {
	StartSec float64
	EndSec   float64
	Text     string
}

// BuildSRT formats subtitle entries into standard UTF-8 SubRip (.srt) content.
func BuildSRT(entries []SubtitleEntry) string {
	var b strings.Builder
	idx := 1
	for _, e := range entries {
		text := strings.TrimSpace(e.Text)
		if text == "" || e.EndSec <= e.StartSec {
			continue
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n",
			idx,
			formatSRTTime(e.StartSec),
			formatSRTTime(e.EndSec),
			text,
		)
		idx++
	}
	return b.String()
}

func formatSRTTime(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	totalMs := int64(seconds*1000 + 0.5)
	h := totalMs / 3600000
	totalMs %= 3600000
	m := totalMs / 60000
	totalMs %= 60000
	s := totalMs / 1000
	ms := totalMs % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// ExtractLastFrame saves the final frame of a video as a JPEG/PNG image
// so shot N+1 can chain seamlessly from shot N.
func (f *FFmpeg) ExtractLastFrame(videoPath, outputPath string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}

	cmd := exec.Command("ffmpeg",
		"-sseof", "-0.2",
		"-i", videoPath,
		"-update", "1",
		"-frames:v", "1",
		"-q:v", "2",
		"-y",
		outputPath,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("extract last frame failed: %w, output: %s", err, string(output))
	}
	if _, err := os.Stat(outputPath); err != nil {
		return "", fmt.Errorf("last frame image was not created: %w", err)
	}
	return outputPath, nil
}

// MixBackgroundMusic layers a looping BGM track underneath a video.
// When the video already has dialogue/SFX audio, sidechain compression ducks the BGM
// automatically whenever foreground audio speaks.
func (f *FFmpeg) MixBackgroundMusic(videoPath, bgmPath, outputPath string, bgmVolume float64) (string, error) {
	if bgmVolume <= 0 || bgmVolume > 1.0 {
		bgmVolume = 0.25
	}
	dur, err := f.GetVideoDuration(videoPath)
	if err != nil || dur <= 0 {
		return "", fmt.Errorf("get video duration: %w", err)
	}
	fadeOutStart := dur - 2.0
	if fadeOutStart < 0 {
		fadeOutStart = 0
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}

	var filter string
	if f.hasAudioStream(videoPath) {
		filter = fmt.Sprintf(
			"[0:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,asplit=2[fg][sc];"+
				"[1:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,volume=%.2f,afade=t=in:st=0:d=1.5,afade=t=out:st=%.2f:d=2.0,atrim=0:%.3f[bgm];"+
				"[bgm][sc]sidechaincompress=threshold=0.04:ratio=6:attack=20:release=300[ducked];"+
				"[fg][ducked]amix=inputs=2:duration=first:dropout_transition=2,loudnorm=I=-16:TP=-1.5:LRA=11[outa]",
			bgmVolume, fadeOutStart, dur,
		)
	} else {
		filter = fmt.Sprintf(
			"[1:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,volume=%.2f,afade=t=in:st=0:d=1.5,afade=t=out:st=%.2f:d=2.0,atrim=0:%.3f,loudnorm=I=-16:TP=-1.5:LRA=11[outa]",
			bgmVolume, fadeOutStart, dur,
		)
	}

	cmd := exec.Command("ffmpeg",
		"-i", videoPath,
		"-stream_loop", "-1",
		"-i", bgmPath,
		"-filter_complex", filter,
		"-map", "0:v:0",
		"-map", "[outa]",
		"-c:v", "copy",
		"-c:a", "aac",
		"-b:a", "192k",
		"-ar", "48000",
		"-ac", "2",
		"-movflags", "+faststart",
		"-shortest",
		"-y",
		outputPath,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("mix background music failed: %w, output: %s", err, string(output))
	}
	return outputPath, nil
}

// AudioWaveformReport summarizes audio coverage and loudness across an exported MP4.
type AudioWaveformReport struct {
	HasAudio          bool      `json:"has_audio"`
	DurationSec       float64   `json:"duration_sec"`
	MeanVolumeDB      float64   `json:"mean_volume_db"`
	MaxVolumeDB       float64   `json:"max_volume_db"`
	SilenceSpansSec   []float64 `json:"silence_spans_sec,omitempty"`
	TotalSilenceSec   float64   `json:"total_silence_sec"`
	AudioCoveragePct  float64   `json:"audio_coverage_pct"`
	HasLeadingSilence bool      `json:"has_leading_silence"`
	HasTrailingDrop   bool      `json:"has_trailing_drop"`
	Healthy           bool      `json:"healthy"`
}

// CheckAudioWaveform inspects an MP4's audio stream with volumedetect + silencedetect
// to catch silent-after-2s dropouts or missing audio before publishing.
func (f *FFmpeg) CheckAudioWaveform(videoPath string) (*AudioWaveformReport, error) {
	dur, err := f.GetVideoDuration(videoPath)
	if err != nil || dur <= 0 {
		return nil, fmt.Errorf("get video duration: %w", err)
	}

	report := &AudioWaveformReport{
		HasAudio:    f.hasAudioStream(videoPath),
		DurationSec: dur,
	}
	if !report.HasAudio {
		return report, nil
	}

	cmd := exec.Command("ffmpeg",
		"-i", videoPath,
		"-af", "silencedetect=noise=-45dB:d=0.5,volumedetect",
		"-f", "null",
		"-",
	)
	outputBytes, _ := cmd.CombinedOutput()
	out := string(outputBytes)

	var currentStart float64 = -1
	for _, line := range strings.Split(out, "\n") {
		if idx := strings.Index(line, "mean_volume:"); idx != -1 {
			fmt.Sscanf(line[idx:], "mean_volume: %f dB", &report.MeanVolumeDB)
		}
		if idx := strings.Index(line, "max_volume:"); idx != -1 {
			fmt.Sscanf(line[idx:], "max_volume: %f dB", &report.MaxVolumeDB)
		}
		if idx := strings.Index(line, "silence_start:"); idx != -1 {
			var st float64
			if _, err := fmt.Sscanf(line[idx:], "silence_start: %f", &st); err == nil {
				currentStart = st
				if st < 0.25 {
					report.HasLeadingSilence = true
				}
			}
		}
		if idx := strings.Index(line, "silence_end:"); idx != -1 {
			var en, sd float64
			if _, err := fmt.Sscanf(line[idx:], "silence_end: %f | silence_duration: %f", &en, &sd); err == nil {
				report.SilenceSpansSec = append(report.SilenceSpansSec, sd)
				report.TotalSilenceSec += sd
				if en >= dur-0.25 {
					report.HasTrailingDrop = true
				}
				currentStart = -1
			}
		}
	}
	if currentStart >= 0 && currentStart < dur {
		span := dur - currentStart
		report.SilenceSpansSec = append(report.SilenceSpansSec, span)
		report.TotalSilenceSec += span
		report.HasTrailingDrop = true
	}

	active := dur - report.TotalSilenceSec
	if active < 0 {
		active = 0
	}
	report.AudioCoveragePct = (active / dur) * 100.0
	report.Healthy = report.HasAudio && !report.HasTrailingDrop && report.AudioCoveragePct >= 70.0 && report.MaxVolumeDB > -35.0
	return report, nil
}
