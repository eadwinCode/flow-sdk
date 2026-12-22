// Sandboxes: run commands in a small, separate Linux machine.
// Not turned on yet: see docs/sandboxes.md before you use these steps.
// Run: go run ./sandboxes
// Needs FLOW_SIGNING_KEY and FLOW_EVENT_KEY (and FLOW_BASE_URL for a local engine).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	flow "github.com/eadwinCode/flow-sdk"
	"github.com/eadwinCode/flow-sdk/step"
)

// #region run-code
// Submission is the data of a code/submitted event.
type Submission struct {
	Code string `json:"code"`
}

// Result is what run-code gives back.
type Result struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
	Errors string `json:"errors"`
}

func addRunCode(client *flow.Client) error {
	_, err := flow.CreateFunction(client,
		flow.FunctionOpts{ID: "run-code"},
		flow.EventTrigger("code/submitted", nil),
		func(ctx context.Context, in flow.Input[Submission]) (any, error) {
			// Code from a user: no internet, and it never runs in your own app.
			sb, err := step.CreateSandbox(ctx, "create", step.SandboxOpts{Image: "python", NoInternet: true})
			if err != nil {
				return nil, err
			}
			if err := sb.WriteFile(ctx, "write-code", "/work/main.py", []byte(in.Event.Data.Code)); err != nil {
				return nil, err
			}

			res, err := sb.Exec(ctx, "run", []string{"python3", "main.py"}, step.CommandOpts{Timeout: 30 * time.Second})
			var failed *step.StepError
			if errors.As(err, &failed) && failed.Name == step.SandboxTimeout {
				return Result{Errors: "It took over 30 seconds."}, nil
			}
			if err != nil {
				return nil, err
			}
			return Result{OK: res.ExitCode == 0, Output: res.Stdout, Errors: res.Stderr}, nil
			// No Destroy needed: the sandbox goes when the run ends.
		},
	)
	return err
}

// #endregion run-code

// #region test-repo
// Push is the data of a repo/pushed event.
type Push struct {
	URL string `json:"url"`
}

func addTestRepo(client *flow.Client) error {
	_, err := flow.CreateFunction(client,
		flow.FunctionOpts{ID: "test-repo"},
		flow.EventTrigger("repo/pushed", nil),
		func(ctx context.Context, in flow.Input[Push]) (any, error) {
			sb, err := step.CreateSandbox(ctx, "create", step.SandboxOpts{Image: "go", VCPU: 2, MemoryMB: 4096})
			if err != nil {
				return nil, err
			}

			// Exec, not Run: a value from an event must not reach a shell.
			clone, err := sb.Exec(ctx, "clone",
				[]string{"git", "clone", "--depth", "1", "--", in.Event.Data.URL, "/work/repo"}, step.CommandOpts{})
			if err != nil {
				return nil, err
			}
			if clone.ExitCode != 0 {
				return map[string]any{"passed": false, "log": clone.Stderr}, nil
			}

			test, err := sb.Run(ctx, "test", "go vet ./... && go test ./...",
				step.CommandOpts{Cwd: "/work/repo", Timeout: 10 * time.Minute})
			if err != nil {
				return nil, err
			}
			// Stop paying for the machine before the slower work below.
			if err := sb.Destroy(ctx, "destroy"); err != nil {
				return nil, err
			}

			passed := test.ExitCode == 0
			if _, err := step.Run(ctx, "report", func(ctx context.Context) (bool, error) {
				return true, report(ctx, in.Event.Data.URL, passed)
			}); err != nil {
				return nil, err
			}
			return map[string]any{"passed": passed, "log": test.Stdout + test.Stderr}, nil
		},
	)
	return err
}

// #endregion test-repo

func main() {
	client, err := flow.NewClient(flow.ClientOpts{AppID: "code-runner"})
	if err != nil {
		log.Fatal(err)
	}
	for _, add := range []func(*flow.Client) error{addRunCode, addTestRepo} {
		if err := add(client); err != nil {
			log.Fatal(err)
		}
	}

	http.Handle("/api/flow", client.Serve())
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	log.Printf("listening on http://127.0.0.1:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

// ---- A stand-in for your own code. ----

func report(ctx context.Context, url string, passed bool) error {
	log.Printf("%s: passed=%v", url, passed)
	return nil
}
