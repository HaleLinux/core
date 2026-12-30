package firstboot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// What the person chose for the desktop.
const (
	night = "night"
	day   = "day"
	auto  = "auto"
)

// The desktops of Hale.
const (
	tan  = "tan"
	ada  = "ada"
	pano = "pano"
)

// looks are the packages with the two looks of Hale.
var looks = map[string]string{night: "org.halelinux.gece.desktop", day: "org.halelinux.gunduz.desktop"}

// look writes the look into the settings of a home folder that has no name yet, so
// that there is no moment in which the desktop starts with another one. Plasma
// makes everything else from these keys before it shows its first picture. With
// auto it finds out itself whether it is night, at the time of the login.
func (s *Setup) look(a *Account, home string) error {
	content := "\n[KDE]\nAutomaticLookAndFeel=true\n"
	if name, ok := looks[s.plan.Look]; ok {
		content = "\n[KDE]\nAutomaticLookAndFeel=false\nLookAndFeelPackage=" + name + "\n"
	}
	dir := filepath.Join(home, ".config")
	if err := s.folder(a, dir); err != nil {
		return err
	}
	// The first files may have settings already. In a file of KDE a group can come
	// twice, and what is written later counts.
	return s.give(a, filepath.Join(dir, "kdeglobals"), content, os.O_APPEND)
}

// style makes the desktop that was chosen the first design of the person, in a home
// folder that has no name yet.
func (s *Setup) style(a *Account, home string) error {
	config := filepath.Join(home, ".config")
	dir := filepath.Join(config, "hale")
	if err := errors.Join(s.folder(a, config), s.folder(a, dir)); err != nil {
		return err
	}
	return s.give(a, filepath.Join(dir, "design.json"), `{"version": 1, "style": "`+s.plan.Style+`"}`+"\n", os.O_TRUNC)
}

// folder makes a folder of the person, or takes the one that the first files brought.
func (s *Setup) folder(a *Account, dir string) error {
	s.before()
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.Join(err, errors.New("the folder for settings is not a folder"))
	}
	return os.Lchown(dir, int(a.UID), int(a.GID))
}

// give writes a file of the person.
func (s *Setup) give(a *Account, name, content string, how int) error {
	s.before()
	f, err := os.OpenFile(name, how|os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Chown(int(a.UID), int(a.GID)), f.Close())
}

// design turns the chosen desktop into the settings of the person, with their rights,
// so that the first picture has it. What needs a running desktop, and everything that
// does not work here, is done at the login.
func (s *Setup) design(ctx context.Context, who *Account) {
	const program = "/usr/bin/hale-design"
	if !isFile(s.path(program)) {
		s.Log.Warn("the program for the design is not installed")
		return
	}
	s.try("design", s.must(ctx, Command{Args: []string{program, "refresh"}, As: who, Limit: time.Minute}))
}

const (
	avatars    = "usr/share/hale/avatars"
	accounts   = "var/lib/AccountsService"
	maxPicture = 4 << 20
)

// picture gives the account its picture, where the login screen, Plasma and the
// settings look for it. Without one the ring stays empty.
func (s *Setup) picture() error {
	u := s.plan.User
	if u.Picture == "" {
		return nil
	}
	f, err := os.Open(s.path(filepath.Join(avatars, u.Picture+".png")))
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxPicture+1))
	if err != nil {
		return err
	}
	if len(raw) > maxPicture {
		return errors.New("the picture is too large")
	}
	size, err := png.DecodeConfig(bytes.NewReader(raw))
	if err == nil && (size.Width > 2048 || size.Height > 2048) {
		err = fmt.Errorf("the picture has %d x %d dots", size.Width, size.Height)
	}
	if err == nil {
		_, err = png.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return err
	}
	icon, entry := accounts+"/icons/"+u.Name, accounts+"/users/"+u.Name
	if err := s.write(icon, string(raw), 0o644); err != nil {
		return err
	}
	old, err := os.ReadFile(s.path(entry))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// Only root looks in there.
	if err := os.MkdirAll(filepath.Dir(s.path(entry)), 0o700); err != nil {
		return err
	}
	return s.write(entry, withIcon(string(old), "/"+icon), 0o600)
}

// withIcon sets the picture in the entry of an account and keeps the rest.
func withIcon(entry, icon string) string {
	const group = "[User]"
	line := "Icon=" + icon + "\n"
	var out strings.Builder
	set := false
	for l := range strings.Lines(entry) {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "Icon=") {
			continue
		}
		out.WriteString(strings.TrimRight(l, "\n") + "\n")
		if t == group && !set {
			out.WriteString(line)
			set = true
		}
	}
	if !set {
		out.WriteString(group + "\n" + line)
	}
	return out.String()
}
