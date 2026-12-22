package step

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/eadwinCode/flow-sdk/internal/core"
)

// The names a *StepError of a failed sandbox step has. The engine never tries
// a failed sandbox step again, since a command may not be safe to run twice.
const (
	// SandboxInvalid: the request is wrong (an unknown image, a bad size, path or time).
	SandboxInvalid = "SandboxInvalid"
	// SandboxNotAllowed: the plan has no sandboxes, or not this size; or they are turned off.
	SandboxNotAllowed = "SandboxNotAllowed"
	// SandboxStartFailed: the machine did not start.
	SandboxStartFailed = "SandboxStartFailed"
	// SandboxNotFound: no such sandbox in this run, or it was already removed.
	SandboxNotFound = "SandboxNotFound"
	// SandboxLost: the machine stopped during the step. A command may have done part of its work.
	SandboxLost = "SandboxLost"
	// SandboxTimeout: the command passed its Timeout and was killed.
	SandboxTimeout = "SandboxTimeout"
	// SandboxCommandFailed: the program or the working folder is not there, or the command never started.
	SandboxCommandFailed = "SandboxCommandFailed"
	// SandboxFileFailed: the file is missing or too big.
	SandboxFileFailed = "SandboxFileFailed"
)

// maxSandboxFileBytes is the biggest file one step may write or read (2 MB).
const maxSandboxFileBytes = 2 * 1024 * 1024

// SandboxOpts are the settings of a new sandbox. The engine fills in what is
// not set, and checks the values.
type SandboxOpts struct {
	// Name is a label for the dashboard. Default: the step's ID.
	Name string
	// Image is "node", "python", "go", "rust", "dotnet" or "full" (all of them). Default: "node".
	Image string
	// VCPU is the number of CPUs: 1, 2 or 4, up to the plan's limit. Default: 1.
	VCPU int
	// MemoryMB is 1024, 2048 or 4096 for each CPU, at most 12288. Default: 1024 for each.
	MemoryMB int
	// Env is set for every command in the sandbox.
	Env map[string]string
	// NoInternet turns off internet access.
	NoInternet bool
	// IdleTimeout stops the sandbox after this long with no command. Default: 15 minutes.
	IdleTimeout time.Duration
}

// CommandOpts are the settings of one command.
type CommandOpts struct {
	// Cwd is an absolute path. Default: "/work".
	Cwd string
	// Env is added to the sandbox's Env, and wins over it.
	Env map[string]string
	// Timeout kills the command after this long; the step then fails with
	// SandboxTimeout. Default: 5 minutes.
	Timeout time.Duration
}

// CommandResult is how a command ended. Any exit code is a result, not an error.
type CommandResult struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	// True: only the last 512 KB of that stream was kept.
	StdoutTruncated bool `json:"stdoutTruncated"`
	StderrTruncated bool `json:"stderrTruncated"`
}

// Sandbox is a small, separate Linux machine. Each of its methods is a step,
// so it takes a step ID. It works only in the run that made it, and the engine
// removes it when that run ends.
type Sandbox struct {
	ID       string
	Name     string
	Image    string
	VCPU     int
	MemoryMB int
	// ExpiresAt is when the engine removes the sandbox at the latest.
	ExpiresAt time.Time
}

// sandboxInfo is a Sandbox in JSON, the same as in the TypeScript SDK.
type sandboxInfo struct {
	SandboxID string `json:"sandboxId"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	VCPU      int    `json:"vcpu"`
	MemoryMB  int    `json:"memoryMb"`
	ExpiresAt int64  `json:"expiresAt"` // ms since epoch
}

// MarshalJSON gives the JSON the TypeScript SDK gives, so either language can read it.
func (s Sandbox) MarshalJSON() ([]byte, error) {
	return json.Marshal(sandboxInfo{s.ID, s.Name, s.Image, s.VCPU, s.MemoryMB, s.ExpiresAt.UnixMilli()})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (s *Sandbox) UnmarshalJSON(b []byte) error {
	var i sandboxInfo
	if err := json.Unmarshal(b, &i); err != nil {
		return err
	}
	*s = Sandbox{i.SandboxID, i.Name, i.Image, i.VCPU, i.MemoryMB, time.UnixMilli(i.ExpiresAt)}
	return nil
}

// sandboxRequest is the "request" of a Sandbox opcode, for every action.
type sandboxRequest struct {
	Action    string            `json:"action"`
	SandboxID string            `json:"sandboxId,omitempty"`
	Env       map[string]string `json:"env,omitempty"`

	Name        string `json:"name,omitempty"`
	Image       string `json:"image,omitempty"`
	VCPU        int    `json:"vcpu,omitempty"`
	MemoryMB    int    `json:"memoryMb,omitempty"`
	Internet    *bool  `json:"internet,omitempty"`
	IdleTimeout string `json:"idleTimeout,omitempty"`

	// Text for the shell, or a program and its arguments.
	Command any    `json:"command,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
	Timeout string `json:"timeout,omitempty"`

	Path string `json:"path,omitempty"`
	// A pointer: an empty file has content too.
	Content  *string `json:"content,omitempty"`
	Encoding string  `json:"encoding,omitempty"`
}

// sandboxStep gives a sandbox step's result, or reports the step to the engine.
// request is only called when the step is new.
func sandboxStep[T any](ctx context.Context, id string, request func() (sandboxRequest, error)) (T, error) {
	var zero T
	r := core.FromContext(ctx)
	if r == nil {
		return zero, ErrNotInFunction
	}
	h, e := r.Next(id)
	if e != nil {
		return fromMemo[T](e)
	}
	req, err := request()
	if err != nil {
		return zero, err
	}
	r.New(ctx, core.Opcode{Op: core.OpSandbox, ID: h, Name: id, Request: req}, nil)
	return zero, nil // not reached
}

// timeout leaves out only zero. The engine refuses a negative time (SandboxInvalid),
// such as time.Until of a deadline that passed.
func timeout(d time.Duration) string {
	if d == 0 {
		return ""
	}
	return core.Duration(d)
}

// CreateSandbox starts a new sandbox.
func CreateSandbox(ctx context.Context, id string, opts SandboxOpts) (*Sandbox, error) {
	sb, err := sandboxStep[Sandbox](ctx, id, func() (sandboxRequest, error) {
		req := sandboxRequest{
			Action: "create", Name: opts.Name, Image: opts.Image, VCPU: opts.VCPU, MemoryMB: opts.MemoryMB,
			Env: opts.Env, IdleTimeout: timeout(opts.IdleTimeout),
		}
		if opts.NoInternet {
			req.Internet = new(bool)
		}
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	return &sb, nil
}

func (s *Sandbox) command(ctx context.Context, id string, command any, opts CommandOpts) (CommandResult, error) {
	return sandboxStep[CommandResult](ctx, id, func() (sandboxRequest, error) {
		return sandboxRequest{
			Action: "run", SandboxID: s.ID, Command: command, Cwd: opts.Cwd, Env: opts.Env, Timeout: timeout(opts.Timeout),
		}, nil
	})
}

// Run runs a command through /bin/sh -c and waits for it to end.
func (s *Sandbox) Run(ctx context.Context, id, command string, opts CommandOpts) (CommandResult, error) {
	return s.command(ctx, id, command, opts)
}

// Exec runs a program with its arguments, with no shell, and waits for it to end.
func (s *Sandbox) Exec(ctx context.Context, id string, command []string, opts CommandOpts) (CommandResult, error) {
	if command == nil {
		command = []string{} // not null: the engine then says what is wrong
	}
	return s.command(ctx, id, command, opts)
}

// WriteFile writes a file (at most 2 MB), replacing what is there. Missing
// folders are made. path is absolute.
func (s *Sandbox) WriteFile(ctx context.Context, id, path string, content []byte) error {
	_, err := sandboxStep[any](ctx, id, func() (sandboxRequest, error) {
		// Checked here since a much bigger one would not even reach the engine.
		if len(content) > maxSandboxFileBytes {
			return sandboxRequest{}, core.NoRetryErr(fmt.Errorf(
				"flow: %s is %d bytes; a sandbox file step takes at most %d", path, len(content), maxSandboxFileBytes))
		}
		req := sandboxRequest{Action: "writeFile", SandboxID: s.ID, Path: path}
		text := string(content)
		encoded := base64.StdEncoding.EncodeToString(content)
		// JSON writes a control character, <, > and & as 6 bytes, so text full of
		// them is smaller as base64.
		if asJSON, _ := json.Marshal(text); !utf8.Valid(content) || len(asJSON) > len(encoded)+2 {
			text = encoded
			req.Encoding = "base64"
		}
		req.Content = &text
		return req, nil
	})
	return err
}

// ReadFile reads a file (at most 2 MB). path is absolute.
func (s *Sandbox) ReadFile(ctx context.Context, id, path string) ([]byte, error) {
	file, err := sandboxStep[struct {
		// encoding/json reads base64 text into bytes.
		Content []byte `json:"content"`
	}](ctx, id, func() (sandboxRequest, error) {
		return sandboxRequest{Action: "readFile", SandboxID: s.ID, Path: path, Encoding: "base64"}, nil
	})
	return file.Content, err
}

// Destroy removes the sandbox now. It is fine if it is already gone.
func (s *Sandbox) Destroy(ctx context.Context, id string) error {
	_, err := sandboxStep[any](ctx, id, func() (sandboxRequest, error) {
		return sandboxRequest{Action: "destroy", SandboxID: s.ID}, nil
	})
	return err
}
