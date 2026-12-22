import {
  MAX_SANDBOX_FILE_BYTES,
  type Opcode,
  type SandboxAction,
  type SandboxCreate,
  type SandboxFile,
  type SandboxInfo,
  type SandboxRequest,
  type SandboxResults,
  type SandboxRun,
  type SandboxRunResult,
} from "@clevix/protocol";
import { NonRetriableError } from "./errors.ts";

// `step.sandbox`: small, separate Linux machines a run can start (docs/protocol.md,
// "Sandbox steps"). Each call is one step that the engine does. Nothing runs here.

/** Settings of a new sandbox. The engine fills in what is not set, and checks the values. */
export type SandboxOptions = Omit<SandboxCreate, "action">;

/** Settings of one command. */
export type CommandOptions = Omit<SandboxRun, "action" | "sandboxId" | "command">;

/**
 * A running sandbox. Every method is a step, so it takes a step ID first. It works only in
 * the run that made it, and the engine removes it when that run ends.
 */
export interface Sandbox extends SandboxInfo {
  commands: {
    /**
     * Runs a command and waits for it to end. Text runs through `/bin/sh -c`; a list is a
     * program and its arguments, with no shell. Any exit code is a result, not an error.
     */
    run(id: string, command: string | string[], options?: CommandOptions): Promise<SandboxRunResult>;
  };
  files: {
    /** Writes a file (at most 2 MB), replacing what is there. Missing folders are made. */
    write(id: string, path: string, content: string | Uint8Array): Promise<void>;
    /** Reads a file as text. It fails if the file is not UTF-8: use `readBytes` then. */
    read(id: string, path: string): Promise<string>;
    /** Reads any file. */
    readBytes(id: string, path: string): Promise<Uint8Array>;
  };
  /** Removes the sandbox now. Fine if it is already gone. */
  destroy(id: string): Promise<void>;
}

export interface SandboxTools {
  /** Starts a new sandbox. */
  create(id: string, options?: SandboxOptions): Promise<Sandbox>;
}

const encoder = new TextEncoder();

/** How execute.ts makes a step: its result from the memo, or a new opcode. */
type Call = <T>(id: string, makeOp: (hashed: string) => Opcode) => Promise<T>;

export function sandboxTools(call: Call): SandboxTools {
  // `request` is a function: a file is only encoded and checked when the step is new.
  const send = <A extends SandboxAction>(id: string, request: () => SandboxRequest & { action: A }) =>
    call<SandboxResults[A]>(id, (hashed) => ({ op: "Sandbox", id: hashed, name: id, request: request() }));

  const handle = (info: SandboxInfo): Sandbox => {
    const { sandboxId } = info;
    return {
      ...info,
      commands: {
        run: (id, command, options) => send(id, () => ({ ...options, action: "run", sandboxId, command })),
      },
      files: {
        write: async (id, path, content) => {
          await send(id, () => ({ action: "writeFile", sandboxId, path, ...encodeContent(path, content) }));
        },
        read: async (id, path) => (await send(id, () => ({ action: "readFile", sandboxId, path }))).content,
        readBytes: async (id, path) =>
          fromBase64((await send(id, () => ({ action: "readFile", sandboxId, path, encoding: "base64" }))).content),
      },
      destroy: async (id) => {
        await send(id, () => ({ action: "destroy", sandboxId }));
      },
    };
  };

  return {
    create: async (id, options) => handle(await send(id, () => ({ ...options, action: "create" }))),
  };
}

function encodeContent(path: string, content: string | Uint8Array): Partial<SandboxFile> & { content: string } {
  const bytes = typeof content === "string" ? encoder.encode(content) : content;
  // Checked here since a much bigger one would not even reach the engine.
  if (bytes.length > MAX_SANDBOX_FILE_BYTES) {
    throw new NonRetriableError(`${path} is ${bytes.length} bytes; a sandbox file step takes at most ${MAX_SANDBOX_FILE_BYTES}`);
  }
  const encoded: SandboxFile = { content: toBase64(bytes), encoding: "base64" };
  if (typeof content !== "string") return encoded;
  // JSON writes a control character as 6 bytes, so text full of them is smaller as base64.
  return encoder.encode(JSON.stringify(content)).length > encoded.content.length + 2 ? encoded : { content };
}

function toBase64(bytes: Uint8Array): string {
  let text = "";
  // In parts: a call takes only so many arguments.
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

function fromBase64(text: string): Uint8Array {
  return Uint8Array.from(atob(text), (c) => c.charCodeAt(0));
}
