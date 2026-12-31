package handlers

import (
	"regexp"
	"strings"

	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
)

type AutoDirectRequest struct {
	Script string `json:"script" binding:"required,min=6"`
}

type AutoDirectCharacter struct {
	Slot    string `json:"slot"`    // A..F
	Name    string `json:"name"`    // Detected speaker/role name from script
	ID      string `json:"id"`      // Verified cast ID in CCS-FREE-1
	Label   string `json:"label"`   // Humanized label
	Preview string `json:"preview"` // /api/v1/pipeline/cartoon-cast/preview/:id
	Reason  string `json:"reason"`  // Short match reason shown in UI
}

type roleRule struct {
	keywords []string
	castIDs  []string
	reason   string
}

// Ordered from specific roles to generic fallbacks (Vietnamese + English story terms)
var storyRoleRules = []roleRule{
	{[]string{"thái hậu", "hoàng thái hậu", "mẫu hậu"}, []string{"queen_mother"}, "Matched royal elder woman"},
	{[]string{"hoàng đế", "đức vua", "nhà vua", "bệ hạ", "vua ", "quốc vương", "emperor", "king"}, []string{"dragon_emperor", "jade_king", "lotus_king", "palace_king", "gold_king"}, "Matched monarch / king"},
	{[]string{"công chúa", "princess"}, []string{"princess", "princess_feather", "princess_cloak"}, "Matched princess"},
	{[]string{"hoàng tử", "thái tử", "prince"}, []string{"young_prince", "bronze_prince", "island_prince"}, "Matched prince"},
	{[]string{"nàng tiên", "tiên nữ", "nữ hiệp", "fairy"}, []string{"mountain_fairy", "yellow_heroine", "heroine_gold"}, "Matched fairy / heroine"},
	{[]string{"tướng quân", "đại tướng", "võ tướng", "tướng ", "general"}, []string{"dragon_general", "river_general", "red_general", "grand_general"}, "Matched general"},
	{[]string{"thủ lĩnh", "phản quân", "cướp", "rebel", "bandit"}, []string{"rebel_leader", "warlord"}, "Matched rebel / warlord"},
	{[]string{"tể tướng", "đại thần", "quan lớn", "quan ", "sứ giả", "minister", "official", "envoy"}, []string{"stern_minister", "grey_minister", "greedy_governor", "scroll_official", "robe_envoy"}, "Matched court official"},
	{[]string{"thầy đồ", "thư sinh", "học giả", "trạng nguyên", "sĩ tử", "scholar"}, []string{"topknot_scholar", "wide_hat_scholar", "ink_scholar"}, "Matched scholar"},
	{[]string{"thái giám", "hoạn quan", "eunuch"}, []string{"eunuch"}, "Matched eunuch"},
	{[]string{"bà mối", "matchmaker"}, []string{"matchmaker"}, "Matched matchmaker"},
	{[]string{"sư thầy", "nhà sư", "hòa thượng", "thiền sư", "monk"}, []string{"hooded_monk", "missionary"}, "Matched monk"},
	{[]string{"thầy thuốc", "bác sĩ", "lang y", "y tá", "doctor"}, []string{"doctor_old"}, "Matched doctor / healer"},
	{[]string{"bà nội", "bà ngoại", "bà lão", "cụ bà", "lão bà", "grandma", "grandmother"}, []string{"grandma_modern", "grandmother"}, "Matched grandmother / elder woman"},
	{[]string{"ông nội", "ông ngoại", "ông lão", "ông cụ", "cụ ông", "lão ông", "elder", "grandpa"}, []string{"elder", "robe_elder"}, "Matched elder man"},
	{[]string{"ngư dân", "ông chài", "người chài", "thủy thủ", "fisher", "sailor"}, []string{"fisher", "sailor"}, "Matched fisher / sailor"},
	{[]string{"lính", "quân sĩ", "binh lính", "hiệp sĩ", "chiến binh", "soldier", "knight", "warrior"}, []string{"court_soldier", "bronze_soldier", "feather_soldier", "knight", "steppe_warrior"}, "Matched soldier / warrior"},
	{[]string{"nông dân", "dân làng", "tiều phu", "người dân", "villager", "farmer"}, []string{"thin_villager", "topknot_villager", "straw_hat_man"}, "Matched villager / farmer"},
	{[]string{"thương nhân", "lái buôn", "phú ông", "merchant", "trader"}, []string{"toga_merchant", "desert_trader", "greedy_governor"}, "Matched merchant"},
	{[]string{"em bé", "bé con", "bé thỏ", "đứa bé", "baby"}, []string{"baby", "baby_1", "baby_2"}, "Matched baby"},
	{[]string{"cô bé", "bé gái", "con gái", "girl"}, []string{"girl_dark", "girl_blond", "girl_red"}, "Matched young girl"},
	{[]string{"cậu bé", "bé trai", "con trai", "boy", "học trò", "sinh viên", "student"}, []string{"boy_cap", "student"}, "Matched boy / student"},
	{[]string{"phi công", "tài xế", "pilot"}, []string{"pilot", "scooter_man"}, "Matched pilot / driver"},
	{[]string{"phóng viên", "nhà báo", "reporter"}, []string{"reporter"}, "Matched reporter"},
	{[]string{"công nhân", "thợ xây", "builder"}, []string{"builder", "hard_hat_man"}, "Matched worker / builder"},
	{[]string{"mẹ ", "mẹ:", "mẹ bỉm", "cô gái", "thiếu nữ", "phụ nữ", "nàng ", "chị ", "mother", "woman", "lady"}, []string{"lady", "clerk", "girl_dark"}, "Matched woman / mother"},
	{[]string{"bố ", "bố:", "cha ", "chàng trai", "thanh niên", "anh ", "người đàn ông", "father", "man"}, []string{"gentleman", "curly_man", "top_hat_man", "grey_man"}, "Matched man / father"},
}

var defaultFallbackCast = []string{"clerk", "grandma_modern", "elder", "lady", "student", "doctor_old"}
var slotLetters = []string{"A", "B", "C", "D", "E", "F"}
var speakerLineRe = regexp.MustCompile(`^([^:\n]{1,28}):\s*(.+)$`)

func pickUnusedCast(candidates []string, used map[string]bool, valid map[string]bool) string {
	for _, id := range candidates {
		if valid[id] && !used[id] {
			return id
		}
	}
	for _, id := range candidates {
		if valid[id] {
			return id
		}
	}
	return ""
}

func matchRoleID(textLower string, used map[string]bool, valid map[string]bool) (string, string) {
	padded := " " + textLower + " "
	for _, r := range storyRoleRules {
		for _, kw := range r.keywords {
			if strings.Contains(padded, kw) {
				if id := pickUnusedCast(r.castIDs, used, valid); id != "" {
					return id, r.reason
				}
			}
		}
	}
	return "", ""
}

func detectStoryTheme(lower string) string {
	nightKW := []string{"đêm", "tối", "khuya", "trăng", "bão", "mưa", "sấm", "rùng rợn", "bóng tối", "ma ", "night", "storm", "moon"}
	morningKW := []string{"sáng", "bình minh", "nắng", "chợ", "mùa xuân", "sớm", "đồng quê", "trưa", "morning", "sunny", "spring"}
	nightScore, morningScore := 0, 0
	for _, kw := range nightKW {
		if strings.Contains(lower, kw) {
			nightScore++
		}
	}
	for _, kw := range morningKW {
		if strings.Contains(lower, kw) {
			morningScore++
		}
	}
	if nightScore > 0 && nightScore >= morningScore {
		return "night"
	}
	if morningScore > 0 {
		return "morning"
	}
	return "sunset"
}

func recommendStoryVoice(lower string, chars []AutoDirectCharacter) string {
	maleCount := 0
	for _, ch := range chars {
		id := ch.ID
		if strings.Contains(id, "king") || strings.Contains(id, "emperor") || strings.Contains(id, "general") ||
			strings.Contains(id, "soldier") || strings.Contains(id, "elder") || strings.Contains(id, "scholar") ||
			strings.Contains(id, "doctor") || strings.Contains(id, "prince") || strings.Contains(id, "merchant") {
			maleCount++
		}
	}
	if strings.Contains(lower, "mẹ") || strings.Contains(lower, "bà nội") || strings.Contains(lower, "công chúa") || strings.Contains(lower, "tiên") {
		return "vi-VN-HoaiMyNeural"
	}
	if maleCount >= 1 && len(chars) > 0 && float64(maleCount)/float64(len(chars)) >= 0.5 {
		return "vi-VN-NamMinhNeural"
	}
	return "vi-VN-HoaiMyNeural"
}

// AutoDirect analyzes a pasted Vietnamese story/dialogue script offline (0 cost, instant)
// and selects matching Cartoon Cast characters (1..6), scene theme, voice, and formatted A..F script.
// POST /api/v1/pipeline/cartoon-cast/auto-direct
func (h *CartoonCastHandler) AutoDirect(c *gin.Context) {
	var req AutoDirectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	_, allMembers := h.parseCastCatalog()
	valid := make(map[string]bool, len(allMembers))
	for _, m := range allMembers {
		valid[m.ID] = true
	}

	rawLines := strings.Split(strings.TrimSpace(req.Script), "\n")
	used := make(map[string]bool)
	nameToSlot := make(map[string]string)
	chars := make([]AutoDirectCharacter, 0, 6)
	formattedLines := make([]string, 0, len(rawLines))
	lowerFull := strings.ToLower(req.Script)

	addChar := func(displayName, forceID, reason string) string {
		key := strings.ToLower(strings.TrimSpace(displayName))
		if slot, ok := nameToSlot[key]; ok {
			return slot
		}
		if len(chars) >= 6 {
			return chars[len(chars)-1].Slot
		}
		id := forceID
		if id == "" || !valid[id] {
			id, reason = matchRoleID(key, used, valid)
		}
		if id == "" {
			id = pickUnusedCast(defaultFallbackCast, used, valid)
			reason = "Auto-assigned story role"
		}
		used[id] = true
		slot := slotLetters[len(chars)]
		nameToSlot[key] = slot
		chars = append(chars, AutoDirectCharacter{
			Slot:    slot,
			Name:    strings.TrimSpace(displayName),
			ID:      id,
			Label:   humanizeCastID(id),
			Preview: "/api/v1/pipeline/cartoon-cast/preview/" + id,
			Reason:  reason,
		})
		return slot
	}

	// Pass 1: Extract explicit speaker lines ("Vua Minh Mạng: ...")
	hasSpeakerTags := false
	for _, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if m := speakerLineRe.FindStringSubmatch(t); len(m) == 3 {
			hasSpeakerTags = true
			speaker := strings.TrimSpace(m[1])
			dialogue := strings.TrimSpace(m[2])
			slot := addChar(speaker, "", "Speaker in script")
			formattedLines = append(formattedLines, slot+": "+dialogue)
		} else {
			formattedLines = append(formattedLines, t)
		}
	}

	// Pass 2: If script is pure narration (no speaker tags), extract roles mentioned inside the text
	if !hasSpeakerTags || len(chars) < 2 {
		padded := " " + lowerFull + " "
		for _, r := range storyRoleRules {
			if len(chars) >= 4 {
				break
			}
			for _, kw := range r.keywords {
				if strings.Contains(padded, kw) {
					if id := pickUnusedCast(r.castIDs, used, valid); id != "" {
						cleanName := strings.TrimSpace(kw)
						if cleanName != "" {
							cleanName = strings.ToUpper(cleanName[:1]) + cleanName[1:]
						}
						addChar(cleanName, id, r.reason)
						break
					}
				}
			}
		}
	}

	// Guarantee at least 2 characters for engaging staging
	for len(chars) < 2 {
		id := pickUnusedCast(defaultFallbackCast, used, valid)
		if id == "" {
			break
		}
		addChar("Narrator "+slotLetters[len(chars)], id, "Default storyteller cast")
	}

	// Re-assign A/B/C... round-robin if pure narration had no speaker prefixes
	if !hasSpeakerTags {
		assigned := make([]string, 0, len(formattedLines))
		for i, ln := range formattedLines {
			slot := chars[i%len(chars)].Slot
			assigned = append(assigned, slot+": "+ln)
		}
		formattedLines = assigned
	}

	// Title suggestion from first non-empty line
	firstLine := ""
	for _, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if t != "" {
			firstLine = t
			break
		}
	}
	if m := speakerLineRe.FindStringSubmatch(firstLine); len(m) == 3 {
		firstLine = strings.TrimSpace(m[2])
	}
	runes := []rune(firstLine)
	if len(runes) > 46 {
		firstLine = string(runes[:46]) + "..."
	}

	theme := detectStoryTheme(lowerFull)
	voice := recommendStoryVoice(lowerFull, chars)

	propRules := []struct {
		id  string
		kws []string
	}{
		{"starfruit", []string{"cây khế", "khế", "vườn cây", "ăn khế", "trả vàng"}},
		{"bamboo", []string{"lũy tre", "rừng trúc", "tre xanh", "bờ tre", "tre ", "trúc "}},
		{"cottage", []string{"nhà tranh", "mái tranh", "túp lều", "ngôi nhà", "làng nhỏ", "căn nhà"}},
		{"lanterns", []string{"đèn lồng", "lồng đèn", "hội an", "phố cổ", "đêm hội", "trung thu"}},
		{"temple", []string{"ngôi chùa", "chùa ", "đình làng", "cung điện", "đền ", "lầu son", "miếu"}},
		{"bird", []string{"chim lớn", "chim phượng", "chim đại bàng", "chim vàng", "con chim", "chim bay"}},
	}
	props := make([]string, 0, 5)
	for _, pr := range propRules {
		for _, kw := range pr.kws {
			if strings.Contains(lowerFull, kw) {
				props = append(props, pr.id)
				break
			}
		}
	}

	assetContracts, cuts := buildStoryboardCuts(rawLines, chars, props, nameToSlot, hasSpeakerTags, propRules)

	response.Success(c, gin.H{
		"title_suggestion": firstLine,
		"theme":            theme,
		"voice":            voice,
		"props":            props,
		"characters":       chars,
		"formatted_script": strings.Join(formattedLines, "\n"),
		"has_speaker_tags": hasSpeakerTags,
		"asset_contracts":  assetContracts,
		"storyboard_cuts":  cuts,
	})
}

type AssetContractChar struct {
	Code   string `json:"code"`   // C01..C06
	Slot   string `json:"slot"`   // A..F
	ID     string `json:"id"`     // CCS-FREE-1 ID
	Name   string `json:"name"`   // Role/speaker name
	Label  string `json:"label"`  // Humanized cast label
	Lock   string `json:"lock"`   // Continuity note
	Reason string `json:"reason"` // Match reason
}

type AssetContractScene struct {
	Code     string `json:"code"`     // S01..
	Theme    string `json:"theme"`    // morning | sunset | night
	Lighting string `json:"lighting"` // Primary light description
	Anchors  string `json:"anchors"`  // Spatial anchor lock
}

type AssetContractProp struct {
	Code string `json:"code"` // P01..
	ID   string `json:"id"`   // starfruit | bamboo | cottage | lanterns | temple | bird
	Name string `json:"name"` // Readable name
	Lock string `json:"lock"` // Continuity note
}

type AutoDirectAssetContracts struct {
	Characters []AssetContractChar  `json:"characters"`
	Scenes     []AssetContractScene `json:"scenes"`
	Props      []AssetContractProp  `json:"props"`
}

type AutoDirectCut struct {
	CutNumber   int      `json:"cut_number"`
	TimeRange   string   `json:"time_range"`
	DurationSec float64  `json:"duration_sec"`
	ShotCamera  string   `json:"shot_camera"`
	StartMidEnd string   `json:"start_mid_end"`
	Theme       string   `json:"theme"`
	SceneCode   string   `json:"scene_code"`
	Characters  []string `json:"characters"`
	CharCodes   []string `json:"char_codes"`
	Props       []string `json:"props"`
	Action      string   `json:"action"`
	Dialogue    string   `json:"dialogue"`
	SFXHint     string   `json:"sfx_hint"`
}

var propReadableNames = map[string]string{
	"starfruit": "Golden Starfruit Tree",
	"bamboo":    "Green Bamboo Grove",
	"cottage":   "Thatched Cottage",
	"lanterns":  "Hanging Lantern Cord",
	"temple":    "Curved-Roof Temple",
	"bird":      "Flying Golden Bird",
}

func sceneLightingText(theme string) string {
	switch theme {
	case "night":
		return "Moonlit cool rim + warm lantern key"
	case "morning":
		return "Soft warm sunrise key from left"
	default:
		return "Golden-hour sunset backlight"
	}
}

func sfxHintForCut(theme string, props []string, idx int) string {
	hints := make([]string, 0, 2)
	if theme == "night" {
		hints = append(hints, "night crickets + gentle wind")
	} else {
		hints = append(hints, "morning birds + soft breeze")
	}
	for _, p := range props {
		if p == "bird" {
			hints = append(hints, "wing flap whoosh")
			break
		}
		if p == "lanterns" {
			hints = append(hints, "subtle wood sway")
			break
		}
	}
	if idx == 0 {
		hints = append(hints, "soft establishing swell")
	}
	return strings.Join(hints, " · ")
}

func buildStoryboardCuts(
	rawLines []string,
	chars []AutoDirectCharacter,
	globalProps []string,
	nameToSlot map[string]string,
	hasSpeakerTags bool,
	propRules []struct {
		id  string
		kws []string
	},
) (AutoDirectAssetContracts, []AutoDirectCut) {
	// Build character contracts (C01..C06)
	charContracts := make([]AssetContractChar, 0, len(chars))
	slotToCode := make(map[string]string, len(chars))
	slotToID := make(map[string]string, len(chars))
	for i, ch := range chars {
		code := "C0" + string(rune('1'+i))
		slotToCode[ch.Slot] = code
		slotToID[ch.Slot] = ch.ID
		charContracts = append(charContracts, AssetContractChar{
			Code:   code,
			Slot:   ch.Slot,
			ID:     ch.ID,
			Name:   ch.Name,
			Label:  ch.Label,
			Lock:   "Keep cast sprite, proportions & outfit locked across all cuts",
			Reason: ch.Reason,
		})
	}

	// Build prop contracts (P01..)
	propContracts := make([]AssetContractProp, 0, len(globalProps))
	for i, pid := range globalProps {
		name := propReadableNames[pid]
		if name == "" {
			name = humanizeCastID(pid)
		}
		propContracts = append(propContracts, AssetContractProp{
			Code: "P0" + string(rune('1'+i)),
			ID:   pid,
			Name: name,
			Lock: "Consistent Canvas2D scale, palette & world anchor",
		})
	}

	// Split non-empty lines into 1..6 logical cuts (pair lines when > 6)
	cleanLines := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if t != "" {
			cleanLines = append(cleanLines, t)
		}
	}
	if len(cleanLines) == 0 {
		return AutoDirectAssetContracts{Characters: charContracts, Props: propContracts}, nil
	}

	groups := make([][]string, 0, 6)
	if len(cleanLines) <= 6 {
		for _, ln := range cleanLines {
			groups = append(groups, []string{ln})
		}
	} else {
		perGroup := (len(cleanLines) + 5) / 6
		for i := 0; i < len(cleanLines); i += perGroup {
			end := i + perGroup
			if end > len(cleanLines) {
				end = len(cleanLines)
			}
			groups = append(groups, cleanLines[i:end])
		}
	}

	cameraCycle := []string{
		"Wide establishing · Eye-level · Slow push-in",
		"Medium two-shot · Eye-level · Locked steady",
		"Medium close-up · Slight low angle · Gentle track",
		"Wide pullback · Eye-level · Hold to land beat",
	}

	sceneSeen := make(map[string]string)
	sceneContracts := make([]AssetContractScene, 0, 3)
	cuts := make([]AutoDirectCut, 0, len(groups))
	cursor := 0.0

	for idx, g := range groups {
		joined := strings.Join(g, " ")
		gLower := strings.ToLower(joined)
		cutTheme := detectStoryTheme(gLower)

		sceneCode, ok := sceneSeen[cutTheme]
		if !ok {
			sceneCode = "S0" + string(rune('1'+len(sceneContracts)))
			sceneSeen[cutTheme] = sceneCode
			anchors := "Flat ground plane; keep character left/right orientation locked"
			if len(globalProps) > 0 {
				anchors = "Anchored props: " + strings.Join(globalProps, ", ")
			}
			sceneContracts = append(sceneContracts, AssetContractScene{
				Code:     sceneCode,
				Theme:    cutTheme,
				Lighting: sceneLightingText(cutTheme),
				Anchors:  anchors,
			})
		}

		// Detect props specific to this cut (fallback to globalProps if none)
		cutProps := make([]string, 0, 4)
		for _, pr := range propRules {
			for _, kw := range pr.kws {
				if strings.Contains(gLower, kw) {
					cutProps = append(cutProps, pr.id)
					break
				}
			}
		}
		if len(cutProps) == 0 && len(globalProps) > 0 {
			cutProps = append(cutProps, globalProps...)
		}

		// Format dialogue lines & collect active character IDs/codes
		cutDiag := make([]string, 0, len(g))
		cutCharIDs := make([]string, 0, 3)
		cutCharCodes := make([]string, 0, 3)
		seenID := make(map[string]bool)
		addCutSlot := func(slot string) {
			id := slotToID[slot]
			if id == "" || seenID[id] {
				return
			}
			seenID[id] = true
			cutCharIDs = append(cutCharIDs, id)
			cutCharCodes = append(cutCharCodes, slotToCode[slot])
		}

		for li, ln := range g {
			if m := speakerLineRe.FindStringSubmatch(ln); len(m) == 3 {
				slot := nameToSlot[strings.ToLower(strings.TrimSpace(m[1]))]
				if slot == "" {
					slot = chars[li%len(chars)].Slot
				}
				addCutSlot(slot)
				cutDiag = append(cutDiag, slot+": "+strings.TrimSpace(m[2]))
			} else {
				slot := chars[(idx+li)%len(chars)].Slot
				addCutSlot(slot)
				cutDiag = append(cutDiag, slot+": "+ln)
			}
		}
		if !hasSpeakerTags && len(cutCharIDs) == 0 && len(chars) > 0 {
			addCutSlot(chars[0].Slot)
		}

		// Estimate duration from readable Vietnamese word count (~3.2 words/sec + pause)
		words := len(strings.Fields(joined))
		dur := float64(words)/3.2 + 1.4
		if dur < 4.0 {
			dur = 4.0
		}
		if dur > 14.0 {
			dur = 14.0
		}
		startT := cursor
		endT := cursor + dur
		cursor = endT

		shotCam := cameraCycle[idx%len(cameraCycle)]
		if idx == len(groups)-1 && len(groups) > 1 {
			shotCam = "Wide pullback · Eye-level · Closing hold"
		}

		actionDesc := joined
		runes := []rune(actionDesc)
		if len(runes) > 72 {
			actionDesc = string(runes[:72]) + "..."
		}

		startMidEnd := "Open on scene anchors -> deliver beat & lip-sync -> hold final reaction"
		if idx == 0 {
			startMidEnd = "Establish setting & cast -> introduce premise -> hold hook frame"
		} else if idx == len(groups)-1 && len(groups) > 1 {
			startMidEnd = "Enter closing beat -> deliver takeaway line -> pull back & settle"
		}

		cuts = append(cuts, AutoDirectCut{
			CutNumber:   idx + 1,
			TimeRange:   formatSecRange(startT, endT),
			DurationSec: float64(int(dur*10+0.5)) / 10.0,
			ShotCamera:  shotCam,
			StartMidEnd: startMidEnd,
			Theme:       cutTheme,
			SceneCode:   sceneCode,
			Characters:  cutCharIDs,
			CharCodes:   cutCharCodes,
			Props:       cutProps,
			Action:      actionDesc,
			Dialogue:    strings.Join(cutDiag, "\n"),
			SFXHint:     sfxHintForCut(cutTheme, cutProps, idx),
		})
	}

	return AutoDirectAssetContracts{
		Characters: charContracts,
		Scenes:     sceneContracts,
		Props:      propContracts,
	}, cuts
}

func formatSecRange(start, end float64) string {
	return formatOneDec(start) + "s–" + formatOneDec(end) + "s"
}

func formatOneDec(v float64) string {
	tenths := int(v*10 + 0.5)
	whole := tenths / 10
	frac := tenths % 10
	return strings.TrimSpace(itoaSimple(whole) + "." + itoaSimple(frac))
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
