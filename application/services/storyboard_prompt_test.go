package services

import (
	"strings"
	"testing"

	"github.com/drama-generator/backend/pkg/config"
)

func TestGenerateImagePromptOrderingAndStyle(t *testing.T) {
	svc := &StoryboardService{}
	sceneID := uint(10)
	sb := Storyboard{
		SceneID:    &sceneID,
		ShotType:   "Close-Up",
		Angle:      "Low",
		Characters: []uint{1},
		Action:     "Old man kneels beside the wooden chest then slowly opens the lid",
		Emotion:    "melancholic",
		Location:   "Old cottage interior",
		Time:       "dusk",
	}
	charMap := map[uint]string{
		1: "Elderly Vietnamese farmer in worn dark brown ao ba ba, gray hair tied back",
	}
	sceneMap := map[uint]string{
		10: "Dimly lit wooden cottage with clay floor and oil lamp",
	}

	got := svc.generateImagePrompt(sb, charMap, sceneMap, "3D Vietnamese folklore")

	if strings.Contains(strings.ToLower(got), "anime style") {
		t.Fatalf("expected no hardcoded anime style, got: %s", got)
	}
	if strings.Contains(got, "then slowly opens") {
		t.Fatalf("expected initial pose to be trimmed before transition phrase, got: %s", got)
	}

	order := []string{
		"3D Vietnamese folklore style",
		"Close-Up",
		"Low angle",
		"Elderly Vietnamese farmer",
		"Old man kneels beside the wooden chest",
		"melancholic",
		"Dimly lit wooden cottage",
	}
	prev := -1
	for _, token := range order {
		idx := strings.Index(got, token)
		if idx == -1 {
			t.Fatalf("expected token %q in prompt, got: %s", token, got)
		}
		if idx <= prev {
			t.Fatalf("expected token %q (idx=%d) after previous token (idx=%d) in prompt: %s", token, idx, prev, got)
		}
		prev = idx
	}
}

func TestGenerateImagePromptEmptyStyleAndFallback(t *testing.T) {
	svc := &StoryboardService{}

	got := svc.generateImagePrompt(Storyboard{}, nil, nil, "")
	if strings.Contains(strings.ToLower(got), "anime") {
		t.Fatalf("expected no hardcoded anime style for empty storyboard, got: %s", got)
	}
	if got != "cinematic film still, first frame" {
		t.Fatalf("unexpected fallback prompt: %q", got)
	}
}

func TestExtractInitialPoseEnglishAndChinese(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "english then",
			in:   "Farmer raises the axe then chops the firewood.",
			want: "Farmer raises the axe",
		},
		{
			name: "english slowly",
			in:   "Younger brother stands by the doorway slowly turning away",
			want: "Younger brother stands by the doorway",
		},
		{
			name: "english suddenly",
			in:   "Giant raven perches on the starfruit tree suddenly spreading its wings",
			want: "Giant raven perches on the starfruit tree",
		},
		{
			name: "english and then",
			in:   "Wife holds the golden pouch and then hides it behind her sleeve",
			want: "Wife holds the golden pouch",
		},
		{
			name: "chinese transition",
			in:   "哥哥站在桌边然后抓起地契",
			want: "哥哥站在桌边",
		},
		{
			name: "no transition phrase",
			in:   "Two brothers sit across from each other at a wooden table.",
			want: "Two brothers sit across from each other at a wooden table",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractInitialPose(tc.in); got != tc.want {
				t.Fatalf("extractInitialPose(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestGenerateVideoPromptIncludesStyleFramingAndRatio(t *testing.T) {
	svc := &StoryboardService{}
	sceneID := uint(5)
	sb := Storyboard{
		SceneID:    &sceneID,
		ShotType:   "Medium Shot",
		Angle:      "Eye Level",
		Movement:   "Slow Push In",
		Characters: []uint{2},
		Action:     "Elder brother grips the land deed firmly",
		Dialogue:   "The house belongs to me.",
		Atmosphere: "tense evening shadows",
		Emotion:    "greedy",
	}
	charMap := map[uint]string{
		2: "Stocky man in his 40s wearing indigo tunic and silk sash",
	}
	sceneMap := map[uint]string{
		5: "Traditional rural ancestral hall with wooden table",
	}

	got := svc.generateVideoPrompt(sb, charMap, sceneMap, "Cinematic Realism")

	required := []string{
		"Style: Cinematic Realism",
		"Shot type: Medium Shot",
		"Camera angle: Eye Level",
		"Camera movement: Slow Push In",
		"Character Appearance: Stocky man in his 40s wearing indigo tunic and silk sash",
		"Action: Elder brother grips the land deed firmly",
		"Dialogue: The house belongs to me.",
		"Scene Context: Traditional rural ancestral hall with wooden table",
		"=VideoRatio: 16:9",
	}
	prev := -1
	for _, token := range required {
		idx := strings.Index(got, token)
		if idx == -1 {
			t.Fatalf("expected token %q in video prompt, got: %s", token, got)
		}
		if idx <= prev {
			t.Fatalf("expected token %q (idx=%d) after previous token (idx=%d) in video prompt: %s", token, idx, prev, got)
		}
		prev = idx
	}
}

func TestCompactStyleAndVideoConstraintPrompts(t *testing.T) {
	cfg := &config.Config{}
	cfg.App.Language = "en"
	p := NewPromptI18n(cfg)

	for _, style := range []string{"realistic", "cinematic_realistic", "ghibli", "guoman3d", "urban"} {
		got := p.GetStylePrompt(style)
		if got == "" {
			t.Fatalf("expected non-empty style prompt for %q", style)
		}
		if strings.Contains(got, "Expert Role") || strings.Contains(got, "Core Style Logic") {
			t.Fatalf("style prompt %q still contains role-play essay: %s", style, got)
		}
		if len(got) > 300 {
			t.Fatalf("style prompt %q too long (%d chars): %s", style, len(got), got)
		}
	}

	for _, mode := range []string{"single", "first_last", "multiple", "action_sequence"} {
		got := p.GetVideoConstraintPrompt(mode)
		if got == "" {
			t.Fatalf("expected non-empty video constraint prompt for %q", mode)
		}
		if strings.Contains(got, "Role Definition") || strings.Contains(got, "Core Execution Logic") {
			t.Fatalf("video constraint prompt %q still contains role-play essay: %s", mode, got)
		}
		if len(got) > 250 {
			t.Fatalf("video constraint prompt %q too long (%d chars): %s", mode, len(got), got)
		}
	}
}

func TestNhaBeThoPresetAndVerticalRatio(t *testing.T) {
	cfg := &config.Config{}
	cfg.App.Language = "en"
	p := NewPromptI18n(cfg)
	style := p.GetStylePrompt("nha_be_tho")
	if !strings.Contains(style, "#4A3228") || !strings.Contains(style, "9:16") {
		t.Fatalf("nha_be_tho style missing locked outline or 9:16 framing: %s", style)
	}

	svc := &StoryboardService{}
	vp := svc.generateVideoPrompt(Storyboard{Action: "Mẹ Thỏ holds two baby bottles"}, nil, nil, "nha_be_tho")
	if !strings.Contains(vp, "=VideoRatio: 9:16") {
		t.Fatalf("expected vertical =VideoRatio: 9:16 for nha_be_tho, got: %s", vp)
	}
}
