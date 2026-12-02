package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/cyucelen/isola/internal/config"
	"github.com/cyucelen/isola/internal/git"
	"github.com/cyucelen/isola/internal/state"
)

func openTestState(status string, pid int) *state.State {
	return &state.State{
		Services: map[string]map[string]*state.ServiceState{
			"feature/auth": {
				"web": {Port: 3100, PID: pid, Status: status},
			},
		},
		PortAssignments: map[string]int{},
	}
}

func TestResolveOpenURL(t *testing.T) {
	tree := git.Worktree{Path: "/b", Branch: "feature/auth"}
	oneWeb := &config.Config{
		Project: "myapp",
		Services: map[string]config.ServiceConfig{
			"web":    {ProxyPort: 3000},
			"worker": {},
		},
	}
	running := openTestState(state.StatusRunning, os.Getpid())

	tests := []struct {
		name         string
		cfg          *config.Config
		service      string
		st           *state.State
		proxyRunning bool
		want         string
		wantErr      string
	}{
		{
			name:         "only service with a url, proxy running",
			cfg:          oneWeb,
			st:           running,
			proxyRunning: true,
			want:         "http://feature-auth.myapp.localhost:3000",
		},
		{
			name: "proxy down falls back to the direct port",
			cfg:  oneWeb,
			st:   running,
			want: "http://127.0.0.1:3100",
		},
		{
			name:    "several services with urls need a name",
			cfg:     testCfg,
			st:      running,
			wantErr: "several services have a URL (api, web)",
		},
		{
			name:         "named service",
			cfg:          testCfg,
			service:      "web",
			st:           running,
			proxyRunning: true,
			want:         "http://feature-auth.localhost:3000",
		},
		{
			name:    "background process has no url",
			cfg:     oneWeb,
			service: "worker",
			st:      running,
			wantErr: "background process",
		},
		{
			name:    "unknown service",
			cfg:     oneWeb,
			service: "nope",
			st:      running,
			wantErr: `unknown service "nope"`,
		},
		{
			name:    "stopped service",
			cfg:     oneWeb,
			st:      openTestState(state.StatusStopped, 0),
			wantErr: "isn't running in feature/auth; start it with 'isola up'",
		},
		{
			name:         "on-demand through the proxy",
			cfg:          oneWeb,
			st:           openTestState(state.StatusOnDemand, 0),
			proxyRunning: true,
			want:         "http://feature-auth.myapp.localhost:3000",
		},
		{
			name:    "on-demand without the proxy",
			cfg:     oneWeb,
			st:      openTestState(state.StatusOnDemand, 0),
			wantErr: "isola proxy start",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveOpenURL(tree, tt.service, tt.st, tt.cfg, tt.proxyRunning)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("url = %q, want %q", got, tt.want)
			}
		})
	}
}
