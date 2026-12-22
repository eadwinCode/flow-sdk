package flow

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eadwinCode/flow-sdk/group"
	"github.com/eadwinCode/flow-sdk/step"
)

const boxID = "run_1.1.box"

func boxMemo(more map[string]any) map[string]any {
	memo := map[string]any{h("box", 0): data(map[string]any{
		"sandboxId": boxID, "name": "box", "image": "go", "vcpu": 2, "memoryMb": 4096, "expiresAt": 1_800_000_000_000,
	})}
	for k, v := range more {
		memo[k] = v
	}
	return memo
}

// inBox calls a function that has a sandbox and does one thing with it.
func inBox(t *testing.T, memo map[string]any, use func(ctx context.Context, sb *step.Sandbox) (any, error)) answer {
	t.Helper()
	c := newClient(t, ClientOpts{})
	define(t, c, "fn", func(ctx context.Context, in Input[charge]) (any, error) {
		sb, err := step.CreateSandbox(ctx, "box", step.SandboxOpts{})
		if err != nil {
			return nil, err
		}
		return use(ctx, sb)
	})
	return run(t, c, "fn", reqOpts{memo: boxMemo(memo)})
}

func TestSandboxCreate(t *testing.T) {
	for _, tc := range []struct {
		opts step.SandboxOpts
		want string
	}{
		{step.SandboxOpts{}, `{"action":"create"}`},
		{step.SandboxOpts{
			Name: "tests", Image: "go", VCPU: 2, MemoryMB: 4096, Env: map[string]string{"CI": "1"}, NoInternet: true, IdleTimeout: 5 * time.Minute,
		}, `{"action":"create","env":{"CI":"1"},"idleTimeout":"300s","image":"go","internet":false,"memoryMb":4096,"name":"tests","vcpu":2}`},
	} {
		c := newClient(t, ClientOpts{})
		define(t, c, "fn", func(ctx context.Context, in Input[charge]) (any, error) {
			return step.CreateSandbox(ctx, "box", tc.opts)
		})
		b, _ := json.Marshal(run(t, c, "fn", reqOpts{}).ops(t)[0])
		if want := `{"id":"` + h("box", 0) + `","name":"box","op":"Sandbox","request":` + tc.want + `}`; string(b) != want {
			t.Fatalf("op = %s\nwant %s", b, want)
		}
	}
	inBox(t, nil, func(ctx context.Context, sb *step.Sandbox) (any, error) {
		want := step.Sandbox{ID: boxID, Name: "box", Image: "go", VCPU: 2, MemoryMB: 4096, ExpiresAt: time.UnixMilli(1_800_000_000_000)}
		if *sb != want {
			t.Errorf("got %+v, want %+v", *sb, want)
		}
		return nil, nil
	})
	// In JSON as in TypeScript.
	a := inBox(t, nil, func(ctx context.Context, sb *step.Sandbox) (any, error) { return sb, nil })
	if want := `{"sandboxId":"` + boxID + `","name":"box","image":"go","vcpu":2,"memoryMb":4096,"expiresAt":1800000000000}`; string(a.body) != want {
		t.Fatalf("body = %s\nwant   %s", a.body, want)
	}
}

func TestSandboxActions(t *testing.T) {
	binary := []byte{0xff, 0x00, 0x01}
	for name, tc := range map[string]struct {
		use  func(ctx context.Context, sb *step.Sandbox) (any, error)
		want string
	}{
		"run": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return sb.Run(ctx, "s", "npm test", step.CommandOpts{Cwd: "/work/app", Env: map[string]string{"A": "b"}, Timeout: 10 * time.Minute})
		}, `{"action":"run","command":"npm test","cwd":"/work/app","env":{"A":"b"},"sandboxId":"` + boxID + `","timeout":"600s"}`},
		"exec": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return sb.Exec(ctx, "s", []string{"go", "test"}, step.CommandOpts{})
		}, `{"action":"run","command":["go","test"],"sandboxId":"` + boxID + `"}`},
		"write text": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return nil, sb.WriteFile(ctx, "s", "/a", []byte("é"))
		}, `{"action":"writeFile","content":"é","path":"/a","sandboxId":"` + boxID + `"}`},
		"write nothing": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return nil, sb.WriteFile(ctx, "s", "/a", nil)
		}, `{"action":"writeFile","content":"","path":"/a","sandboxId":"` + boxID + `"}`},
		"write many zeros": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return nil, sb.WriteFile(ctx, "s", "/a", make([]byte, 6)) // valid UTF-8, but long in JSON
		}, `{"action":"writeFile","content":"AAAAAAAA","encoding":"base64","path":"/a","sandboxId":"` + boxID + `"}`},
		// The engine answers these two with SandboxInvalid.
		"no program": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return sb.Exec(ctx, "s", nil, step.CommandOpts{})
		}, `{"action":"run","command":[],"sandboxId":"` + boxID + `"}`},
		"negative timeout": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return sb.Run(ctx, "s", "x", step.CommandOpts{Timeout: -time.Second})
		}, `{"action":"run","command":"x","sandboxId":"` + boxID + `","timeout":"-1s"}`},
		"write bytes": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return nil, sb.WriteFile(ctx, "s", "/a", binary)
		}, `{"action":"writeFile","content":"/wAB","encoding":"base64","path":"/a","sandboxId":"` + boxID + `"}`},
		"read": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return sb.ReadFile(ctx, "s", "/a")
		}, `{"action":"readFile","encoding":"base64","path":"/a","sandboxId":"` + boxID + `"}`},
		"destroy": {func(ctx context.Context, sb *step.Sandbox) (any, error) {
			return nil, sb.Destroy(ctx, "s")
		}, `{"action":"destroy","sandboxId":"` + boxID + `"}`},
	} {
		t.Run(name, func(t *testing.T) {
			ops := inBox(t, nil, tc.use).ops(t)
			if len(ops) != 1 || ops[0]["op"] != "Sandbox" || ops[0]["id"] != h("s", 0) || ops[0]["name"] != "s" {
				t.Fatalf("ops = %v", ops)
			}
			if b, _ := json.Marshal(ops[0]["request"]); string(b) != tc.want {
				t.Fatalf("request = %s\nwant      %s", b, tc.want)
			}
		})
	}
}

func TestSandboxResults(t *testing.T) {
	binary := []byte{0xff, 0x00, 0x01}
	a := inBox(t, map[string]any{
		h("run", 0):  data(map[string]any{"exitCode": 2, "stdout": "out", "stderr": "err", "stdoutTruncated": false, "stderrTruncated": true}),
		h("read", 0): data(map[string]any{"content": base64.StdEncoding.EncodeToString(binary), "encoding": "base64"}),
		h("w", 0):    data(nil),
		h("end", 0):  data(nil),
	}, func(ctx context.Context, sb *step.Sandbox) (any, error) {
		res, err := sb.Run(ctx, "run", "x", step.CommandOpts{})
		if want := (step.CommandResult{ExitCode: 2, Stdout: "out", Stderr: "err", StderrTruncated: true}); err != nil || res != want {
			t.Errorf("Run gave %+v, %v", res, err)
		}
		if b, err := sb.ReadFile(ctx, "read", "/a"); err != nil || !bytes.Equal(b, binary) {
			t.Errorf("ReadFile gave %v, %v", b, err)
		}
		return "ok", errors.Join(sb.WriteFile(ctx, "w", "/a", binary), sb.Destroy(ctx, "end"))
	})
	if a.status != 200 || string(a.body) != `"ok"` {
		t.Fatalf("got %d %s", a.status, a.body)
	}
}

func TestSandboxErrors(t *testing.T) {
	a := inBox(t, map[string]any{
		h("run", 0): map[string]any{"error": map[string]string{"name": "SandboxTimeout", "message": "too long"}},
	}, func(ctx context.Context, sb *step.Sandbox) (any, error) {
		_, err := sb.Run(ctx, "run", "sleep 999", step.CommandOpts{})
		var se *step.StepError
		return errors.As(err, &se) && se.Name == step.SandboxTimeout, nil
	})
	if a.status != 200 || string(a.body) != "true" {
		t.Fatalf("got %d %s", a.status, a.body)
	}
	// Too big a file fails the run at once: it can not work on the next try.
	a = inBox(t, nil, func(ctx context.Context, sb *step.Sandbox) (any, error) {
		return nil, sb.WriteFile(ctx, "s", "/a", []byte(strings.Repeat("x", 2*1024*1024+1)))
	})
	if a.status != 500 || a.errBody(t).Name != "NonRetriableError" {
		t.Fatalf("got %d %s", a.status, a.body)
	}
	if _, err := step.CreateSandbox(context.Background(), "box", step.SandboxOpts{}); !errors.Is(err, step.ErrNotInFunction) {
		t.Fatalf("outside a function: %v", err)
	}
}

func TestSandboxInParallel(t *testing.T) {
	ops := inBox(t, nil, func(ctx context.Context, sb *step.Sandbox) (any, error) {
		command := func(id string) func(ctx context.Context) (any, error) {
			return func(ctx context.Context) (any, error) { return sb.Run(ctx, id, id, step.CommandOpts{}) }
		}
		return nil, group.Parallel(ctx, command("a"), command("b")).AnyError()
	}).ops(t)
	if len(ops) != 2 || ops[0]["name"] != "a" || ops[1]["name"] != "b" || ops[1]["op"] != "Sandbox" {
		t.Fatalf("ops = %v", ops)
	}
}
