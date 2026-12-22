package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestLanguagesMatch(t *testing.T) {
	reference, err := strs(languages[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range languages[1:] {
		ui, err := strs(lang)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(ui)), slices.Sorted(maps.Keys(reference))) {
			t.Errorf("%s: interface keys differ", lang)
		}
		for key, value := range ui {
			if value == "" {
				t.Errorf("%s: %s is empty", lang, key)
			}
		}
	}
}

// Every link between pages leads somewhere, and nothing is loaded from elsewhere.
func TestLinks(t *testing.T) {
	out := t.TempDir()
	if err := build(out, "0"); err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`(?:href|src)="([^"#]*)(?:#[^"]*)?"`)
	loaded := regexp.MustCompile(`(?:src="|<link[^>]+href="|url\()https?:`)
	err := filepath.Walk(out, func(name string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(name, ".html") {
			return err
		}
		page, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if loaded.Match(page) {
			t.Errorf("%s loads an external resource", name)
		}
		for _, m := range refs.FindAllStringSubmatch(string(page), -1) {
			target := m[1]
			if target == "" || strings.Contains(target, ":") || strings.HasSuffix(target, "logo.svg") {
				continue
			}
			full := filepath.Join(filepath.Dir(name), target)
			if strings.HasSuffix(target, "/") {
				full = filepath.Join(full, "index.html")
			}
			if _, err := os.Stat(full); err != nil {
				t.Errorf("%s: broken link %q", name, target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
