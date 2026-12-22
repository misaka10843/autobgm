package parser

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type ParsedRelease struct {
	Title        string
	Group        string
	Season       int
	Episode      string
	EpisodeNum   int
	EpisodeFrac  string
	Revision     int
	Resolution   string
	SubLang      string
	IsSpecial    bool
	IsCollection bool
}

var (
	videoExts = map[string]bool{
		".mkv": true,
		".mp4": true,
		".avi": true,
		".ts":  true,
		".wmv": true,
		".flv": true,
		".mov": true,
	}

	subtitleExts = map[string]bool{
		".ass": true,
		".srt": true,
		".ssa": true,
		".vtt": true,
	}

	subLangMap = map[string]string{
		"sc":      "zh-Hans",
		"chs":     "zh-Hans",
		"gb":      "zh-Hans",
		"zh-cn":   "zh-Hans",
		"ts":      "zh-Hans",
		"zh-hans": "zh-Hans",
		"tc":      "zh-Hant",
		"cht":     "zh-Hant",
		"big5":    "zh-Hant",
		"zh-tw":   "zh-Hant",
		"zh-hk":   "zh-Hant",
		"zh-hant": "zh-Hant",
		"jp":      "ja",
		"jpn":     "ja",
		"ja":      "ja",
		"en":      "en",
		"eng":     "en",
	}

	cnSeasonNum = map[rune]int{
		'一': 1,
		'二': 2,
		'三': 3,
		'四': 4,
		'五': 5,
		'六': 6,
		'七': 7,
		'八': 8,
		'九': 9,
		'十': 10,
	}

	reSubSuffix = regexp.MustCompile(`(?i)\.([a-z0-9-]+)\.(ass|srt|ssa|vtt)$`)
	reCRC32     = regexp.MustCompile(`[\[(][A-Fa-f0-9]{8}[\])]`)
	reGroup     = regexp.MustCompile(`^\s*(?:\[([^\]]+)\]|【([^】]+)】)`)
	rePureEp    = regexp.MustCompile(`^(\d{1,4})(?:\.(\d+))?(?:v(\d))?$`)

	reResolution = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])(2160p|1080p|720p|576p|480p|4k|3840x2160|1920x1080|1280x720)(?:$|[\s\]\)】_.-])`)

	reCollectionRange   = regexp.MustCompile(`(?i)(?:(?:\[|【)(?:S\d{1,2}E|EP?)?(\d{1,3})\s*[-~～]\s*(?:E|EP?)?(\d{1,3})(?:\s*(?:END|Fin|Final|完|话|話|集))?(?:\]|】|\s)|(?:^|[\s_.])(?:S\d{1,2}E|EP?)?(\d{1,3})(?:-|~|～)(?:E|EP?)?(\d{1,3})(?:\s*(?:END|Fin|Final|完|话|話|集))?(?:$|[\s\[\(【_.-]))`)
	reCollectionKeyword = regexp.MustCompile(`(?i)(?:合集|全集|全\d+[话話集]|(?:^|[\s\[\(【_.-])(?:batch|complete)(?:$|[\s\]\)】_.-]))`)

	reSpecial = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])(OVA|OAD|Specials?|SP)(\d{1,2})?(?:$|[\s\]\)】_.-])`)

	reSeasonS       = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])S(\d{1,2})(?:$|[\s\]\)】_.-])`)
	reSeasonWord    = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])Season\s*(\d{1,2})(?:$|[\s\]\)】_.-])`)
	reSeasonOrdinal = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])(\d{1,2})(?:st|nd|rd|th)\s+Season(?:$|[\s\]\)】_.-])`)
	reSeasonCNNum   = regexp.MustCompile(`第(\d{1,2})季`)
	reSeasonCNChar  = regexp.MustCompile(`第([一二三四五六七八九十])季`)

	reEpSxxExx   = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])S(\d{1,2})\s*E(\d{1,4})(?:\.(\d+))?(?:v(\d))?(?:$|[\s\]\)】_.-])`)
	reEpCN       = regexp.MustCompile(`第\s*(\d{1,4})(?:\.(\d+))?\s*[话話集回](?:v(\d))?`)
	reEpPrefix   = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])EP?(\d{1,4})(?:\.(\d+))?(?:v(\d))?(?:$|[\s\]\)】_.-])`)
	reEpSpecial  = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])(?:OVA|OAD|SP|Special)\s*(\d{1,3})(?:\.(\d+))?(?:v(\d))?(?:$|[\s\]\)】_.-])`)
	reEpBracket  = regexp.MustCompile(`(?i)(?:\[|【)(\d{1,4})(?:\.(\d+))?(?:v(\d))?(?:\s*(?:END|Fin|Final|完))?(?:\]|】)`)
	reEpDash     = regexp.MustCompile(`(?i)\s-\s*(\d{1,4})(?:\.(\d+))?(?:v(\d))?(?:\s*(?:END|Fin|Final|完))?(?:$|[\s\[\(【_.-])`)
	reInlineRev  = regexp.MustCompile(`(?i)(?:^|[\s\[\(【_.-])(?:S\d{1,2}E|EP?)?\d{1,4}(?:\.\d+)?v(\d)(?:$|[\s\]\)】_.-])`)
	reMultiSpace = regexp.MustCompile(`\s+`)
)

func ParseRelease(filename string, customRegex string) ParsedRelease {
	res := ParsedRelease{
		Season:     1,
		EpisodeNum: -1,
		Revision:   1,
	}

	subLang, ext := SubtitleSuffix(filename)
	res.SubLang = subLang

	cleaned := stripMediaSuffix(filename, subLang, ext)
	cleaned = reCRC32.ReplaceAllString(cleaned, "")

	work := cleaned
	groupOffset := 0
	if m := reGroup.FindStringSubmatchIndex(cleaned); m != nil {
		group := submatch(cleaned, m, 1)
		if group == "" {
			group = submatch(cleaned, m, 2)
		}
		if !rePureEp.MatchString(strings.TrimSpace(group)) {
			res.Group = strings.TrimSpace(group)
			work = cleaned[m[1]:]
			groupOffset = m[1]
		}
	}

	res.Resolution = extractResolution(work)

	cutIdx := -1
	if customRegex != "" && customRegex != "auto" {
		if re, err := regexp.Compile(customRegex); err == nil {
			if m := re.FindStringSubmatchIndex(cleaned); m != nil {
				if len(m) >= 6 && m[2] >= 0 && m[4] >= 0 {
					if s, err := strconv.Atoi(cleaned[m[2]:m[3]]); err == nil {
						res.Season = s
						if s == 0 {
							res.IsSpecial = true
						}
					}
					setEpisodeFromString(&res, cleaned[m[4]:m[5]])
					if m[0] >= groupOffset {
						cutIdx = m[0] - groupOffset
					}
				} else if len(m) >= 4 && m[2] >= 0 {
					setEpisodeFromString(&res, cleaned[m[2]:m[3]])
					if m[0] >= groupOffset {
						cutIdx = m[0] - groupOffset
					}
				}
			}
		}
	}

	if res.EpisodeNum < 0 {
		if idx, ok := detectCollection(work); ok {
			res.IsCollection = true
			cutIdx = idx
		}
	}

	if res.Season == 1 && !res.IsSpecial {
		detectSeasonAndSpecial(work, &res)
	}

	if res.EpisodeNum < 0 && !res.IsCollection {
		cutIdx = extractEpisode(work, &res)
	}

	if res.Revision == 1 && res.EpisodeNum >= 0 {
		if m := reInlineRev.FindStringSubmatch(work); m != nil {
			setRevision(&res, m[1])
		}
	}

	res.Title = extractTitle(work, cutIdx)
	return res
}

func SubtitleSuffix(filename string) (lang string, ext string) {
	if m := reSubSuffix.FindStringSubmatch(filename); m != nil {
		tag := strings.ToLower(m[1])
		ext = "." + strings.ToLower(m[2])
		if mapped, ok := subLangMap[tag]; ok {
			return mapped, ext
		}
		return "", ext
	}
	return "", strings.ToLower(filepath.Ext(filename))
}

func IsVideoFile(path string) bool {
	return videoExts[strings.ToLower(filepath.Ext(path))]
}

func IsSubtitleFile(path string) bool {
	return subtitleExts[strings.ToLower(filepath.Ext(path))]
}

func SanitizePathSegment(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 {
			return -1
		}
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return ' '
		default:
			return r
		}
	}, name)
	cleaned = reMultiSpace.ReplaceAllString(cleaned, " ")
	cleaned = strings.TrimLeft(cleaned, " ")
	cleaned = strings.TrimRight(cleaned, ". ")
	return cleaned
}

func FormatEpisode(epNum int, frac string, offset int) string {
	return fmt.Sprintf("%02d%s", epNum+offset, frac)
}

func stripMediaSuffix(filename, subLang, ext string) string {
	if ext == "" || (!videoExts[ext] && !subtitleExts[ext]) {
		return filename
	}
	base := filename[:len(filename)-len(ext)]
	if subLang != "" {
		if idx := strings.LastIndexByte(base, '.'); idx >= 0 {
			base = base[:idx]
		}
	}
	return base
}

func extractResolution(s string) string {
	m := reResolution.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	switch strings.ToLower(m[1]) {
	case "2160p", "4k", "3840x2160":
		return "2160p"
	case "1080p", "1920x1080":
		return "1080p"
	case "720p", "1280x720":
		return "720p"
	default:
		return strings.ToLower(m[1])
	}
}

func detectCollection(s string) (int, bool) {
	if matches := reCollectionRange.FindAllStringSubmatchIndex(s, -1); matches != nil {
		for _, m := range matches {
			first, second := submatch(s, m, 1), submatch(s, m, 2)
			if first == "" {
				first, second = submatch(s, m, 3), submatch(s, m, 4)
			}
			a, errA := strconv.Atoi(first)
			b, errB := strconv.Atoi(second)
			if errA == nil && errB == nil && a < 1900 && b > a {
				return m[0], true
			}
		}
	}
	if m := reCollectionKeyword.FindStringIndex(s); m != nil {
		return m[0], true
	}
	return -1, false
}

func detectSeasonAndSpecial(s string, res *ParsedRelease) {
	if reSpecial.MatchString(s) {
		res.IsSpecial = true
		res.Season = 0
		return
	}
	if m := reSeasonS.FindStringSubmatch(s); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			res.Season = n
			if n == 0 {
				res.IsSpecial = true
			}
			return
		}
	}
	for _, re := range []*regexp.Regexp{reSeasonWord, reSeasonOrdinal, reSeasonCNNum} {
		if m := re.FindStringSubmatch(s); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				res.Season = n
				return
			}
		}
	}
	if m := reSeasonCNChar.FindStringSubmatch(s); m != nil {
		runes := []rune(m[1])
		if len(runes) == 1 {
			if n, ok := cnSeasonNum[runes[0]]; ok {
				res.Season = n
			}
		}
	}
}

func extractEpisode(s string, res *ParsedRelease) int {
	if m := reEpSxxExx.FindStringSubmatchIndex(s); m != nil {
		if season, err := strconv.Atoi(submatch(s, m, 1)); err == nil {
			if !res.IsSpecial {
				res.Season = season
				if season == 0 {
					res.IsSpecial = true
				}
			}
		}
		setEpisodeParts(res, submatch(s, m, 2), submatch(s, m, 3))
		setRevision(res, submatch(s, m, 4))
		return m[0]
	}

	for _, re := range []*regexp.Regexp{reEpCN, reEpPrefix, reEpSpecial} {
		if m := re.FindStringSubmatchIndex(s); m != nil {
			setEpisodeParts(res, submatch(s, m, 1), submatch(s, m, 2))
			setRevision(res, submatch(s, m, 3))
			return m[0]
		}
	}

	if matches := reEpBracket.FindAllStringSubmatchIndex(s, -1); matches != nil {
		for _, m := range matches {
			numStr := submatch(s, m, 1)
			if isLikelyYear(numStr) {
				continue
			}
			setEpisodeParts(res, numStr, submatch(s, m, 2))
			setRevision(res, submatch(s, m, 3))
			return m[0]
		}
	}

	if matches := reEpDash.FindAllStringSubmatchIndex(s, -1); matches != nil {
		for _, m := range matches {
			numStr := submatch(s, m, 1)
			if isLikelyYear(numStr) {
				continue
			}
			setEpisodeParts(res, numStr, submatch(s, m, 2))
			setRevision(res, submatch(s, m, 3))
			return m[0]
		}
	}

	trimmed := strings.TrimSpace(s)
	if m := rePureEp.FindStringSubmatch(trimmed); m != nil {
		setEpisodeParts(res, m[1], m[2])
		setRevision(res, m[3])
		return 0
	}

	return -1
}

func setEpisodeFromString(res *ParsedRelease, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		setEpisodeParts(res, raw[:dot], raw[dot+1:])
		return
	}
	setEpisodeParts(res, raw, "")
}

func setEpisodeParts(res *ParsedRelease, numStr, fracDigits string) {
	n, err := strconv.Atoi(numStr)
	if err != nil {
		return
	}
	res.EpisodeNum = n
	if fracDigits != "" {
		res.EpisodeFrac = "." + fracDigits
	} else {
		res.EpisodeFrac = ""
	}
	res.Episode = FormatEpisode(n, res.EpisodeFrac, 0)
}

func setRevision(res *ParsedRelease, revStr string) {
	if revStr == "" {
		return
	}
	if n, err := strconv.Atoi(revStr); err == nil && n >= 2 {
		res.Revision = n
	}
}

func isLikelyYear(numStr string) bool {
	if len(numStr) != 4 {
		return false
	}
	n, err := strconv.Atoi(numStr)
	return err == nil && n >= 1900 && n <= 2099
}

func extractTitle(work string, cutIdx int) string {
	raw := work
	if cutIdx == 0 {
		return ""
	}
	if cutIdx > 0 {
		raw = work[:cutIdx]
	}
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "-_./ ")
	raw = strings.TrimLeft(raw, "-_./ ")

	if (strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") && strings.Count(raw, "[") == 1) ||
		(strings.HasPrefix(raw, "【") && strings.HasSuffix(raw, "】") && strings.Count(raw, "【") == 1) {
		raw = strings.TrimPrefix(raw, "[")
		raw = strings.TrimSuffix(raw, "]")
		raw = strings.TrimPrefix(raw, "【")
		raw = strings.TrimSuffix(raw, "】")
	}

	if !strings.Contains(raw, " ") && strings.Contains(raw, ".") {
		raw = strings.ReplaceAll(raw, ".", " ")
	}
	return strings.TrimSpace(reMultiSpace.ReplaceAllString(raw, " "))
}

func submatch(s string, loc []int, group int) string {
	i := group * 2
	if i+1 >= len(loc) || loc[i] < 0 || loc[i+1] < 0 {
		return ""
	}
	return s[loc[i]:loc[i+1]]
}
