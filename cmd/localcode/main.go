// Command localcode is the entrypoint for both the core daemon and its
// clients. By default it starts an embedded daemon on a loopback port and
// attaches a TUI to it (so a Web UI can attach to the same port too); pass
// --headless to run the daemon alone, or --server to attach a TUI to an
// already-running daemon instead of starting one locally.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"localcode/internal/gui"
	"localcode/internal/update"
)

// version is stamped at build time via -ldflags "-X main.version=...".
var version = "dev"

// subcommands are dispatched before any flag parsing happens, the same way
// "git <subcommand>" or "go <subcommand>" works — each owns its own
// argument syntax rather than sharing run()'s flag.FlagSet.
var subcommands = map[string]func(args []string) error{
	"check-jwt-key": runCheckJWTKey,
	"login":         runLogin,
	"mcp":           runMCP,
	"run":           runOneShot,
	"version":       runVersionCommand,
}

// subcommandNames lists what main dispatches on, for the error above.
// Sorted so the message does not change shape between runs.
func subcommandNames() string {
	names := make([]string, 0, len(subcommands))
	for name := range subcommands {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// defaultAddr is where a daemon listens unless told otherwise, and
// therefore where anything looking for one looks first. Named because two
// places now need to agree on it: the daemon that binds it, and
// "localcode run --session", which asks whether anybody already has.
const defaultAddr = "127.0.0.1:4096"

func runVersionCommand(args []string) error {
	fmt.Println(version)
	return nil
}

func main() {
	// The install helper's mode, read before anything else, the way the
	// handoff successor's is (LOCALCODE_TAKEOVER). An environment
	// variable rather than a flag: this mode is not user-facing, so it
	// stays out of the flag roster and the usage text. Before the
	// desktop window opens anything, and before flags are parsed.
	if pending := os.Getenv(update.EnvMSIHelper); pending != "" {
		if err := update.RunMSIHelper(pending); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	// The copies an update left beside the binary, cleared now that
	// nothing holds them. Windows only, and a no-op everywhere else: it
	// permits renaming a running image and forbids deleting one, so an
	// update moves the old binary aside and it can only go later.
	if exe, err := os.Executable(); err == nil {
		update.SweepAside(exe)
	}
	// A stale install helper copy from an earlier update. A copy in use
	// refuses removal and is left alone.
	update.SweepMSIHelper()
	if len(os.Args) > 1 {
		if cmd, ok := subcommands[os.Args[1]]; ok {
			if err := cmd(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		printStartHelp(os.Stderr, err, runtime.GOOS)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "path to a single config.json (default: merge ~/.localcode/config.json + ./.localcode/config.json)")
	agentName := flag.String("agent", "general-purpose", "agent/task type name to resolve a model profile for")
	listen := flag.String("listen", defaultAddr, "address the daemon listens on (also where the Web UI is served)")
	server := flag.String("server", "", "connect the TUI to an already-running daemon at this URL instead of starting one locally (e.g. http://localhost:4096, or an SSH-tunneled remote core)")
	headless := flag.Bool("headless", false, "run only the daemon (HTTP API + Web UI), no TUI — for a remote box you'll attach to over SSH or the network")
	exeBase := ""
	if exe, err := os.Executable(); err == nil {
		exeBase = filepath.Base(exe)
	}
	useGUI := flag.Bool("gui", guiByDefault(exeBase, gui.Available()), "open a native desktop window instead of the TUI (macOS and Windows only, and only in a build made with -tags gui; on by default when the program is named localcode-gui, pass --gui=false to force the TUI instead). There is no desktop window on Linux: run without it and open the Web UI in a browser")
	showVersion := flag.Bool("version", false, "print version and exit (same as the \"localcode version\" subcommand)")
	flag.Parse()

	// A word that is not a flag and not a subcommand is a mistake, and it
	// used to be an invisible one: flag.Parse ignores leftovers, so
	// "localcode mpc add" — or any subcommand this build is too
	// old to have — started the agent exactly as if nothing had been
	// typed. The TUI comes up, the command never runs, and there is
	// nothing on screen to say why.
	if flag.NArg() > 0 {
		return fmt.Errorf("unknown command %q\n\nsubcommands: %s\nrun \"localcode --help\" for flags",
			flag.Arg(0), subcommandNames())
	}

	if *showVersion {
		fmt.Println(version)
		return nil
	}

	// A process started by a handoff serves the listener it was handed,
	// whatever mode its arguments name: a successor to a desktop window
	// is started with the window's arguments and must not open a window,
	// and one started from a headless daemon must not bind a second port.
	if in, ok := takingOver(); ok {
		return runSuccessor(*configPath, in)
	}
	if *headless {
		return runDaemon(*configPath, *listen)
	}
	listenExplicit := false
	agentExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "agent" {
			agentExplicit = true
		}
		if f.Name == "listen" {
			listenExplicit = true
		}
	})
	if *useGUI {
		// --listen only when it was given: its default is the terminal's
		// 127.0.0.1:4096, and the window keeps a port of its own unless
		// told otherwise, here or by window_listen.
		var flagListen *string
		if listenExplicit {
			flagListen = listen
		}
		return runGUI(*configPath, flagListen)
	}
	if note := guiNameNote(exeBase, gui.Unavailable()); note != "" {
		fmt.Fprintln(os.Stderr, note)
	}
	printBanner()
	if *server != "" {
		// No restart hook: this TUI is attached to a daemon somewhere else,
		// and that daemon is not ours to replace.
		tuiLocalConfigPath = *configPath
		return runTUIClient(*server, *agentName, nil)
	}
	*agentName = determineActiveAgent(*configPath, *agentName, agentExplicit)
	return runEmbedded(*configPath, *listen, *agentName, listenExplicit)
}

// determineActiveAgent decides the active agent based on whether --agent was
// explicitly passed on the CLI, falling back to default_agent from config,
// and finally the flag's default value.
func determineActiveAgent(configPath string, agentFlag string, agentExplicit bool) string {
	if agentExplicit {
		return agentFlag
	}
	return resolveDefaultAgent(configPath, agentFlag)
}

// resolveDefaultAgent returns default_agent from config when configured,
// falling back to the flag declaration's default ("general-purpose").
func resolveDefaultAgent(configPath, fallback string) string {
	e, err := resolveEnv()
	if err != nil {
		return fallback
	}
	cfg, err := loadConfig(configPath, e)
	if err != nil || cfg == nil || cfg.DefaultAgent == "" {
		return fallback
	}
	return cfg.DefaultAgent
}

// guiByDefault is --gui's default: on for a build with a window whose file
// is named for the window (localcode-gui, localcode-gui.exe), and off for
// one named localcode.
//
// The name, because on macOS one build is both. The release binary has the
// window in it, and it is the command typed in a terminal (~/.local/bin/
// localcode, a link into LocalCode.app) as well as the program behind the
// Dock icon, whose launcher passes --gui. On Windows the window is a
// program of its own, localcode-gui.exe, which the Start menu starts with
// no arguments.
func guiByDefault(exeBase string, available bool) bool {
	if !available {
		return false
	}
	switch strings.ToLower(exeBase) {
	case "localcode-gui", "localcode-gui.exe":
		return true
	}
	return false
}

// guiNameNote is what a file named for the desktop build says when there
// is no window inside it.
//
// The name is the whole of the reason it is worth saying anything. A build
// without the tag leaves --gui false and starts the terminal interface
// without a word, which is right for localcode and bewildering for
// localcode-gui: somebody opened the desktop program and got a prompt, and
// nothing on screen connects the two. The explanation already exists in
// internal/gui, where until now only a person who typed --gui ever saw it.
//
// unavailable is that explanation, empty in a build that has a window —
// which is what keeps this silent in the case where there is nothing
// wrong. The note carries it whole rather than summarising it, because it
// is the sentence that names the MSI, the .app and the Web UI.
func guiNameNote(exeBase, unavailable string) string {
	if unavailable == "" {
		return ""
	}
	switch strings.ToLower(exeBase) {
	case "localcode-gui", "localcode-gui.exe":
	default:
		return ""
	}
	return exeBase + " has no desktop window in it, so this is the terminal interface. " + unavailable
}
