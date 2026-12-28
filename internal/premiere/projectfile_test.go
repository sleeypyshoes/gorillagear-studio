package premiere

import (
	"compress/gzip"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestANewProject(t *testing.T) {
	for _, y := range blankYears {
		path := filepath.Join(t.TempDir(), "Salt & Smoke.prproj")
		if err := newProject(path, y); err != nil {
			t.Fatal(err)
		}
		f, _ := os.Open(path)
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(z)
		f.Close()
		if text := string(raw); strings.Contains(text, "{{") || !strings.Contains(text, "Salt &amp; Smoke.prproj") {
			t.Error(y, "the file's own path isn't in it")
		}
		for d := xml.NewDecoder(strings.NewReader(string(raw))); ; {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(y, err)
			}
		}
		before, _ := os.ReadFile(path)
		if err := newProject(path, y); !errors.Is(err, fs.ErrExist) {
			t.Error("it wrote over one that was there:", err)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Error("it changed one that was there")
		}
	}
	if err := newProject(filepath.Join(t.TempDir(), "gone", "a.prproj"), 2026); err == nil {
		t.Error("no folder, and no error")
	}
}

func TestWhichPremiere(t *testing.T) {
	apps, kept := t.TempDir(), t.TempDir()
	put := func(parts ...string) {
		path := filepath.Join(parts...)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, nil, 0o644)
	}
	put(kept, "25.0", "x")
	if got := yearIn([]string{apps}, []string{kept}); got != 2025 {
		t.Error(got)
	}
	put(apps, "Adobe Premiere Pro 2026", "Adobe Premiere Pro.exe")
	put(apps, "Adobe Premiere Elements 2030", "Adobe Premiere Elements.exe")
	put(apps, "Adobe Premiere Pro 2029", "left.txt") // taken off
	if got := yearIn([]string{apps, filepath.Join(apps, "none")}, []string{kept}); got != 2026 {
		t.Error(got)
	}
	for year, want := range map[int]int{0: 2026, 2024: 2026, 2026: 2026, 2027: 2027, 2031: 2027} {
		if got := blankFor(year); got != want {
			t.Error(year, got)
		}
	}
}

func TestOneFileTwoWaysToWriteIt(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.prproj")
	os.WriteFile(a, nil, 0o644)
	if !SamePath(a, `\\?\`+a) || !SamePath(a, dir+"/./a.prproj") {
		t.Error("the same file")
	}
	if SamePath(a, filepath.Join(dir, "b.prproj")) || SamePath("", "") {
		t.Error("not the same file")
	}
}
