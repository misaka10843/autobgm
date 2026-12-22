package rss

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/misaka10843/autobgm/internal/model"
	"github.com/misaka10843/autobgm/internal/parser"
)

type LocalEpisodeScan struct {
	Folder     string `json:"folder"`
	Exists     bool   `json:"exists"`
	Episodes   []int  `json:"episodes"`
	MaxEpisode int    `json:"max_episode"`
	Missing    []int  `json:"missing"`
}

func ScanLocalEpisodes(localMediaPath, title, year string, season, seasonOffset int, episodeType model.EpisodeType, renameRegex string) LocalEpisodeScan {
	result := LocalEpisodeScan{
		Episodes: []int{},
		Missing:  []int{},
	}
	if strings.TrimSpace(localMediaPath) == "" || strings.TrimSpace(title) == "" {
		return result
	}

	folderName := parser.SanitizePathSegment(title)
	if y := strings.TrimSpace(year); y != "" {
		folderName = fmt.Sprintf("%s (%s)", folderName, y)
	}
	targetDir := filepath.Join(localMediaPath, folderName)
	if episodeType != model.EpisodeTypeMovie {
		targetSeason := season + seasonOffset
		if targetSeason < 0 {
			targetSeason = 0
		}
		seasonDir := fmt.Sprintf("Season %d", targetSeason)
		if targetSeason == 0 {
			seasonDir = "Specials"
		}
		targetDir = filepath.Join(targetDir, seasonDir)
	}
	result.Folder = targetDir

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return result
	}
	result.Exists = true

	seen := make(map[int]bool)
	for _, entry := range entries {
		if entry.IsDir() || !parser.IsVideoFile(entry.Name()) {
			continue
		}
		parsed := parser.ParseRelease(entry.Name(), renameRegex)
		if parsed.EpisodeNum >= 0 && !seen[parsed.EpisodeNum] {
			seen[parsed.EpisodeNum] = true
			result.Episodes = append(result.Episodes, parsed.EpisodeNum)
			if parsed.EpisodeNum > result.MaxEpisode {
				result.MaxEpisode = parsed.EpisodeNum
			}
		}
	}
	sort.Ints(result.Episodes)

	for ep := 1; ep <= result.MaxEpisode; ep++ {
		if !seen[ep] {
			result.Missing = append(result.Missing, ep)
		}
	}
	return result
}
