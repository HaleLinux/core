package session

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os/exec"

	"github.com/HaleLinux/core/internal/notify"
)

// Designer is the program that keeps the design of a person.
type Designer string

// maxNews is far more than the names of all themes need.
const maxNews = 64 << 10

// Themes asks for the themes that the person has not been told of. A system whose
// program does not know the question, or that has none, has no news.
func (d Designer) Themes(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, string(d), "news")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(out, maxNews))
	if err := errors.Join(readErr, cmd.Wait(), ctx.Err()); err != nil {
		var refused *exec.ExitError
		if errors.As(err, &refused) && ctx.Err() == nil {
			return nil, nil
		}
		return nil, err
	}
	var news struct {
		OK     bool `json:"ok"`
		Themes []struct {
			Name string `json:"name"`
		} `json:"themes"`
	}
	if json.Unmarshal(raw, &news) != nil || !news.OK {
		return nil, nil
	}
	var names []string
	for _, t := range news.Themes {
		names = append(names, t.Name)
	}
	return names, nil
}

// Seen notes that the person has been told of all of them.
func (d Designer) Seen(ctx context.Context) error {
	return exec.CommandContext(ctx, string(d), "news", "seen").Run()
}

// tellNews says once after the login that there are themes the person has not heard
// of. It never opens anything by itself.
func (l *Live) tellNews() {
	l.sleep(l.Pace.AfterLogin)
	if l.News == nil || l.ctx.Err() != nil {
		return
	}
	limited := func(do func(context.Context) error) error {
		ctx, cancel := context.WithTimeout(l.ctx, busLimit)
		defer cancel()
		return do(ctx)
	}
	var themes []string
	err := limited(func(ctx context.Context) (err error) { themes, err = l.News.Themes(ctx); return err })
	if err != nil {
		l.Log.Info("whether there are new themes is not known", "error", err)
		return
	}
	if len(themes) == 0 {
		return
	}
	from := notify.Sender{Name: centerName.In(l.Lang), Entry: "org.halelinux.center"}
	shown := l.tell("", notify.Message{From: from, Title: newThemes.In(l.Lang), Text: newAbout.In(l.Lang), Stay: true,
		Actions: []notify.Action{l.action(notify.Default, seeThemes), l.action("open", seeThemes)}},
		func(action, token string) {
			l.try(action, func() error {
				return limited(func(ctx context.Context) error { return l.Center(ctx, "look", token) })
			})
		})
	if !shown {
		return // at the next login
	}
	if err := limited(l.News.Seen); err != nil {
		l.Log.Warn("the message about new themes will come again after the next login", "error", err)
	}
}
