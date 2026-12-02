package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/cyucelen/isola/internal/browser"
	"github.com/cyucelen/isola/internal/config"
	"github.com/cyucelen/isola/internal/git"
	"github.com/cyucelen/isola/internal/logging"
	"github.com/cyucelen/isola/internal/proxy"
	"github.com/cyucelen/isola/internal/registry"
	"github.com/cyucelen/isola/internal/state"
	"github.com/spf13/cobra"
)

var openPrint bool

var openCmd = &cobra.Command{
	Use:   "open [service]",
	Short: "Open the current worktree's service in the browser",
	Long: `Open the URL of a service running in the current worktree.

With no argument, the worktree's only service with a proxy_port is opened. When
there are several, name the one you want.

The URL is the same one 'isola ls' prints: the *.localhost proxy URL when the
proxy is running, otherwise the direct 127.0.0.1 port.

Use --print to print the URL instead of opening it, e.g. for a coding agent
that needs to know where its worktree is served.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("getting current directory: %w", err)
		}
		tree, err := git.CurrentWorktree(cwd)
		if err != nil {
			return fmt.Errorf("detecting worktree: %w", err)
		}
		if tree.IsBare {
			return fmt.Errorf("cannot open a bare worktree")
		}

		store, err := openStateStore()
		if err != nil {
			return err
		}
		st, err := store.Snapshot()
		if err != nil {
			logging.Warn("failed to load state: %v", err)
		}
		if st == nil {
			st = &state.State{
				Services:        map[string]map[string]*state.ServiceState{},
				PortAssignments: map[string]int{},
			}
		}

		proxyRunning := false
		if reg, err := registry.Open(); err == nil {
			proxyRunning, _ = proxy.DaemonRunning(reg)
		}

		name := ""
		if len(args) == 1 {
			name = args[0]
		}
		url, err := resolveOpenURL(*tree, name, st, cfg, proxyRunning)
		if err != nil {
			return err
		}

		if openPrint {
			fmt.Println(url)
			return nil
		}
		if err := browser.Open(url); err != nil {
			return fmt.Errorf("opening %s in the browser: %w", url, err)
		}
		logging.Info("Opening %s", url)
		return nil
	},
}

// resolveOpenURL picks the service to open in tree and returns its URL. It goes
// through buildLsEntries, so 'isola open' opens exactly what 'isola ls' prints.
func resolveOpenURL(tree git.Worktree, name string, st *state.State, c *config.Config, proxyRunning bool) (string, error) {
	var withURL []string
	for svcName, svc := range c.Services {
		if svc.ProxyPort > 0 {
			withURL = append(withURL, svcName)
		}
	}
	sort.Strings(withURL)

	if name == "" {
		switch len(withURL) {
		case 0:
			return "", fmt.Errorf("no service has a proxy_port, so there is nothing to open")
		case 1:
			name = withURL[0]
		default:
			return "", fmt.Errorf("several services have a URL (%s); name one, e.g. 'isola open %s'", strings.Join(withURL, ", "), withURL[0])
		}
	}

	svc, ok := c.Services[name]
	if !ok {
		return "", fmt.Errorf("unknown service %q", name)
	}
	if svc.ProxyPort <= 0 {
		return "", fmt.Errorf("%s is a background process, it has no URL", name)
	}

	entries := buildLsEntries([]git.Worktree{tree}, []string{name}, st, c, proxyRunning)
	if len(entries) != 1 {
		return "", fmt.Errorf("%s has no entry for this worktree", name)
	}
	e := entries[0]

	switch e.Status {
	case state.StatusRunning, state.StatusStarting:
		if e.URL != "" {
			return e.URL, nil
		}
		if e.DirectURL != "" {
			return e.DirectURL, nil
		}
		return "", fmt.Errorf("%s is running in %s but has no port yet", name, e.Worktree)
	case state.StatusOnDemand:
		// An on-demand service starts on its first proxy request, so only the
		// proxy URL reaches it.
		if e.URL != "" {
			return e.URL, nil
		}
		return "", fmt.Errorf("%s starts on demand through the proxy, which isn't running; start it with 'isola proxy start'", name)
	default:
		return "", fmt.Errorf("%s isn't running in %s; start it with 'isola up'", name, e.Worktree)
	}
}

func init() {
	openCmd.Flags().BoolVar(&openPrint, "print", false, "Print the URL instead of opening it")
	rootCmd.AddCommand(openCmd)
}
