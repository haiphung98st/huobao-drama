package handlers

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	models "github.com/drama-generator/backend/domain/models"
	"github.com/drama-generator/backend/infrastructure/external/ffmpeg"
	"github.com/drama-generator/backend/pkg/tts"
	"github.com/gin-gonic/gin"
)

type AutoAssembleRequest struct {
	BGMPath   string  `json:"bgm_path"`
	BGMVolume float64 `json:"bgm_volume"`
	HookTop   string  `json:"hook_top"`
	HookMain  string  `json:"hook_main"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
}

func (h *AudioToolsHandler) pickSpeaker(sb models.Storyboard) (string, string) {
	if len(sb.Characters) > 0 {
		ch := sb.Characters[0]
		vs := ""
		if ch.VoiceStyle != nil {
			vs = *ch.VoiceStyle
		}
		// Special case: if dialogue explicitly hints Grandma speaking first on a multi-char shot
		if sb.Dialogue != nil && strings.Contains(strings.ToLower(*sb.Dialogue), "bà ") && len(sb.Characters) > 1 {
			for _, c := range sb.Characters {
				if strings.Contains(strings.ToLower(c.Name), "bà") {
					cvs := ""
					if c.VoiceStyle != nil {
						cvs = *c.VoiceStyle
					}
					return c.Name, cvs
				}
			}
		}
		return ch.Name, vs
	}
	return "", ""
}

// GenerateEpisodeVoiceover creates per-shot Vietnamese Edge TTS voiceover MP3s
// and exports a duration-accurate .srt subtitle file.
// POST /api/v1/audio/episode/:episode_id/voiceover
func (h *AudioToolsHandler) GenerateEpisodeVoiceover(c *gin.Context) {
	epID, err := strconv.ParseUint(c.Param("episode_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid episode ID"})
		return
	}

	var storyboards []models.Storyboard
	if err := h.db.Preload("Characters").Where("episode_id = ?", uint(epID)).
		Order("storyboard_number ASC").Find(&storyboards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(storyboards) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "No storyboards found for episode"})
		return
	}

	runner := tts.NewEdgeTTSRunner()
	audioDir := filepath.Join(h.dataDir, "audios", fmt.Sprintf("ep%d", epID))
	_ = os.MkdirAll(audioDir, 0755)

	type cueInfo struct {
		ShotNumber int     `json:"shot_number"`
		Speaker    string  `json:"speaker"`
		Voice      string  `json:"voice"`
		Text       string  `json:"text"`
		AudioURL   string  `json:"audio_url,omitempty"`
		LocalPath  string  `json:"local_path,omitempty"`
		StartSec   float64 `json:"start_sec"`
		EndSec     float64 `json:"end_sec"`
		Duration   float64 `json:"duration_sec"`
	}

	var cues []cueInfo
	var srtEntries []ffmpeg.SubtitleEntry
	cursor := 0.0

	for _, sb := range storyboards {
		text := ""
		if sb.Dialogue != nil {
			text = strings.TrimSpace(*sb.Dialogue)
		}
		speaker, voiceStyle := h.pickSpeaker(sb)
		preset := tts.ResolveVietnameseVoicePreset(voiceStyle, speaker)

		dur := float64(sb.Duration)
		if dur <= 0 {
			dur = 4.0
		}
		relAudio := ""
		if text != "" {
			fileName := fmt.Sprintf("shot_%02d.mp3", sb.StoryboardNumber)
			outPath := filepath.Join(audioDir, fileName)
			if err := runner.Synthesize(text, outPath, preset); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("shot %d TTS failed: %v", sb.StoryboardNumber, err)})
				return
			}
			if measured, err := h.ffmpeg.GetVideoDuration(outPath); err == nil && measured > 0 {
				dur = measured + 0.35
			}
			relAudio = filepath.ToSlash(filepath.Join("audios", fmt.Sprintf("ep%d", epID), fileName))
			srtEntries = append(srtEntries, ffmpeg.SubtitleEntry{
				StartSec: cursor,
				EndSec:   cursor + dur,
				Text:     text,
			})
		}

		cues = append(cues, cueInfo{
			ShotNumber: sb.StoryboardNumber,
			Speaker:    speaker,
			Voice:      preset.Voice,
			Text:       text,
			AudioURL:   conditionalStaticURL(relAudio),
			LocalPath:  relAudio,
			StartSec:   cursor,
			EndSec:     cursor + dur,
			Duration:   dur,
		})
		cursor += dur
	}

	subDir := filepath.Join(h.dataDir, "subtitles")
	_ = os.MkdirAll(subDir, 0755)
	srtRel := filepath.ToSlash(filepath.Join("subtitles", fmt.Sprintf("episode_%d_synced.srt", epID)))
	if err := os.WriteFile(filepath.Join(h.dataDir, srtRel), []byte(ffmpeg.BuildSRT(srtEntries)), 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save synced SRT"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"episode_id":         epID,
		"total_duration_sec": cursor,
		"subtitle_url":       "/static/" + srtRel,
		"subtitle_path":      srtRel,
		"cues":               cues,
	})
}

func conditionalStaticURL(rel string) string {
	if rel == "" {
		return ""
	}
	return "/static/" + rel
}

// AutoAssembleEpisode builds a complete vertical 9:16 (1080x1920) TikTok MP4 automatically:
// - Edge TTS Vietnamese voiceover per character
// - Crisp Be Vietnam Pro transparent PNG captions (+ optional 2-tier Hook title on Shot #1)
// - Real video clip when available, or smooth 24fps Ken Burns motion from shot image/character sheet
// - Sequential concat (no amix dropout), looping BGM with sidechain ducking, -16 LUFS loudnorm
// - Automatic waveform verification returned alongside the video URL
// POST /api/v1/audio/episode/:episode_id/auto-assemble
func (h *AudioToolsHandler) AutoAssembleEpisode(c *gin.Context) {
	epID, err := strconv.ParseUint(c.Param("episode_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid episode ID"})
		return
	}

	var req AutoAssembleRequest
	_ = c.ShouldBindJSON(&req)

	res, err := h.RunAutoAssemble(uint(epID), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// RunAutoAssemble executes the full vertical/horizontal episode assembly pipeline
// and returns the exported MP4 URL, synced SRT URL, waveform report, and warnings.
func (h *AudioToolsHandler) RunAutoAssemble(epID uint, req AutoAssembleRequest) (gin.H, error) {
	width, height := req.Width, req.Height
	if width <= 0 || height <= 0 {
		width, height = 1080, 1920
	}
	if req.BGMVolume <= 0 || req.BGMVolume > 1 {
		req.BGMVolume = 0.14
	}

	var storyboards []models.Storyboard
	if err := h.db.Preload("Characters").Preload("Background").
		Where("episode_id = ?", epID).
		Order("storyboard_number ASC").Find(&storyboards).Error; err != nil {
		return nil, err
	}
	if len(storyboards) == 0 {
		return nil, fmt.Errorf("no storyboards found for episode")
	}

	runner := tts.NewEdgeTTSRunner()
	workDir := filepath.Join(os.TempDir(), fmt.Sprintf("huobao-assemble-ep%d-%d", epID, time.Now().UnixNano()))
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)

	audioDir := filepath.Join(h.dataDir, "audios", fmt.Sprintf("ep%d", epID))
	_ = os.MkdirAll(audioDir, 0755)

	var segPaths []string
	var srtEntries []ffmpeg.SubtitleEntry
	var warnings []string
	cursor := 0.0

	for i, sb := range storyboards {
		text := ""
		if sb.Dialogue != nil {
			text = strings.TrimSpace(*sb.Dialogue)
		}
		speaker, voiceStyle := h.pickSpeaker(sb)
		preset := tts.ResolveVietnameseVoicePreset(voiceStyle, speaker)

		// 1. Voiceover audio (exact duration drives shot length so audio NEVER cuts off)
		dur := float64(sb.Duration)
		if dur <= 0 {
			dur = 4.0
		}
		audioPath := ""
		if text != "" {
			audioPath = filepath.Join(audioDir, fmt.Sprintf("shot_%02d.mp3", sb.StoryboardNumber))
			if err := runner.Synthesize(text, audioPath, preset); err != nil {
				return nil, fmt.Errorf("shot %d TTS failed: %w", sb.StoryboardNumber, err)
			}
			if measured, err := h.ffmpeg.GetVideoDuration(audioPath); err == nil && measured > 0 {
				dur = measured + 0.35
			}
			srtEntries = append(srtEntries, ffmpeg.SubtitleEntry{
				StartSec: cursor,
				EndSec:   cursor + dur,
				Text:     text,
			})
		}

		// 2. Render crisp Be Vietnam Pro transparent PNG caption overlay
		capPath := filepath.Join(workDir, fmt.Sprintf("cap_%02d.png", sb.StoryboardNumber))
		hookTop, hookMain := "", ""
		if i == 0 {
			hookTop = req.HookTop
			hookMain = req.HookMain
		}
		if err := runner.RenderCaptionOverlay(text, capPath, speaker, hookTop, hookMain, width, height); err != nil {
			return nil, fmt.Errorf("shot %d caption failed: %w", sb.StoryboardNumber, err)
		}

		// 3. Pick best visual source: completed video > storyboard image > background > character sheet
		sourcePath, isVideo := h.pickBestVisual(sb)
		if sourcePath == "" {
			// Generate warm pastel placeholder background card if shot has no visual yet
			sourcePath = filepath.Join(workDir, fmt.Sprintf("blank_%02d.png", sb.StoryboardNumber))
			cmdBlank := exec.Command("ffmpeg", "-f", "lavfi",
				"-i", fmt.Sprintf("color=c=#FDF6E9:s=%dx%d:d=1", width, height),
				"-frames:v", "1", "-y", sourcePath)
			_, _ = cmdBlank.CombinedOutput()
			warnings = append(warnings, fmt.Sprintf("Shot #%d used cream placeholder (no image/video generated yet)", sb.StoryboardNumber))
		} else if !isVideo {
			// Check if storyboard has its own completed image vs fallback
			var ownImg models.ImageGeneration
			hasOwn := h.db.Where("storyboard_id = ? AND status = ?", sb.ID, models.ImageStatusCompleted).
				Order("created_at DESC").First(&ownImg).Error == nil
			if !hasOwn {
				warnings = append(warnings, fmt.Sprintf("Shot #%d used fallback reference visual (%s) — replace with generated frame or real phone clip", sb.StoryboardNumber, filepath.Base(sourcePath)))
			}
		}

		// 4. Build normalized 1080x1920 24fps segment with caption overlay & exact audio duration
		segPath := filepath.Join(workDir, fmt.Sprintf("seg_%02d.mp4", sb.StoryboardNumber))
		frames := int(dur*24 + 0.5)
		if frames < 24 {
			frames = 24
		}

		var args []string
		var vf string
		if isVideo {
			args = append(args, "-stream_loop", "-1", "-i", sourcePath, "-i", capPath)
			vf = fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=24,format=yuv420p[bg];[bg][1:v]overlay=0:0:format=auto,format=yuv420p[outv]",
				width, height, width, height)
		} else {
			// Gentle Ken Burns zoom/pan (alternating in/out so cuts feel alive)
			zoomExpr := "min(zoom+0.0008,1.08)"
			if i%2 == 1 {
				zoomExpr = "if(lte(zoom,1.0),1.08,max(1.001,zoom-0.0008))"
			}
			args = append(args, "-loop", "1", "-t", fmt.Sprintf("%.3f", dur), "-i", sourcePath, "-i", capPath)
			vf = fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,zoompan=z='%s':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=%d:s=%dx%d:fps=24,setsar=1,format=yuv420p[bg];[bg][1:v]overlay=0:0:format=auto,format=yuv420p[outv]",
				width*2, height*2, width*2, height*2, zoomExpr, frames, width, height)
		}

		if audioPath != "" {
			args = append(args, "-i", audioPath)
			vf += fmt.Sprintf(";[2:a]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad=whole_dur=%.3f,atrim=0:%.3f[outa]", dur, dur)
		} else {
			vf += fmt.Sprintf(";anullsrc=channel_layout=stereo:sample_rate=48000:duration=%.3f[outa]", dur)
		}

		args = append(args,
			"-filter_complex", vf,
			"-map", "[outv]", "-map", "[outa]",
			"-t", fmt.Sprintf("%.3f", dur),
			"-c:v", "libx264", "-preset", "fast", "-crf", "20", "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
			"-y", segPath,
		)
		cmdSeg := exec.Command("ffmpeg", args...)
		if out, err := cmdSeg.CombinedOutput(); err != nil {
			h.log.Errorw("Auto-assemble segment failed", "shot", sb.StoryboardNumber, "error", err, "output", string(out))
			return nil, fmt.Errorf("segment %d ffmpeg failed: %w", sb.StoryboardNumber, err)
		}
		segPaths = append(segPaths, segPath)
		cursor += dur
	}

	// 5. Concat all normalized segments sequentially (NO amix dropout!)
	var cArgs []string
	var concatIn strings.Builder
	for i, sp := range segPaths {
		cArgs = append(cArgs, "-i", sp)
		concatIn.WriteString(fmt.Sprintf("[%d:v][%d:a]", i, i))
	}
	concatFilter := fmt.Sprintf("%sconcat=n=%d:v=1:a=1[outv][rawa];[rawa]loudnorm=I=-16:TP=-1.5:LRA=11[outa]",
		concatIn.String(), len(segPaths))

	mergedDir := filepath.Join(h.dataDir, "videos", "merged")
	_ = os.MkdirAll(mergedDir, 0755)
	ts := time.Now().Unix()
	rawRel := filepath.Join("videos", "merged", fmt.Sprintf("auto_ep%d_%d_raw.mp4", epID, ts))
	rawPath := filepath.Join(h.dataDir, rawRel)

	cArgs = append(cArgs,
		"-filter_complex", concatFilter,
		"-map", "[outv]", "-map", "[outa]",
		"-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart", "-y", rawPath,
	)
	if out, err := exec.Command("ffmpeg", cArgs...).CombinedOutput(); err != nil {
		h.log.Errorw("Auto-assemble concat failed", "error", err, "output", string(out))
		return nil, fmt.Errorf("concat failed: %w", err)
	}

	// 6. Optional looping BGM with sidechain ducking
	finalRel := filepath.Join("videos", "merged", fmt.Sprintf("auto_ep%d_%d.mp4", epID, ts))
	finalPath := filepath.Join(h.dataDir, finalRel)
	bgmAbs := ""
	if req.BGMPath != "" {
		if p, err := h.resolveLocalPath(req.BGMPath); err == nil {
			bgmAbs = p
		}
	} else {
		defaultBGM := filepath.Join(h.dataDir, "audios", "trial_bgm.mp3")
		if _, err := os.Stat(defaultBGM); err == nil {
			bgmAbs = defaultBGM
		}
	}

	if bgmAbs != "" {
		if _, err := h.ffmpeg.MixBackgroundMusic(rawPath, bgmAbs, finalPath, req.BGMVolume); err == nil {
			_ = os.Remove(rawPath)
		} else {
			warnings = append(warnings, fmt.Sprintf("BGM mix skipped: %v", err))
			_ = os.Rename(rawPath, finalPath)
		}
	} else {
		_ = os.Rename(rawPath, finalPath)
	}

	// 7. Write synced SRT alongside final video
	srtRel := filepath.ToSlash(filepath.Join("subtitles", fmt.Sprintf("episode_%d_synced.srt", epID)))
	_ = os.MkdirAll(filepath.Join(h.dataDir, "subtitles"), 0755)
	_ = os.WriteFile(filepath.Join(h.dataDir, srtRel), []byte(ffmpeg.BuildSRT(srtEntries)), 0644)

	// 8. Automatic waveform audit (catches silent dropouts immediately)
	wf, _ := h.ffmpeg.CheckAudioWaveform(finalPath)

	// Update episode final video URL so project pages reflect the assembled clip
	finalURL := "/static/" + filepath.ToSlash(finalRel)
	_ = h.db.Model(&models.Episode{}).Where("id = ?", epID).Updates(map[string]interface{}{
		"status":    "completed",
		"video_url": finalURL,
	}).Error

	return gin.H{
		"episode_id":         epID,
		"video_url":          finalURL,
		"local_path":         filepath.ToSlash(finalRel),
		"subtitle_url":       "/static/" + srtRel,
		"resolution":         fmt.Sprintf("%dx%d", width, height),
		"total_duration_sec": cursor,
		"shot_count":         len(segPaths),
		"waveform_report":    wf,
		"warnings":           warnings,
	}, nil
}

func (h *AudioToolsHandler) pickBestVisual(sb models.Storyboard) (string, bool) {
	// 1. Completed AI video clip for this shot
	var vg models.VideoGeneration
	if err := h.db.Where("storyboard_id = ? AND status = ?", sb.ID, models.VideoStatusCompleted).
		Order("created_at DESC").First(&vg).Error; err == nil && vg.LocalPath != nil && *vg.LocalPath != "" {
		if p, err := h.resolveLocalPath(*vg.LocalPath); err == nil {
			if _, err := os.Stat(p); err == nil {
				return p, true
			}
		}
	}

	// 2. Completed storyboard frame image
	var ig models.ImageGeneration
	if err := h.db.Where("storyboard_id = ? AND status = ?", sb.ID, models.ImageStatusCompleted).
		Order("created_at DESC").First(&ig).Error; err == nil && ig.LocalPath != nil && *ig.LocalPath != "" {
		if p, err := h.resolveLocalPath(*ig.LocalPath); err == nil {
			if _, err := os.Stat(p); err == nil {
				return p, false
			}
		}
	}

	// 3. Scene background image
	if sb.Background != nil && sb.Background.LocalPath != nil && *sb.Background.LocalPath != "" {
		if p, err := h.resolveLocalPath(*sb.Background.LocalPath); err == nil {
			if _, err := os.Stat(p); err == nil {
				return p, false
			}
		}
	}

	// 4. First character's reference sheet
	for _, ch := range sb.Characters {
		if ch.LocalPath != nil && *ch.LocalPath != "" {
			if p, err := h.resolveLocalPath(*ch.LocalPath); err == nil {
				if _, err := os.Stat(p); err == nil {
					return p, false
				}
			}
		}
	}

	return "", false
}
