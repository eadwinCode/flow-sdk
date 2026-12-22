# Sandboxes

A sandbox is a small, separate Linux machine that a run can start. You run commands in it,
write and read files, and it goes away when the run ends. Use one for:

- **Code you do not trust**, such as code from a user or an AI model. It never runs inside
  your own app.
- **Tools your app does not have**, such as another language, a compiler or `git`.
- **Long commands**, such as a build or a test run. Your app is not called while a
  command runs, so it can take longer than one call to your app may.

The code is in
[`examples/ts/sandboxes.ts`](https://github.com/eadwinCode/flow-sdk/blob/main/examples/ts/sandboxes.ts)
and [`examples/go/sandboxes/main.go`](https://github.com/eadwinCode/flow-sdk/blob/main/examples/go/sandboxes/main.go).

## Run a user's code

::: code-group
<<< @/../examples/ts/sandboxes.ts#run-code [TypeScript]
<<< @/../examples/go/sandboxes/main.go#run-code [Go]
:::

Every call is a step, so it has a step ID, and its result is kept. When the engine calls
your function again, a command that is done does not run again.

A command that ends with an error code is **not** a failed step. You get its `exitCode`,
`stdout` and `stderr`, and decide what to do.

## Test a repository

::: code-group
<<< @/../examples/ts/sandboxes.ts#test-repo [TypeScript]
<<< @/../examples/go/sandboxes/main.go#test-repo [Go]
:::

**Text or a list.** A command as text runs through `/bin/sh -c`, so `&&`, `|` and `*`
work. A list (Go: `Exec`) is a program and its arguments, with no shell. Use a list when a
part comes from an event or a user: in text, a value like `x; rm -rf /` would be run too.

Commands start in `/work`, or in `cwd` (Go: `Cwd`), as the user `root`.

## Images

`image` picks what is installed. The default is `node`.

| Image | What it has |
| --- | --- |
| `node` | Node.js 24, npm, pnpm and TypeScript |
| `python` | Python 3, pip and uv |
| `go` | Go 1.27, and gcc |
| `rust` | Rust with cargo, and gcc |
| `dotnet` | .NET 10 SDK (C#) |
| `full` | All of the above. Bigger, so its first start can be slower |

All of them are Debian Linux (x86-64) with `git`, `curl`, `jq`, `ripgrep`, `unzip` and an
SSH client. Install more with a command, such as `apt-get update && apt-get install -y
ffmpeg`. It is gone with the sandbox. Versions may get newer over time.

## Size

| Setting | Values | Default |
| --- | --- | --- |
| `vcpu` (Go: `VCPU`) | 1, 2 or 4, up to your plan's limit | 1 |
| `memoryMb` (Go: `MemoryMB`) | 1024, 2048 or 4096 for each vCPU, at most 12288 | 1024 for each vCPU |

The disk is 4 GB for each vCPU.

## Plans and price

Sandboxes are on the paid plans. Your plan sets how many you may have at once, the largest
size and the longest life: see **Billing** in the dashboard. They need SDK v0.11.0 or later.

You pay for the time a sandbox is on, also while it does nothing. Your plan's included
usage pays first, then your wallet. About, for one hour:

| Size | Price |
| --- | --- |
| 1 vCPU, 1024 MB | $0.08 |
| 2 vCPU, 4096 MB | $0.18 |
| 4 vCPU, 8192 MB | $0.36 |

**Usage** in the dashboard shows how much of your spend is sandboxes.

## Files

- One file is at most 2 MB. Files written at the same time (in one `Promise.all`, or
  `group.Parallel` in Go) are at most about 3 MB together.
- For something bigger, let a command in the sandbox download or upload it.
- Missing folders are made. A file that is there is replaced.
- In TypeScript, `files.read` gives text and `files.readBytes` gives any file. In Go,
  `ReadFile` gives bytes.

## How long a sandbox lives

It is removed when the first of these happens:

- the run ends: completed, failed or cancelled;
- you call `destroy`. You pay for the time it is on, so do this when more work follows;
- it had no command for its `idleTimeout`: 15 minutes, if you do not set it. A long
  `step.sleep` or `step.waitForEvent` counts as idle too;
- it reaches your plan's longest life. `expiresAt` says when that is;
- your account runs out of money (included usage and wallet), your plan ends, or your
  workspace is suspended. This can stop a command half way.

A sandbox works only in the run that made it, and nothing is kept after it.

If your workspace already has as many sandboxes as the plan allows, a new one waits for a
place. The run does not fail. So do not make one run hold a sandbox while it waits for
another run that needs one.

## Errors

A sandbox step that fails is **not tried again**: a command may not be safe to run twice.
Its `StepError` comes into your function at once. Compare its name with `SANDBOX_ERRORS`
(Go: `step.SandboxTimeout` and the others):

| Name | What happened | What to do |
| --- | --- | --- |
| `SandboxInvalid` | A setting is wrong: image, size, path or duration | Fix the code. The message says which |
| `SandboxNotAllowed` | Your plan has no sandboxes, or not this size; your account is out of money or suspended; or sandboxes are off | Read the message. Pick a smaller size or another plan, or add money on the Billing page |
| `SandboxStartFailed` | The machine did not start | Create one again, with a new step ID |
| `SandboxNotFound` | It was already removed, or is not this run's | Check `idleTimeout` and `destroy` |
| `SandboxLost` | The machine stopped during the step | Create one again, if the work is safe to repeat |
| `SandboxTimeout` | The command passed its `timeout` (5 minutes, if you do not set it) and was killed | Set a longer `timeout` |
| `SandboxCommandFailed` | The program or the folder is not there, or the command was cut off, for example out of memory | Read the message. Check the command, `cwd` and the image, or use more `memoryMb` |
| `SandboxFileFailed` | The file is missing, over 2 MB, or not text | Check the path, or read it as bytes |

**Retry and Rerun** in the dashboard start again with a new sandbox, and run its commands
again. So a command that changes something outside the sandbox should be safe to repeat.

## Keep it safe

- **Turn the internet off** for code you do not trust: `internet: false` (Go:
  `NoInternet: true`). It is on by default.
- **Give it few secrets.** Code in the sandbox can read everything in `env`. The dashboard
  shows only the names in `env`, not the values.
- **Do not print secrets.** Commands, their output and the files you read are stored with
  the run, and shown in the dashboard.

See [Limits](limits.md#sandboxes) for every limit, the
[TypeScript](typescript.md#stepsandbox) and [Go](go.md#sandboxes) reference for every
call, and [Protocol](protocol.md#sandbox-steps) for how the steps travel.
