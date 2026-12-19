// Package claude asks Claude through the `claude` CLI in print mode, so a cover
// letter can be written on the subscription already signed in on this machine.
//
// Each call runs with every customisation off (--safe-mode) and only the tools
// it names. The prompts carry a posting and web pages, which are other people's
// text: with no file, shell or MCP tool in reach there is nothing for an
// instruction hidden in one to use.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Request is one print-mode call. The prompt goes over stdin, so a CV never
// shows up in the process list; System does go on the command line and must
// hold instructions only.
type Request struct {
	Model   string // "" is the CLI's own default
	System  string
	User    string
	Schema  any
	Tools   []string // built-in tools allowed without asking, e.g. WebSearch
	Timeout time.Duration
}

// ErrMissing is returned when the CLI is not installed.
var ErrMissing = errors.New("claude not found on PATH: install Claude Code, or use --backend local")

type reply struct {
	IsError    bool            `json:"is_error"`
	Result     string          `json:"result"`
	Structured json.RawMessage `json:"structured_output"`
}

func args(req Request) ([]string, error) {
	tools := strings.Join(req.Tools, ",")
	a := []string{"-p", "--safe-mode", "--strict-mcp-config", "--no-session-persistence",
		"--permission-prompts", "none", "--output-format", "json",
		"--system-prompt", req.System, "--tools", tools}
	if tools != "" {
		a = append(a, "--allowedTools", tools)
	}
	if req.Model != "" {
		a = append(a, "--model", req.Model)
	}
	if req.Schema != nil {
		b, err := json.Marshal(req.Schema)
		if err != nil {
			return nil, err
		}
		a = append(a, "--json-schema", string(b))
	}
	return a, nil
}

// JSON runs one schema-constrained call and unmarshals the answer into out.
func JSON(ctx context.Context, req Request, out any) error {
	a, err := args(req)
	if err != nil {
		return err
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "claude", a...)
	// An empty directory of its own: the CLI reads the one it starts in.
	dir, err := os.MkdirTemp("", "snipe-claude-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(req.User)
	// A run started from inside Claude Code would otherwise look nested.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CLAUDECODE=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if errors.Is(runErr, exec.ErrNotFound) {
		return ErrMissing
	}
	if ctx.Err() != nil {
		return fmt.Errorf("claude: %w", ctx.Err())
	}
	var r reply
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		if runErr != nil {
			return fmt.Errorf("claude: %w: %s", runErr, clip(stderr.String()+stdout.String()))
		}
		return fmt.Errorf("claude: unreadable reply: %s", clip(stdout.String()))
	}
	if r.IsError || runErr != nil {
		return fmt.Errorf("claude: %s", clip(r.Result+" "+stderr.String()))
	}
	raw := []byte(r.Structured)
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte(r.Result)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("claude: decoding the answer: %w: %s", err, clip(string(raw)))
	}
	return nil
}

func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
