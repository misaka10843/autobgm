package nfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureTVShowNFO(t *testing.T) {
	dir := t.TempDir()
	animeDir := filepath.Join(dir, "16bit的感动 (2023)")

	created, err := EnsureTVShowNFO(animeDir, 413741)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created {
		t.Fatalf("expected created=true")
	}

	raw, err := os.ReadFile(filepath.Join(animeDir, "tvshow.nfo"))
	if err != nil {
		t.Fatalf("read nfo: %v", err)
	}
	content := string(raw)
	for _, want := range []string{
		`<?xml version="1.0" encoding="utf-8" standalone="yes"?>`,
		`<lockdata>false</lockdata>`,
		`<bangumiid>413741</bangumiid>`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("nfo missing %q:\n%s", want, content)
		}
	}

	if err := os.WriteFile(filepath.Join(animeDir, "tvshow.nfo"), []byte("<tvshow><title>Scraped</title></tvshow>"), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err = EnsureTVShowNFO(animeDir, 999999)
	if err != nil {
		t.Fatalf("second call error: %v", err)
	}
	if created {
		t.Fatalf("expected existing nfo not overwritten")
	}
	raw, _ = os.ReadFile(filepath.Join(animeDir, "tvshow.nfo"))
	if !strings.Contains(string(raw), "Scraped") {
		t.Fatalf("existing nfo was overwritten")
	}
}

func TestEnsureTVShowNFOSkipsZeroID(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "NoID")
	created, err := EnsureTVShowNFO(dir, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created {
		t.Fatalf("expected created=false for zero bangumiID")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected dir not created for zero bangumiID")
	}
}
