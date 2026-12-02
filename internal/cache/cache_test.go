package cache

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// useTempCacheDir points os.UserCacheDir at a temporary directory.
func useTempCacheDir(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", tmp)
	case "darwin", "ios":
		t.Setenv("HOME", tmp)
		tmp = filepath.Join(tmp, "Library", "Caches")
	default:
		t.Setenv("XDG_CACHE_HOME", tmp)
	}
	return filepath.Join(tmp, cacheDir)
}

type sample struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestSaveAndLoad(t *testing.T) {
	d := useTempCacheDir(t)

	in := sample{Name: "devices", Count: 3}
	if err := Save("devices", in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, "devices.json")); err != nil {
		t.Fatalf("cache file not created: %v", err)
	}

	var out sample
	if err := Load("devices", &out); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out != in {
		t.Errorf("Load = %+v, want %+v", out, in)
	}

	// No temp files should remain after an atomic save.
	matches, _ := filepath.Glob(filepath.Join(d, "*.tmp"))
	if len(matches) != 0 {
		t.Errorf("leftover temp files: %v", matches)
	}
}

func TestSaveOverwrites(t *testing.T) {
	useTempCacheDir(t)

	if err := Save("scenes", sample{Name: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := Save("scenes", sample{Name: "new"}); err != nil {
		t.Fatal(err)
	}
	var out sample
	if err := Load("scenes", &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "new" {
		t.Errorf("Name = %q, want new", out.Name)
	}
}

func TestLoadNotExist(t *testing.T) {
	useTempCacheDir(t)

	var out sample
	err := Load("missing", &out)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want os.ErrNotExist", err)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	d := useTempCacheDir(t)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out sample
	if err := Load("broken", &out); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestSaveUnmarshalableValue(t *testing.T) {
	useTempCacheDir(t)
	if err := Save("bad", make(chan int)); err == nil {
		t.Error("expected marshal error")
	}
}

func TestClear(t *testing.T) {
	useTempCacheDir(t)

	if err := Save("devices", sample{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := Clear("devices"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	var out sample
	if err := Load("devices", &out); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after Clear, Load err = %v, want os.ErrNotExist", err)
	}

	// Clearing a missing file is not an error.
	if err := Clear("devices"); err != nil {
		t.Errorf("Clear on missing file: %v", err)
	}
}

func TestClearAll(t *testing.T) {
	useTempCacheDir(t)

	for _, name := range []string{"devices", "scenes", "other"} {
		if err := Save(name, sample{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ClearAll(); err != nil {
		t.Fatalf("ClearAll: %v", err)
	}
	var out sample
	for _, name := range []string{"devices", "scenes"} {
		if err := Load(name, &out); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists after ClearAll (err=%v)", name, err)
		}
	}
	// ClearAll only touches devices/scenes.
	if err := Load("other", &out); err != nil {
		t.Errorf("other should remain: %v", err)
	}
}
