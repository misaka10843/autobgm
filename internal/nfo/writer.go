package nfo

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type tvShowNFO struct {
	XMLName   xml.Name `xml:"tvshow"`
	LockData  bool     `xml:"lockdata"`
	BangumiID int      `xml:"bangumiid"`
}

const xmlHeader = "<?xml version=\"1.0\" encoding=\"utf-8\" standalone=\"yes\"?>\n"

func EnsureTVShowNFO(animeDir string, bangumiID int) (bool, error) {
	if bangumiID <= 0 {
		return false, nil
	}
	target := filepath.Join(animeDir, "tvshow.nfo")
	if _, err := os.Stat(target); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("stat %s: %w", target, err)
	}

	if err := os.MkdirAll(animeDir, 0o755); err != nil {
		return false, fmt.Errorf("create anime dir %s: %w", animeDir, err)
	}

	body, err := xml.MarshalIndent(tvShowNFO{
		LockData:  false,
		BangumiID: bangumiID,
	}, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal tvshow.nfo: %w", err)
	}

	tmp, err := os.CreateTemp(animeDir, "tvshow-*.nfo.tmp")
	if err != nil {
		return false, fmt.Errorf("create temp nfo: %w", err)
	}
	tmpPath := tmp.Name()

	content := append([]byte(xmlHeader), body...)
	content = append(content, '\n')
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return false, fmt.Errorf("write temp nfo: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return false, fmt.Errorf("close temp nfo: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		os.Remove(tmpPath)
		return false, fmt.Errorf("rename temp nfo: %w", err)
	}
	return true, nil
}
