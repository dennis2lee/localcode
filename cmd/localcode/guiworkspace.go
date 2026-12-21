package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"localcode/internal/config"
)

// guiStartedIn is the directory the desktop window was started in, when
// enterGUIWorkspace moved it to another. Empty otherwise. buildDaemon
// carries that directory's memory notes into user memory as well, as it
// would have had the window stayed there (memory.AdoptStartDirectory).
var guiStartedIn string

// enterGUIWorkspace moves the desktop window's process to the directory
// it starts in, before anything reads the working directory: buildDaemon
// takes the project from it once, and every conversation started before
// the first workspace switch is in it. It returns configPath made
// absolute, because a relative --config names a file in the directory the
// window was started in.
//
// A target that cannot be entered is logged, and the window starts where
// it was started.
//
// start is the directory the window was started in. It runs before every
// start of the window, Try again's included, so it goes to the target the
// config names now, from wherever an earlier start left it: back to start
// when the config names none.
func enterGUIWorkspace(configPath, start string) string {
	if start == "" {
		return configPath
	}
	if configPath != "" && !filepath.IsAbs(configPath) {
		configPath = filepath.Join(start, configPath)
	}
	home, _ := os.UserHomeDir()
	target, note := guiWorkspace(configPath, start, home, runtime.GOOS)
	if note != "" {
		log.Print(note)
	}
	guiStartedIn = ""
	if target == "" {
		target = start
	}
	if err := os.Chdir(target); err != nil {
		log.Printf("default_workspace: cannot start in %s: %v; starting in %s", target, err, start)
		target = start
		_ = os.Chdir(start)
	}
	if target != start {
		guiStartedIn = start
	}
	return configPath
}

// guiWorkspace is where the desktop window starts, given the config file
// it reads (configPath, or the person's own), the directory it was started
// in, and the home directory. "" is where it was started. The note, when
// there is one, says why a default_workspace was not used.
//
// default_workspace when it names a directory. Without one, a window macOS
// started in "/" starts in home: that is where the Dock, Finder and a
// login item start an app, it says nothing about where the person works,
// and a workspace of "/" is the whole disk. A default_workspace that names
// no directory does not fall back to home: the window starts where it
// was started, which is what the setting said not to do, and that is
// visible.
func guiWorkspace(configPath, start, home, goos string) (string, string) {
	file := configPath
	if file == "" {
		if home == "" {
			return "", ""
		}
		file = filepath.Join(home, ".localcode", "config.json")
	}
	// A file that cannot be read or parsed is the loader's to report,
	// with the rest of what is wrong with it.
	value, err := config.DefaultWorkspaceIn(file)
	if err != nil {
		return "", ""
	}
	if value != "" {
		dir, err := config.ResolveWorkspace(value, home)
		if err != nil {
			return "", fmt.Sprintf("%v; starting in %s", err, start)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return "", fmt.Sprintf("default_workspace %s is not a directory; starting in %s", dir, start)
		}
		return dir, ""
	}
	if goos == "darwin" && start == "/" && home != "" {
		return home, ""
	}
	return "", ""
}
