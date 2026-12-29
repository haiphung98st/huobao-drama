package tts

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// VoicePreset defines a Vietnamese Edge TTS voice configuration.
type VoicePreset struct {
	Voice string
	Rate  string
	Pitch string
}

// ResolveVietnameseVoicePreset maps a character's voice_style or name to distinct Edge TTS parameters.
func ResolveVietnameseVoicePreset(voiceStyle, speakerName string) VoicePreset {
	key := strings.ToLower(strings.TrimSpace(voiceStyle + " " + speakerName))
	switch {
	case strings.Contains(key, "grandma") || strings.Contains(key, "bà nội") || strings.Contains(key, "ba noi"):
		return VoicePreset{Voice: "vi-VN-HoaiMyNeural", Rate: "-8%", Pitch: "-16Hz"}
	case strings.Contains(key, "toddler") || strings.Contains(key, "bé thỏ") || strings.Contains(key, "be tho"):
		return VoicePreset{Voice: "vi-VN-HoaiMyNeural", Rate: "+8%", Pitch: "+22Hz"}
	case strings.Contains(key, "dad") || strings.Contains(key, "male") || strings.Contains(key, "bố thỏ") || strings.Contains(key, "bo tho") || strings.Contains(key, "minh") || strings.Contains(key, "ông"):
		return VoicePreset{Voice: "vi-VN-NamMinhNeural", Rate: "+2%", Pitch: "+0Hz"}
	default:
		// Warm, clear young mom host voice (Mẹ Thỏ default)
		return VoicePreset{Voice: "vi-VN-HoaiMyNeural", Rate: "+6%", Pitch: "+2Hz"}
	}
}

// EdgeTTSRunner calls scripts/edge_tts_synth.py using the project's local .venv-tts Python.
type EdgeTTSRunner struct {
	PythonBin  string
	ScriptPath string
	FontPath   string
}

func NewEdgeTTSRunner() *EdgeTTSRunner {
	pythonBin := ".venv-tts/bin/python"
	if _, err := os.Stat(pythonBin); err != nil {
		pythonBin = "python3"
	}
	scriptPath := filepath.Join("scripts", "edge_tts_synth.py")
	fontPath := filepath.Join("data", "storage", "fonts", "BeVietnamPro-ExtraBold.ttf")
	return &EdgeTTSRunner{
		PythonBin:  pythonBin,
		ScriptPath: scriptPath,
		FontPath:   fontPath,
	}
}

// Synthesize produces an MP3 file using Edge TTS (free, unlimited Vietnamese neural voices).
func (r *EdgeTTSRunner) Synthesize(text, outPath string, preset VoicePreset) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("empty text for edge-tts")
	}
	args := []string{
		r.ScriptPath, "tts",
		"--text", text,
		"--out", outPath,
		"--voice=" + preset.Voice,
		"--rate=" + preset.Rate,
		"--pitch=" + preset.Pitch,
	}
	cmd := exec.Command(r.PythonBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("edge-tts failed: %w (%s)", err, string(out))
	}
	return nil
}

// RenderCaptionOverlay renders a 1080x1920 transparent PNG caption overlay using Be Vietnam Pro.
func (r *EdgeTTSRunner) RenderCaptionOverlay(text, outPath, speaker, hookTop, hookMain string, width, height int) error {
	args := []string{
		r.ScriptPath, "caption",
		"--text", text,
		"--out", outPath,
		"--font", r.FontPath,
		"--width", fmt.Sprintf("%d", width),
		"--height", fmt.Sprintf("%d", height),
		"--speaker", speaker,
		"--hook-top", hookTop,
		"--hook-main", hookMain,
	}
	cmd := exec.Command(r.PythonBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("render caption PNG failed: %w (%s)", err, string(out))
	}
	return nil
}
