package renamer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/misaka10843/autobgm/internal/parser"
)

type LibraryFolder struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsCompliant bool   `json:"is_compliant"`
	NeedsRename bool   `json:"needs_rename"`
}

type DryRunItem struct {
	OriginalName string `json:"original_name"`
	RelativePath string `json:"relative_path"`
	FullPath     string `json:"full_path"`
	NewName      string `json:"new_name"`
	TargetPath   string `json:"target_path"`
	TargetDir    string `json:"target_dir"`
	Season       int    `json:"season"`
	Episode      string `json:"episode"`
	Ext          string `json:"ext"`
	Status       string `json:"status"`
	Conflict     bool   `json:"conflict"`
}

type RenameMapping struct {
	FullPath   string `json:"full_path"`
	TargetPath string `json:"target_path"`
}

var libraryIgnorePrefixes = []string{
	"tvshow.nfo", "season.nfo", "fanart", "poster", "banner",
	"logo", "clearart", "landscape", "theme.mp3", "theme.mp4",
	"backdrops", ".mikan_staging",
}

func isLibraryMediaFile(name string) bool {
	lower := strings.ToLower(name)
	return parser.IsVideoFile(name) || parser.IsSubtitleFile(name) || strings.HasSuffix(lower, ".nfo")
}

func hasIgnorePrefix(lower string) bool {
	for _, p := range libraryIgnorePrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return strings.HasPrefix(lower, "season")
}

func isCompliantDirName(lower string) bool {
	if strings.HasPrefix(lower, "season ") {
		return true
	}
	switch lower {
	case "specials", "sp", "scans", "extras", "featurettes":
		return true
	}
	return false
}

func ListLibraryFolders(rootPath string) ([]LibraryFolder, error) {
	info, err := os.Stat(rootPath)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", rootPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", rootPath)
	}

	entries, err := os.ReadDir(rootPath)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", rootPath, err)
	}

	folders := make([]LibraryFolder, 0)
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		itemPath := filepath.Join(rootPath, name)
		isCompliant := false
		needsRename := false
		if subEntries, err := os.ReadDir(itemPath); err == nil {
			for _, sub := range subEntries {
				dl := strings.ToLower(sub.Name())
				if sub.IsDir() {
					if isCompliantDirName(dl) {
						isCompliant = true
					}
				} else if isLibraryMediaFile(sub.Name()) && !hasIgnorePrefix(dl) {
					needsRename = true
				}
			}
		}
		folders = append(folders, LibraryFolder{
			Name:        name,
			Path:        itemPath,
			IsCompliant: isCompliant,
			NeedsRename: needsRename,
		})
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})
	return folders, nil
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
		if !isLibraryMediaFile(name) {
			return nil
		}
		if lower == "tvshow.nfo" || lower == "theme.mp4" || (strings.HasPrefix(lower, "season") && strings.HasSuffix(lower, ".nfo")) {
			return nil
		}

		isSub := parser.IsSubtitleFile(name)
		relPath, err := filepath.Rel(folderPath, filepath.Dir(p))
		if err != nil || relPath == "." {
			relPath = ""
		}

		subLang, ext := parser.SubtitleSuffix(name)
		if ext == "" {
			ext = strings.ToLower(filepath.Ext(name))
		}
		suffix := ext
		if isSub && subLang != "" {
			suffix = "." + subLang + ext
		}

		parsed := parser.ParseRelease(name, customRegex)
		if parsed.EpisodeNum < 0 {
			items = append(items, DryRunItem{
				OriginalName: name,
				RelativePath: relPath,
				FullPath:     p,
				NewName:      "解析失败",
				TargetDir:    folderPath,
				Season:       parsed.Season,
				Ext:          suffix,
				Status:       "error",
			})
			return nil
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
			RelativePath: relPath,
			FullPath:     p,
			NewName:      newName,
			TargetPath:   targetPath,
			TargetDir:    folderPath,
			Season:       parsed.Season,
			Episode:      parsed.Episode,
			Ext:          suffix,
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

func DeleteLocalFile(filePath string) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", filePath)
	}
	return os.Remove(filePath)
}
