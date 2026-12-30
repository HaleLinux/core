package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// themes is a pretend program for the design.
type themes struct {
	mu    sync.Mutex
	fresh []string
	fails error
	asked int
	seen  int
}

func (d *themes) Themes(context.Context) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked++
	return d.fresh, d.fails
}

func (d *themes) Seen(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen++
	return nil
}

func (d *themes) counts() (asked, seen int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.asked, d.seen
}

// New themes are told once. Only a click opens something.
func TestNewThemesAreTold(t *testing.T) {
	for lang, want := range map[string]string{
		"tr": "Yeni temalar geldi | Masaüstün aynı kaldı. İstersen birini dene, beğenmezsen geri dön. | Temalara bak",
		"en": "New themes are here | Your desktop is the same as before. Try one if you like, and go back if it is not for you. | See the themes",
	} {
		r := setUp(t, func(r *rig) { r.lang, r.themes.fresh = lang, []string{"tan", "ada", "pano"} })
		r.soon("the message", func() bool { return slices.Equal(r.board.all(), []string{want}) })
		r.soon("it is noted", func() bool { _, seen := r.themes.counts(); return seen == 1 })
		if len(r.center) > 0 {
			t.Errorf("opened by itself: %q", r.center)
		}
		r.board.choose("open")
		if !slices.Equal(r.center, []string{"look token"}) {
			t.Errorf("the click did %q", r.center)
		}
		if asked, _ := r.themes.counts(); asked != 1 {
			t.Errorf("asked %d times", asked)
		}
	}
}

func TestNothingNewIsNotTold(t *testing.T) {
	for _, fails := range []error{nil, errors.New("no answer in time")} {
		r := setUp(t, func(r *rig) { r.themes.fails = fails })
		r.soon("the question", func() bool { asked, _ := r.themes.counts(); return asked == 1 })
		time.Sleep(20 * time.Millisecond)
		if _, seen := r.themes.counts(); seen > 0 || len(r.board.all()) > 0 {
			t.Errorf("%v: %q, noted %d times", fails, r.board.all(), seen)
		}
	}
}

// What the program says. One that does not know the question is no error.
func TestDesigner(t *testing.T) {
	dir := t.TempDir()
	program := func(name, script string) Designer {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return Designer(file)
	}
	good := program("good", `[ "$*" = "news seen" ] && exec touch "$0.seen"; [ "$*" = news ] && echo '{"ok": true, "themes": [{"name": "tan", "title": {"tr": "Tan", "en": "Tan"}}, {"name": "ada"}]}'`)
	if got, err := good.Themes(t.Context()); err != nil || !slices.Equal(got, []string{"tan", "ada"}) {
		t.Errorf("%q, %v", got, err)
	}
	if err := good.Seen(t.Context()); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(string(good) + ".seen"); err != nil {
		t.Error(err)
	}
	for name, d := range map[string]Designer{
		"none":    Designer(filepath.Join(dir, "nowhere")),
		"told":    program("told", `echo '{"ok": true, "themes": []}'`),
		"old":     program("old", `echo '{"ok": false, "errors": []}'; exit 2`),
		"strange": program("strange", `echo hello`),
	} {
		if got, err := d.Themes(t.Context()); err != nil || len(got) > 0 {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	soon, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := program("slow", "exec sleep 20").Themes(soon); err == nil {
		t.Error("a program that hangs was taken for one without news")
	}
}
