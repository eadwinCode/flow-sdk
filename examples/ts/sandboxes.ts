// Sandboxes: run commands in a small, separate Linux machine.
// Not turned on yet: see docs/sandboxes.md before you use these steps.
// Run: node sandboxes.ts
// Needs FLOW_SIGNING_KEY and FLOW_EVENT_KEY (and FLOW_BASE_URL for a local engine).
import express from "express";
import { Flow, SANDBOX_ERRORS, StepError } from "@clevix/flow";
import { serve } from "@clevix/flow/express";

const flow = new Flow({ id: "code-runner" });

// #region run-code
const runCode = flow.createFunction(
  { id: "run-code" },
  { event: "code/submitted" },
  async ({ event, step }) => {
    // Code from a user: no internet, and it never runs in your own app.
    const sb = await step.sandbox.create("create", { image: "python", internet: false });
    await sb.files.write("write-code", "/work/main.py", event.data.code);

    try {
      const res = await sb.commands.run("run", ["python3", "main.py"], { timeout: "30s" });
      return { ok: res.exitCode === 0, output: res.stdout, errors: res.stderr };
    } catch (err) {
      if (err instanceof StepError && err.name === SANDBOX_ERRORS.timeout) {
        return { ok: false, output: "", errors: "It took over 30 seconds." };
      }
      throw err;
    }
    // No destroy needed: the sandbox goes when the run ends.
  },
);
// #endregion run-code

// #region test-repo
const testRepo = flow.createFunction(
  { id: "test-repo" },
  { event: "repo/pushed" },
  async ({ event, step }) => {
    const sb = await step.sandbox.create("create", { image: "go", vcpu: 2, memoryMb: 4096 });

    // A list, not text: a value from an event must not reach a shell.
    const clone = await sb.commands.run("clone", ["git", "clone", "--depth", "1", "--", event.data.url, "/work/repo"]);
    if (clone.exitCode !== 0) return { passed: false, log: clone.stderr };

    const test = await sb.commands.run("test", "go vet ./... && go test ./...", {
      cwd: "/work/repo",
      timeout: "10m",
    });
    // Stop paying for the machine before the slower work below.
    await sb.destroy("destroy");

    await step.run("report", () => report(event.data.url, test.exitCode === 0));
    return { passed: test.exitCode === 0, log: test.stdout + test.stderr };
  },
);
// #endregion test-repo

const app = express();
app.use("/api/flow", serve({ client: flow, functions: [runCode, testRepo] }));
const port = Number(process.env.PORT ?? 3000);
app.listen(port, () => console.log(`listening on http://127.0.0.1:${port}`));

// ---- A stand-in for your own code. ----

async function report(url: string, passed: boolean): Promise<void> {
  console.log(`${url}: ${passed ? "passed" : "failed"}`);
}
