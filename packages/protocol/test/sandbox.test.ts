import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  MAX_SANDBOX_FILE_BYTES,
  MAX_SANDBOX_OUTPUT_BYTES,
  type Opcode,
  SANDBOX_ERRORS,
  SANDBOX_IMAGES,
  type SandboxAction,
  type SandboxRequest,
  type SandboxResults,
} from "../src/index.ts";

const doc = readFileSync(new URL("../../../docs/protocol.md", import.meta.url), "utf8").replace(/\r\n/g, "\n");
const section = doc.split("\n### Sandbox steps\n")[1]!.split("\n### ")[0]!;

/** Every field of every action. `Required` makes this fail to compile when one is added. */
const requests: { [A in SandboxAction]: Required<Extract<SandboxRequest, { action: A }>> } = {
  create: {
    action: "create",
    name: "tests",
    image: "go",
    vcpu: 2,
    memoryMb: 4096,
    env: { CI: "1" },
    internet: false,
    idleTimeout: "5m",
  },
  run: { action: "run", sandboxId: "s", command: ["go", "test"], cwd: "/work", env: {}, timeout: 1000 },
  writeFile: { action: "writeFile", sandboxId: "s", path: "/work/a", content: "aGk=", encoding: "base64" },
  readFile: { action: "readFile", sandboxId: "s", path: "/work/a", encoding: "utf8" },
  destroy: { action: "destroy", sandboxId: "s" },
};

const results: SandboxResults = {
  create: { sandboxId: "s", name: "tests", image: "go", vcpu: 2, memoryMb: 4096, expiresAt: 1 },
  run: { exitCode: 1, stdout: "", stderr: "", stdoutTruncated: false, stderrTruncated: false },
  writeFile: null,
  readFile: { content: "hi", encoding: "utf8" },
  destroy: null,
};

describe("sandbox opcode", () => {
  it("is an Opcode, and its request keeps its own name", () => {
    const op: Opcode = { op: "Sandbox", id: "h", name: "step", request: requests.create };
    expect(op.name).toBe("step");
    expect(op.request.action === "create" && op.request.name).toBe("tests");
  });

  it("the docs list every field of every action and result", () => {
    const row = (action: string) => section.split("\n").find((l) => l.startsWith(`| \`${action}\` |`));
    for (const [action, request] of Object.entries(requests)) {
      const [, , fields = "", memo = ""] = row(action)?.split(" | ").join("|").split("|") ?? [];
      const names = [...fields.matchAll(/`(\w+)\??`/g)].map((m) => m[1]).sort();
      expect(names, action).toEqual(Object.keys(request).filter((k) => k !== "action").sort());
      const result = results[action as SandboxAction];
      if (result === null) expect(memo, action).toContain("`null`");
      else for (const key of Object.keys(result)) expect(memo, action).toContain(key);
    }
  });

  it("the docs list every image, error and limit", () => {
    for (const image of SANDBOX_IMAGES) expect(section).toContain(`\`${image}\``);
    const errors = [...section.matchAll(/^\| `(Sandbox\w+)` \|/gm)].map((m) => m[1]).sort();
    expect(errors).toEqual(Object.values(SANDBOX_ERRORS).sort());
    expect(section).toContain(`last ${MAX_SANDBOX_OUTPUT_BYTES / 1024} KB`);
    expect(section).toContain(`at most ${MAX_SANDBOX_FILE_BYTES / 1024 / 1024} MB`);
  });
});
