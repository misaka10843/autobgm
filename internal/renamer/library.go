package renamer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/misaka10843/autobgm/internal/parser"
)

type DryRunItem struct {
	OriginalName string `json:"original_name"`
	FullPath     string `json:"full_path"`
	NewName      string `json:"new_name"`
	TargetPath   string `json:"target_path"`
	Season       int    `json:"season"`
	Episode      string `json:"episode"`
	Status       string `json:"status"`
	Conflict     bool   `json:"conflict"`
}

type RenameMapping struct {
	FullPath   string `json:"full_path"`
	TargetPath string `json:"target_path"`
}

func DryRunLocalLibrary(folderPath, customRegex, tmplSrc string) ([]DryRunItem, error) {
	info, err := os.Stat(folderPath)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", folderPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", folderPath)
	}
	tmpl, err := compileTemplate(tmplSrc)
	if err != nil {
		return nil, fmt.Errorf("compile template: %w", err)
	}

	items := make([]DryRunItem, 0)
	targetCounts := make(map[string]int)
	animeTitle := filepath.Base(folderPath)

	err = filepath.WalkDir(folderPath, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		lower := strings.ToLower(name)
		if lower == "tvshow.nfo" || lower == "theme.mp4" || (strings.HasPrefix(lower, "season") && strings.HasSuffix(lower, ".nfo")) {
			return nil
		}
		isVideo := parser.IsVideoFile(name)
		isSub := parser.IsSubtitleFile(name)
		if !isVideo && !isSub {
			return nil
		}

		parsed := parser.ParseRelease(name, customRegex)
		if parsed.EpisodeNum < 0 {
			items = append(items, DryRunItem{
				OriginalName: name,
				FullPath:     p,
				NewName:      "解析失败",
				Season:       parsed.Season,
				Status:       "error",
			})
			return nil
		}

		subLang, ext := parser.SubtitleSuffix(name)
		if ext == "" {
			ext = strings.ToLower(filepath.Ext(name))
		}
		suffix := ext
		if isSub && subLang != "" {
			suffix = "." + subLang + ext
		}

		var buf strings.Builder
		if err := tmpl.Execute(&buf, TemplateData{
			Title:   parser.SanitizePathSegment(animeTitle),
			Season:  parsed.Season,
			Episode: parsed.EpisodeNum,
			EpStr:   parsed.Episode,
			Group:   parsed.Group,
		}); err != nil {
			return err
		}
		stem := parser.SanitizePathSegment(strings.TrimSpace(buf.String()))
		if parsed.EpisodeFrac != "" && !strings.Contains(stem, parsed.EpisodeFrac) {
			stem += parsed.EpisodeFrac
		}
		newName := stem + suffix

		seasonDir := fmt.Sprintf("Season %d", parsed.Season)
		if parsed.Season == 0 {
			seasonDir = "Specials"
		}
		targetPath := filepath.Join(folderPath, seasonDir, newName)
		if filepath.Clean(p) == filepath.Clean(targetPath) {
			return nil
		}

		targetCounts[targetPath]++
		items = append(items, DryRunItem{
			OriginalName: name,
			FullPath:     p,
			NewName:      newName,
			TargetPath:   targetPath,
			Season:       parsed.Season,
			Episode:      parsed.Episode,
			Status:       "ok",
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", folderPath, err)
	}

	for i := range items {
		if items[i].Status == "ok" && targetCounts[items[i].TargetPath] > 1 {
			items[i].Conflict = true
		}
	}
	return items, nil
}

func ApplyLocalRename(mappings []RenameMapping) (int, error) {
	count := 0
	for _, m := range mappings {
		if m.FullPath == "" || m.TargetPath == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(m.TargetPath), 0o755); err != nil {
			return count, fmt.Errorf("create target dir: %w", err)
		}
		if err := os.Rename(m.FullPath, m.TargetPath); err != nil {
			return count, fmt.Errorf("move %s -> %s: %w", m.FullPath, m.TargetPath, err)
		}
		count++
	}
	return count, nil
}
