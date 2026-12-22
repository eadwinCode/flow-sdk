import type { InvokeRequest, MemoEntry } from "@clevix/protocol";
import { describe, expect, it } from "vitest";
import { execute, type ExecResult } from "../src/execute.ts";
import { Flow, hashStepId as h, SANDBOX_ERRORS, StepError, type FlowFunction, type Sandbox } from "../src/index.ts";

const INFO = { sandboxId: "run_1.1.box", name: "box", image: "node", vcpu: 1, memoryMb: 1024, expiresAt: 1_800_000_000_000 };
const BOX: Record<string, MemoEntry> = { [h("box", 0)]: { data: INFO } };
const event = { id: "evt_1", name: "x", data: {}, ts: 1 };

/** Calls the function once, as the engine does, with the answer as it goes over the wire. */
async function call(handler: FlowFunction["handler"], memo: Record<string, MemoEntry> = {}, targetStepId?: string): Promise<ExecResult> {
  const fn = new Flow({ id: "shop" }).createFunction({ id: "fn" }, { event: "x" }, handler);
  const request: InvokeRequest = { fnId: "fn", runId: "run_1", event, events: [event], memo, attempt: 0, maxAttempts: 3, ...(targetStepId ? { targetStepId } : {}) };
  return JSON.parse(JSON.stringify(await execute(fn, request))) as ExecResult;
}

const inBox = (use: (sb: Sandbox) => unknown, memo: Record<string, MemoEntry> = {}) =>
  call(async ({ step }) => use(await step.sandbox.create("box")), { ...BOX, ...memo });

const op = (id: string, request: object) => ({ type: "ops", ops: [{ op: "Sandbox", id: h(id, 0), name: id, request }] });

describe("step.sandbox", () => {
  it("reports a create with only what the user set, and gives the sandbox back on replay", async () => {
    expect(await call(({ step }) => step.sandbox.create("box"))).toEqual(op("box", { action: "create" }));
    const options = { name: "tests", image: "go", vcpu: 2, memoryMb: 4096, env: { CI: "1" }, internet: false, idleTimeout: "5m" };
    expect(await call(({ step }) => step.sandbox.create("box", options))).toEqual(op("box", { action: "create", ...options }));
    expect(await inBox((sb) => sb)).toMatchObject({ type: "done", output: INFO });
  });

  it("reports each action as its own step", async () => {
    const sandboxId = INFO.sandboxId;
    expect(await inBox((sb) => sb.commands.run("test", "npm test", { cwd: "/work/app", env: { A: "b" }, timeout: "10m" }))).toEqual(
      op("test", { action: "run", sandboxId, command: "npm test", cwd: "/work/app", env: { A: "b" }, timeout: "10m" }),
    );
    expect(await inBox((sb) => sb.commands.run("test", ["go", "test"]))).toEqual(op("test", { action: "run", sandboxId, command: ["go", "test"] }));
    expect(await inBox((sb) => sb.files.write("w", "/work/a", "é"))).toEqual(op("w", { action: "writeFile", sandboxId, path: "/work/a", content: "é" }));
    expect(await inBox((sb) => sb.files.read("r", "/work/a"))).toEqual(op("r", { action: "readFile", sandboxId, path: "/work/a" }));
    expect(await inBox((sb) => sb.files.readBytes("r", "/work/a"))).toEqual(op("r", { action: "readFile", sandboxId, path: "/work/a", encoding: "base64" }));
    expect(await inBox((sb) => sb.destroy("end"))).toEqual(op("end", { action: "destroy", sandboxId }));
  });

  it("gives results back, also of a command that ended with an error code", async () => {
    const result = { exitCode: 2, stdout: "out", stderr: "err", stdoutTruncated: false, stderrTruncated: true };
    expect(await inBox((sb) => sb.commands.run("test", "x"), { [h("test", 0)]: { data: result } })).toEqual({ type: "done", output: result });
    expect(await inBox((sb) => sb.files.read("r", "/a"), { [h("r", 0)]: { data: { content: "hi", encoding: "utf8" } } })).toEqual({ type: "done", output: "hi" });
    expect(await inBox((sb) => sb.destroy("end"), { [h("end", 0)]: { data: null } })).toEqual({ type: "done", output: null });
  });

  it("sends and reads any bytes", async () => {
    const bytes = Uint8Array.from({ length: 100_000 }, (_, i) => i % 256);
    const content = Buffer.from(bytes).toString("base64");
    expect(await inBox((sb) => sb.files.write("w", "/a", bytes))).toEqual(
      op("w", { action: "writeFile", sandboxId: INFO.sandboxId, path: "/a", content, encoding: "base64" }),
    );
    let read: Uint8Array | undefined;
    await inBox(async (sb) => void (read = await sb.files.readBytes("r", "/a")), { [h("r", 0)]: { data: { content, encoding: "base64" } } });
    expect(Buffer.from(read!).equals(Buffer.from(bytes))).toBe(true);
  });

  it("refuses a file over 2 MB at once, with no retry", async () => {
    const max = 2 * 1024 * 1024;
    expect(await inBox((sb) => sb.files.write("w", "/a", "x".repeat(max)))).toMatchObject({ type: "ops" });
    // Counted in bytes, not letters.
    for (const big of ["é".repeat(max / 2 + 1), new Uint8Array(max + 1)]) {
      expect(await inBox((sb) => sb.files.write("w", "/a", big))).toMatchObject({ type: "error", noRetry: true, error: { name: "NonRetriableError" } });
    }
  });

  it("throws for a big file on every call, also when another step is the target", async () => {
    const handler: FlowFunction["handler"] = async ({ step }) => {
      const sb = await step.sandbox.create("box");
      const caught = await sb.files.write("w", "/a", new Uint8Array(3_000_000)).then(() => "no", () => "yes");
      return Promise.all([step.run("a", () => caught), step.run("b", () => 1)]);
    };
    expect(await call(handler, BOX)).toMatchObject({ ops: [{ op: "StepPlanned", name: "a" }, { op: "StepPlanned", name: "b" }] });
    expect(await call(handler, BOX, h("a", 0))).toMatchObject({ ops: [{ op: "StepCompleted", name: "a", data: "yes" }] });
  });

  it("sends text as base64 when that is smaller", async () => {
    const text = "\0".repeat(1_000_000);
    const out = await inBox((sb) => sb.files.write("w", "/a", text));
    expect(out).toEqual(op("w", { action: "writeFile", sandboxId: INFO.sandboxId, path: "/a", content: Buffer.from(text).toString("base64"), encoding: "base64" }));
    expect(await inBox((sb) => sb.files.write("w", "/a", 'a "quoted"\nline\n'))).toMatchObject({ ops: [{ request: { content: 'a "quoted"\nline\n' } }] });
  });

  it("throws a failed action as a StepError with the engine's name", async () => {
    const memo = { [h("test", 0)]: { error: { name: "SandboxTimeout", message: "too long" } } };
    const out = await inBox(async (sb) => {
      try {
        await sb.commands.run("test", "sleep 999");
      } catch (err) {
        return err instanceof StepError && err.name === SANDBOX_ERRORS.timeout && err.stepId;
      }
    }, memo);
    expect(out).toEqual({ type: "done", output: "test" });
  });

  it("runs next to other steps, and is not reported again while one of those runs", async () => {
    const both = async (sb: Sandbox, run: (id: string, fn: () => number) => Promise<number>) =>
      Promise.all([sb.commands.run("a", "x"), sb.commands.run("a", "y"), run("b", () => 1)]);
    const handler: FlowFunction["handler"] = async ({ step }) => both(await step.sandbox.create("box"), (id, fn) => step.run(id, fn));
    expect(await call(handler, BOX)).toMatchObject({
      ops: [
        { op: "Sandbox", id: h("a", 0), request: { command: "x" } },
        { op: "Sandbox", id: h("a", 1), request: { command: "y" } },
        { op: "StepPlanned", id: h("b", 0) },
      ],
    });
    expect(await call(handler, BOX, h("b", 0))).toEqual({ type: "ops", ops: [{ op: "StepCompleted", id: h("b", 0), name: "b", data: 1 }] });
  });
});
