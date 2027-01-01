package connect

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/storeloc"
)

// ThisSystem describes the computer graphvein runs on.
func ThisSystem() (System, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return System{}, fmt.Errorf("finding the home folder: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return System{}, fmt.Errorf("finding the running program: %w", err)
	}
	child := childEnvironment()
	return System{
		OS: runtime.GOOS, Home: home, Executable: exe,
		Getenv: os.Getenv, ReadFile: os.ReadFile, LookPath: exec.LookPath,
		Exists: func(p string) bool { _, err := os.Stat(p); return err == nil },
		List: func(folder string) (names []string) {
			entries, err := os.ReadDir(folder)
			if err != nil {
				return nil
			}
			names = []string{}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			return names
		},
		Resolve: resolve,
		Abs: func(p string) string {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
			return p
		},
		SameFile: func(a, b string) bool {
			x, err := os.Stat(a)
			if err != nil {
				return false
			}
			y, err := os.Stat(b)
			return err == nil && os.SameFile(x, y)
		},
		Locked: locked,
		IndexVariables: func(folder string) []string {
			return storeloc.Variables(folder, os.Getenv)
		},
		Version: func(program string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, program, "--version")
			// Not in the repository, whose files could be taken for programs.
			cmd.Dir, cmd.Env = home, child
			cmd.WaitDelay = time.Second
			out, err := cmd.Output()
			return string(out), err
		},
	}, nil
}

// childEnvironment is the environment of the programs Graphvein starts here.
// With the added variable, cmd.exe and Windows do not look for a program in
// the current folder: a repository could hold a node.cmd, which claude.cmd
// would then run.
func childEnvironment() []string {
	return append(os.Environ(), "NoDefaultCurrentDirectoryInExePath=1")
}

// locked says why file must not be written: writing it would take it, or its
// other name, away from its user.
func locked(name string) string {
	name = filepath.FromSlash(name)
	file := resolve(name)
	info, err := os.Lstat(file)
	if err != nil {
		// A new file: its folder, or the nearest one that exists.
		dir := filepath.Dir(file)
		for err != nil && dir != filepath.Dir(dir) {
			if info, err = os.Stat(dir); err != nil {
				dir = filepath.Dir(dir)
			}
		}
		if err == nil && !ownFile(info) {
			return fmt.Sprintf("the folder %s belongs to another user", dir)
		}
		return ""
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, _ := os.Readlink(file)
		return fmt.Sprintf("%s is a link to %s, which does not exist", name, filepath.FromSlash(target))
	case !ownFile(info):
		return name + " belongs to another user"
	case info.Mode().Perm()&0o200 == 0:
		return name + " is read-only"
	case hardLinked(info):
		return name + " has a second name (a hard link), which would keep the old text"
	}
	return ""
}

// resolve follows symbolic links, also for a file that does not exist yet.
func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if dir := filepath.Dir(p); dir != p {
		return filepath.Join(resolve(dir), filepath.Base(p))
	}
	return p
}

// Apply makes the change of a plan the user agreed to: it runs the agent's
// commands, or writes the settings file. It returns the copy of the file as
// it was, "" when there was none.
func (p Plan) Apply(stdout, stderr io.Writer, now time.Time) (backup string, err error) {
	if p.Manual != "" {
		return "", errors.New(p.Manual)
	}
	if len(p.Commands) == 0 {
		return p.write(now)
	}
	if !p.New {
		// As it is now: the agent may have written to it since the plan.
		if backup, _, err = keep(resolve(filepath.FromSlash(p.File)), now); err != nil {
			return "", fmt.Errorf("keeping a copy of %s: %w", p.shown(p.File), err)
		}
	}
	for i, c := range p.Commands {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = p.Target.Path, stdout, stderr
		cmd.Env = childEnvironment()
		if err := cmd.Run(); err != nil {
			if i > 0 && p.State == Change {
				return backup, fmt.Errorf("running %s: %w\nThe old entry was removed and the new one was not added. To add it, run in %s:\n  %s", strings.Join(c[:3], " "), err, p.Target.Path, p.again)
			}
			return backup, fmt.Errorf("running %s: %w", strings.Join(c[:3], " "), err)
		}
	}
	return backup, nil
}

// keep copies a settings file next to it, with the same access rights.
func keep(file string, now time.Time) (backup string, mode fs.FileMode, err error) {
	info, err := os.Stat(file)
	if err != nil {
		return "", 0, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", 0, err
	}
	first := file + ".before-graphvein-" + now.Format("20060102-150405")
	backup = first
	for n := 2; ; n++ {
		err = create(backup, data, info.Mode().Perm())
		if !errors.Is(err, fs.ErrExist) || n > 99 {
			return backup, info.Mode().Perm(), err
		}
		backup = fmt.Sprintf("%s-%d", first, n) // two changes within a second
	}
}

func (p Plan) write(now time.Time) (string, error) {
	if p.After == nil {
		return "", errors.New("there is no change to write")
	}
	if why := locked(p.File); why != "" {
		return "", errors.New(why)
	}
	file := resolve(filepath.FromSlash(p.File)) // a linked file stays a link
	mode, backup := fs.FileMode(0o600), ""
	current, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist) && p.New:
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return "", fmt.Errorf("creating the folder of %s: %w", p.shown(p.File), err)
		}
	case err != nil:
		return "", fmt.Errorf("reading %s: %w", p.shown(p.File), err)
	case p.New || !bytes.Equal(current, p.Before):
		return "", fmt.Errorf("%s changed in the meantime; run the command again", p.shown(p.File))
	default:
		if backup, mode, err = keep(file, now); err != nil {
			return "", fmt.Errorf("keeping a copy of %s: %w", p.shown(p.File), err)
		}
	}
	// A whole new file takes the old one's place, so the agent never reads
	// half of it.
	sweep(file, now)
	next := fmt.Sprintf("%s.graphvein-%d", file, os.Getpid())
	if err := create(next, p.After, mode); err != nil {
		return backup, fmt.Errorf("writing %s: %w", p.shown(p.File), err)
	}
	// The agent may have written while the copy was made.
	if now, err := os.ReadFile(file); p.New != errors.Is(err, fs.ErrNotExist) || !p.New && !bytes.Equal(now, p.Before) {
		_ = os.Remove(next)
		return backup, fmt.Errorf("%s changed in the meantime; run the command again", p.shown(p.File))
	}
	if err := os.Rename(next, file); err != nil {
		_ = os.Remove(next)
		return backup, fmt.Errorf("writing %s: %w", p.shown(p.File), err)
	}
	return backup, nil
}

// sweep deletes the new files that stopped runs left beside a settings file:
// FILE.graphvein-PID, older than a day, whose process is gone. They hold the
// whole settings.
func sweep(file string, now time.Time) {
	entries, _ := os.ReadDir(filepath.Dir(file))
	for _, e := range entries {
		text, ok := strings.CutPrefix(e.Name(), filepath.Base(file)+".graphvein-")
		pid, err := strconv.Atoi(text)
		if !ok || err != nil || pid <= 0 || strconv.Itoa(pid) != text || !e.Type().IsRegular() || running(pid) {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(filepath.Dir(file), e.Name()))
		}
	}
}

// create writes a file that must not exist yet.
func create(file string, data []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode) // the umask may have taken rights away
	}
	if err == nil {
		err = f.Sync() // before the rename, or a power cut could leave an empty file
	}
	if closing := f.Close(); err == nil {
		err = closing
	}
	if err != nil {
		_ = os.Remove(file)
	}
	return err
}
