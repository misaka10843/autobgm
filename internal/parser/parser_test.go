package parser

import "testing"

func TestParseRelease(t *testing.T) {
	tests := []struct {
		name        string
		filename    string
		customRegex string
		wantGroup   string
		wantSeason  int
		wantEpisode string
		wantEpNum   int
		wantEpFrac  string
		wantRev     int
		wantRes     string
		wantSubLang string
		wantSpecial bool
		wantCollect bool
		wantTitle   string
	}{
		{
			name:        "LoliHouse standard",
			filename:    "[LoliHouse] 葬送的芙莉莲 / Sousou no Frieren - 01 [WebRip 1080p HEVC-10bit AAC].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantTitle:   "葬送的芙莉莲 / Sousou no Frieren",
		},
		{
			name:        "LoliHouse with CRC32 and half episode",
			filename:    "[LoliHouse] 葬送的芙莉莲 / Sousou no Frieren - 12.5 [WebRip 1080p HEVC-10bit AAC][A1B2C3D4].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "12.5",
			wantEpNum:   12,
			wantEpFrac:  ".5",
			wantRes:     "1080p",
			wantTitle:   "葬送的芙莉莲 / Sousou no Frieren",
		},
		{
			name:        "ANi standard CHT",
			filename:    "[ANi] 葬送的芙莉莲 - 28 [1080P][Baha][WEB-DL][AAC AVC][CHT].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpisode: "28",
			wantEpNum:   28,
			wantRes:     "1080p",
			wantTitle:   "葬送的芙莉莲",
		},
		{
			name:        "Nekomoe kissaten bracket episode",
			filename:    "[Nekomoe kissaten][Kusuriya no Hitorigoto][01][1080p][JPSC].mp4",
			wantGroup:   "Nekomoe kissaten",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantTitle:   "Kusuriya no Hitorigoto",
		},
		{
			name:        "Nekomoe kissaten v2 episode",
			filename:    "[Nekomoe kissaten][Kusuriya no Hitorigoto][04v2][1080p][JPSC].mp4",
			wantGroup:   "Nekomoe kissaten",
			wantSeason:  1,
			wantEpisode: "04",
			wantEpNum:   4,
			wantRev:     2,
			wantRes:     "1080p",
			wantTitle:   "Kusuriya no Hitorigoto",
		},
		{
			name:        "Lilith-Raws 16bit Sensation",
			filename:    "[Lilith-Raws] 16bit的感动 ANOTHER LAYER / 16bit Sensation - 01 [Baha][WEB-DL][1080p][AVC AAC][CHT][MP4].mp4",
			wantGroup:   "Lilith-Raws",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantTitle:   "16bit的感动 ANOTHER LAYER / 16bit Sensation",
		},
		{
			name:        "SweetSub bracketed Chinese title",
			filename:    "[SweetSub][迷宫饭][03][WebRip][1080P][AVC 8bit][简日双语].mp4",
			wantGroup:   "SweetSub",
			wantSeason:  1,
			wantEpisode: "03",
			wantEpNum:   3,
			wantRes:     "1080p",
			wantTitle:   "迷宫饭",
		},
		{
			name:        "Chinese fullwidth brackets",
			filename:    "【幻樱字幕组】【某番剧】【05】【GB_MP4】【1920X1080】.mp4",
			wantGroup:   "幻樱字幕组",
			wantSeason:  1,
			wantEpisode: "05",
			wantEpNum:   5,
			wantRes:     "1080p",
			wantTitle:   "某番剧",
		},
		{
			name:        "SPYxFAMILY must not match SP special",
			filename:    "[ANi] SPYxFAMILY 间谍过家家 第二季 - 03 [1080P][Baha][WEB-DL][AAC AVC][CHT].mp4",
			wantGroup:   "ANi",
			wantSeason:  2,
			wantEpisode: "03",
			wantEpNum:   3,
			wantRes:     "1080p",
			wantSpecial: false,
			wantTitle:   "SPYxFAMILY 间谍过家家 第二季",
		},
		{
			name:        "SPYxFAMILY with spaces",
			filename:    "[LoliHouse] SPY x FAMILY Season 2 - 12 [WebRip 1080p HEVC-10bit AAC].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  2,
			wantEpisode: "12",
			wantEpNum:   12,
			wantRes:     "1080p",
			wantSpecial: false,
			wantTitle:   "SPY x FAMILY Season 2",
		},
		{
			name:        "Ordinal 2nd Season",
			filename:    "[SubsPlease] Jujutsu Kaisen 2nd Season - 15 (1080p) (DEADBEEF).mkv",
			wantGroup:   "SubsPlease",
			wantSeason:  2,
			wantEpisode: "15",
			wantEpNum:   15,
			wantRes:     "1080p",
			wantTitle:   "Jujutsu Kaisen 2nd Season",
		},
		{
			name:        "Ordinal 3rd Season",
			filename:    "[LoliHouse] Re Zero 3rd Season - 08 [WebRip 720p].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  3,
			wantEpisode: "08",
			wantEpNum:   8,
			wantRes:     "720p",
			wantTitle:   "Re Zero 3rd Season",
		},
		{
			name:        "Chinese digit season 第2季 and 第05话",
			filename:    "[喵萌奶茶屋] 无职转生 第2季 第05话 [1080p].mp4",
			wantGroup:   "喵萌奶茶屋",
			wantSeason:  2,
			wantEpisode: "05",
			wantEpNum:   5,
			wantRes:     "1080p",
			wantTitle:   "无职转生 第2季",
		},
		{
			name:        "Chinese character season 第三季 and 第10集",
			filename:    "【澄空学园】某科学的超电磁炮 第三季 第10集 [1080p].mkv",
			wantGroup:   "澄空学园",
			wantSeason:  3,
			wantEpisode: "10",
			wantEpNum:   10,
			wantRes:     "1080p",
			wantTitle:   "某科学的超电磁炮 第三季",
		},
		{
			name:        "S02E09 dot-separated",
			filename:    "Sousou.no.Frieren.S02E09.2160p.WEB-DL.mkv",
			wantSeason:  2,
			wantEpisode: "09",
			wantEpNum:   9,
			wantRes:     "2160p",
			wantTitle:   "Sousou no Frieren",
		},
		{
			name:        "S01E12.5 half episode",
			filename:    "Anime.Title.S01E12.5.1080p.mkv",
			wantSeason:  1,
			wantEpisode: "12.5",
			wantEpNum:   12,
			wantEpFrac:  ".5",
			wantRes:     "1080p",
			wantTitle:   "Anime Title",
		},
		{
			name:        "OVA with episode number",
			filename:    "[LoliHouse] Violet Evergarden OVA 01 [BDRip 1080p HEVC-10bit FLAC].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  0,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantSpecial: true,
			wantTitle:   "Violet Evergarden",
		},
		{
			name:        "OAD special",
			filename:    "[SweetSub][Mahoutsukai no Yome OAD][02][1080p].mkv",
			wantGroup:   "SweetSub",
			wantSeason:  0,
			wantEpisode: "02",
			wantEpNum:   2,
			wantRes:     "1080p",
			wantSpecial: true,
			wantTitle:   "Mahoutsukai no Yome OAD",
		},
		{
			name:        "SP token special",
			filename:    "[VCB-Studio] K-On!! - SP01 [Ma10p_1080p].mkv",
			wantGroup:   "VCB-Studio",
			wantSeason:  0,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantSpecial: true,
			wantTitle:   "K-On!!",
		},
		{
			name:        "Special keyword",
			filename:    "[Group] Bocchi the Rock Special [01][4K].mkv",
			wantGroup:   "Group",
			wantSeason:  0,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "2160p",
			wantSpecial: true,
			wantTitle:   "Bocchi the Rock Special",
		},
		{
			name:        "EP prefix",
			filename:    "[Group] Bleach EP366 [1080p].mp4",
			wantGroup:   "Group",
			wantSeason:  1,
			wantEpisode: "366",
			wantEpNum:   366,
			wantRes:     "1080p",
			wantTitle:   "Bleach",
		},
		{
			name:        "E prefix",
			filename:    "[Group] One Piece E1080 [1080p].mkv",
			wantGroup:   "Group",
			wantSeason:  1,
			wantEpisode: "1080",
			wantEpNum:   1080,
			wantRes:     "1080p",
			wantTitle:   "One Piece",
		},
		{
			name:        "Pure numeric mp4",
			filename:    "01.mp4",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantTitle:   "",
		},
		{
			name:        "Pure numeric half episode",
			filename:    "12.5.mkv",
			wantSeason:  1,
			wantEpisode: "12.5",
			wantEpNum:   12,
			wantEpFrac:  ".5",
			wantTitle:   "",
		},
		{
			name:        "Subtitle file .sc.ass",
			filename:    "[Nekomoe kissaten][Kusuriya no Hitorigoto][01][1080p].sc.ass",
			wantGroup:   "Nekomoe kissaten",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRes:     "1080p",
			wantSubLang: "zh-Hans",
			wantTitle:   "Kusuriya no Hitorigoto",
		},
		{
			name:        "Subtitle file .cht.srt",
			filename:    "[LoliHouse] Frieren - 05 [1080p].cht.srt",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "05",
			wantEpNum:   5,
			wantRes:     "1080p",
			wantSubLang: "zh-Hant",
			wantTitle:   "Frieren",
		},
		{
			name:        "Subtitle file .jpn.ass",
			filename:    "Frieren.S01E05.jpn.ass",
			wantSeason:  1,
			wantEpisode: "05",
			wantEpNum:   5,
			wantSubLang: "ja",
			wantTitle:   "Frieren",
		},
		{
			name:        "Batch collection range 01-12",
			filename:    "[LoliHouse] 葬送的芙莉莲 / Sousou no Frieren [01-28 合集][WebRip 1080p HEVC-10bit AAC]",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "",
			wantEpNum:   -1,
			wantRes:     "1080p",
			wantCollect: true,
			wantTitle:   "葬送的芙莉莲 / Sousou no Frieren",
		},
		{
			name:        "Batch collection unbracketed range 01-12",
			filename:    "[LoliHouse] Sousou no Frieren 01-12 [WebRip 1080p]",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "",
			wantEpNum:   -1,
			wantRes:     "1080p",
			wantCollect: true,
			wantTitle:   "Sousou no Frieren",
		},
		{
			name:        "Batch collection keyword only",
			filename:    "[VCB-Studio] 轻音少女 合集 [BDRip 1080p]",
			wantGroup:   "VCB-Studio",
			wantSeason:  1,
			wantEpisode: "",
			wantEpNum:   -1,
			wantRes:     "1080p",
			wantCollect: true,
			wantTitle:   "轻音少女",
		},
		{
			name:        "Custom regex 1 group (episode only)",
			filename:    "[WeirdGroup] MyShow #07 (1080p).mkv",
			customRegex: `#(\d+)`,
			wantGroup:   "WeirdGroup",
			wantSeason:  1,
			wantEpisode: "07",
			wantEpNum:   7,
			wantRes:     "1080p",
			wantTitle:   "MyShow",
		},
		{
			name:        "Custom regex 2 groups (season and episode)",
			filename:    "[WeirdGroup] MyShow 2x14 (1080p).mkv",
			customRegex: `(\d+)x(\d+)`,
			wantGroup:   "WeirdGroup",
			wantSeason:  2,
			wantEpisode: "14",
			wantEpNum:   14,
			wantRes:     "1080p",
			wantTitle:   "MyShow",
		},
		{
			name:        "Custom regex auto falls back to builtin",
			filename:    "[ANi] 葬送的芙莉莲 - 02 [1080P].mp4",
			customRegex: "auto",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpisode: "02",
			wantEpNum:   2,
			wantRes:     "1080p",
			wantTitle:   "葬送的芙莉莲",
		},
		{
			name:        "Bracketed END tag",
			filename:    "[SweetSub][某番剧][12 END][1080p].mp4",
			wantGroup:   "SweetSub",
			wantSeason:  1,
			wantEpisode: "12",
			wantEpNum:   12,
			wantRes:     "1080p",
			wantTitle:   "某番剧",
		},
		{
			name:        "Title with 86 does not confuse episode",
			filename:    "[LoliHouse] 86 -Eighty Six- - 11 [WebRip 1080p].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "11",
			wantEpNum:   11,
			wantRes:     "1080p",
			wantTitle:   "86 -Eighty Six",
		},
		{
			name:        "Revision 1v2 bracket",
			filename:    "[ANi] Sample [01v2][1080P].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRev:     2,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Revision dash 01v2",
			filename:    "[ANi] Sample - 01v2 [1080P].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRev:     2,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Revision S01E01v2",
			filename:    "[LoliHouse] Sample S01E01v2 [1080p].mkv",
			wantGroup:   "LoliHouse",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRev:     2,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Revision E01v3",
			filename:    "[Group] Sample E01v3 [1080p].mkv",
			wantGroup:   "Group",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRev:     3,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Revision pure numeric 1v2",
			filename:    "1v2.mp4",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantRev:     2,
			wantTitle:   "",
		},
		{
			name:        "Single-digit range collection 1-12",
			filename:    "[ANi] Sample 1-12 [1080P].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpNum:   -1,
			wantCollect: true,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Bracketed single-digit range collection [1-12]",
			filename:    "[ANi] Sample [1-12][1080P].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpNum:   -1,
			wantCollect: true,
			wantRes:     "1080p",
			wantTitle:   "Sample",
		},
		{
			name:        "Year range 2024-2025 is not collection",
			filename:    "[ANi] Sample (2024-2025) - 01 [1080P].mp4",
			wantGroup:   "ANi",
			wantSeason:  1,
			wantEpisode: "01",
			wantEpNum:   1,
			wantCollect: false,
			wantRes:     "1080p",
			wantTitle:   "Sample (2024-2025)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseRelease(tc.filename, tc.customRegex)
			if got.Group != tc.wantGroup {
				t.Errorf("Group = %q, want %q", got.Group, tc.wantGroup)
			}
			if got.Season != tc.wantSeason {
				t.Errorf("Season = %d, want %d", got.Season, tc.wantSeason)
			}
			if got.Episode != tc.wantEpisode {
				t.Errorf("Episode = %q, want %q", got.Episode, tc.wantEpisode)
			}
			if got.EpisodeNum != tc.wantEpNum {
				t.Errorf("EpisodeNum = %d, want %d", got.EpisodeNum, tc.wantEpNum)
			}
			if got.EpisodeFrac != tc.wantEpFrac {
				t.Errorf("EpisodeFrac = %q, want %q", got.EpisodeFrac, tc.wantEpFrac)
			}
			wantRev := tc.wantRev
			if wantRev == 0 {
				wantRev = 1
			}
			if got.Revision != wantRev {
				t.Errorf("Revision = %d, want %d", got.Revision, wantRev)
			}
			if got.Resolution != tc.wantRes {
				t.Errorf("Resolution = %q, want %q", got.Resolution, tc.wantRes)
			}
			if got.SubLang != tc.wantSubLang {
				t.Errorf("SubLang = %q, want %q", got.SubLang, tc.wantSubLang)
			}
			if got.IsSpecial != tc.wantSpecial {
				t.Errorf("IsSpecial = %v, want %v", got.IsSpecial, tc.wantSpecial)
			}
			if got.IsCollection != tc.wantCollect {
				t.Errorf("IsCollection = %v, want %v", got.IsCollection, tc.wantCollect)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("Title = %q, want %q", got.Title, tc.wantTitle)
			}
		})
	}
}

func TestSubtitleSuffix(t *testing.T) {
	tests := []struct {
		filename string
		wantLang string
		wantExt  string
	}{
		{"ep01.sc.ass", "zh-Hans", ".ass"},
		{"ep01.CHS.ASS", "zh-Hans", ".ass"},
		{"ep01.gb.srt", "zh-Hans", ".srt"},
		{"ep01.zh-cn.ssa", "zh-Hans", ".ssa"},
		{"ep01.ts.vtt", "zh-Hans", ".vtt"},
		{"ep01.tc.ass", "zh-Hant", ".ass"},
		{"ep01.cht.srt", "zh-Hant", ".srt"},
		{"ep01.big5.ass", "zh-Hant", ".ass"},
		{"ep01.zh-tw.ass", "zh-Hant", ".ass"},
		{"ep01.zh-hk.srt", "zh-Hant", ".srt"},
		{"ep01.jp.ass", "ja", ".ass"},
		{"ep01.jpn.srt", "ja", ".srt"},
		{"ep01.en.vtt", "en", ".vtt"},
		{"ep01.eng.ass", "en", ".ass"},
		{"ep01.1080p.ass", "", ".ass"},
		{"ep01.ass", "", ".ass"},
		{"ep01.MP4", "", ".mp4"},
		{"noext", "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.filename, func(t *testing.T) {
			lang, ext := SubtitleSuffix(tc.filename)
			if lang != tc.wantLang || ext != tc.wantExt {
				t.Errorf("SubtitleSuffix(%q) = (%q, %q), want (%q, %q)", tc.filename, lang, ext, tc.wantLang, tc.wantExt)
			}
		})
	}
}

func TestFileTypeHelpers(t *testing.T) {
	videoFiles := []string{"a.mkv", "a.MP4", "dir/a.avi", "a.ts", "a.wmv", "a.flv", "a.mov"}
	for _, f := range videoFiles {
		if !IsVideoFile(f) {
			t.Errorf("IsVideoFile(%q) = false, want true", f)
		}
		if IsSubtitleFile(f) {
			t.Errorf("IsSubtitleFile(%q) = true, want false", f)
		}
	}

	subFiles := []string{"a.ass", "a.SRT", "dir/a.ssa", "a.vtt"}
	for _, f := range subFiles {
		if !IsSubtitleFile(f) {
			t.Errorf("IsSubtitleFile(%q) = false, want true", f)
		}
		if IsVideoFile(f) {
			t.Errorf("IsVideoFile(%q) = true, want false", f)
		}
	}

	if IsVideoFile("tvshow.nfo") || IsSubtitleFile("tvshow.nfo") {
		t.Errorf("tvshow.nfo should be neither video nor subtitle")
	}
}

func TestSanitizePathSegment(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Re:Zero", "Re Zero"},
		{`a<b>c:d"e/f\g|h?i*j`, "a b c d e f g h i j"},
		{"Title... ", "Title"},
		{"  Spaced Title . . ", "Spaced Title"},
		{"Normal Anime (2024)", "Normal Anime (2024)"},
	}

	for _, tc := range tests {
		if got := SanitizePathSegment(tc.in); got != tc.want {
			t.Errorf("SanitizePathSegment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatEpisode(t *testing.T) {
	tests := []struct {
		epNum  int
		frac   string
		offset int
		want   string
	}{
		{1, "", 0, "01"},
		{12, "", 0, "12"},
		{12, ".5", 0, "12.5"},
		{100, "", 0, "100"},
		{13, "", -12, "01"},
		{1, ".5", 12, "13.5"},
	}

	for _, tc := range tests {
		if got := FormatEpisode(tc.epNum, tc.frac, tc.offset); got != tc.want {
			t.Errorf("FormatEpisode(%d, %q, %d) = %q, want %q", tc.epNum, tc.frac, tc.offset, got, tc.want)
		}
	}
}
