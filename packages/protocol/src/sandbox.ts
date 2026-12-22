// Wire types for sandboxes: small, separate Linux machines a run can start. The SDK
// reports a `Sandbox` opcode, the engine does the action, and the result comes back in
// the memo like any other step's. See "Sandbox steps" in docs/protocol.md.

/**
 * The images the engine has, by name. A request may name any image: the engine checks
 * it, so a new one needs no new SDK.
 */
export const SANDBOX_IMAGES = ["node", "python", "go", "rust", "dotnet", "full"] as const;
export type SandboxImage = (typeof SANDBOX_IMAGES)[number];

/** Most of stdout, and of stderr, that a command's result keeps (its end), in bytes. */
export const MAX_SANDBOX_OUTPUT_BYTES = 512 * 1024;
/** Biggest file one step may write or read, in bytes, after decoding. */
export const MAX_SANDBOX_FILE_BYTES = 2 * 1024 * 1024;

/** How file content travels: as text, or as base64 for anything that is not UTF-8. */
export type SandboxEncoding = "utf8" | "base64";

/** Start a new sandbox. Its result is a `SandboxInfo`. */
export interface SandboxCreate {
  action: "create";
  /** A label for the dashboard. Need not be unique. Default: the step's name. */
  name?: string;
  /** Default: "node". */
  image?: SandboxImage | (string & {});
  /** 1, 2 or 4, up to the plan's limit. Default: 1. */
  vcpu?: number;
  /** 1024, 2048 or 4096 for each vCPU, at most 12288. Default: 1024 for each vCPU. */
  memoryMb?: number;
  /** Set for every command in this sandbox. */
  env?: Record<string, string>;
  /** False: no internet access. Default: true. */
  internet?: boolean;
  /** Stop the sandbox after this long with no command. Default: "15m". */
  idleTimeout?: string | number;
}

/** Run one command and wait for it to end. Its result is a `SandboxRunResult`. */
export interface SandboxRun {
  action: "run";
  sandboxId: string;
  /** Text runs through `/bin/sh -c`. A list is a program and its arguments, with no shell. */
  command: string | string[];
  /** Absolute path. Default: "/work". */
  cwd?: string;
  /** Added to the sandbox's `env`, and wins over it. */
  env?: Record<string, string>;
  /** Kill the command after this long; the step then fails. Default: "5m". */
  timeout?: string | number;
}

/** Write one file, replacing what is there. Its result is null. */
export interface SandboxWriteFile {
  action: "writeFile";
  sandboxId: string;
  /** Absolute path. Missing folders are made. */
  path: string;
  content: string;
  /** Default: "utf8". */
  encoding?: SandboxEncoding;
}

/** Read one file. Its result is a `SandboxFile`. */
export interface SandboxReadFile {
  action: "readFile";
  sandboxId: string;
  /** Absolute path. */
  path: string;
  /** Default: "utf8". */
  encoding?: SandboxEncoding;
}

/** Remove the sandbox. Its result is null, also when the sandbox is already gone. */
export interface SandboxDestroy {
  action: "destroy";
  sandboxId: string;
}

export type SandboxRequest =
  | SandboxCreate
  | SandboxRun
  | SandboxWriteFile
  | SandboxReadFile
  | SandboxDestroy;

export type SandboxAction = SandboxRequest["action"];

export interface SandboxInfo {
  /** Made by the engine. Works only in the run that created the sandbox. */
  sandboxId: string;
  name: string;
  image: string;
  vcpu: number;
  memoryMb: number;
  /** The engine removes the sandbox at this time at the latest (ms since epoch). */
  expiresAt: number;
}

export interface SandboxRunResult {
  /** Any exit code is a result, not an error. */
  exitCode: number;
  stdout: string;
  stderr: string;
  /** True: only the end of that stream was kept (MAX_SANDBOX_OUTPUT_BYTES). */
  stdoutTruncated: boolean;
  stderrTruncated: boolean;
}

export interface SandboxFile {
  content: string;
  encoding: SandboxEncoding;
}

/** The memo value of each action's step. */
export interface SandboxResults {
  create: SandboxInfo;
  run: SandboxRunResult;
  writeFile: null;
  readFile: SandboxFile;
  destroy: null;
}

/** The `name` of the error a failed sandbox step has. The engine never retries one. */
export const SANDBOX_ERRORS = {
  /** The request is wrong: an unknown image, a bad size, path or duration. */
  invalid: "SandboxInvalid",
  /** The plan has no sandboxes, or not this size; or they are turned off. */
  notAllowed: "SandboxNotAllowed",
  /** The machine did not start. */
  startFailed: "SandboxStartFailed",
  /** No such sandbox in this run, or it was already removed. */
  notFound: "SandboxNotFound",
  /** The machine stopped during the step. A command may have done part of its work. */
  lost: "SandboxLost",
  /** The command passed its `timeout` and was killed. */
  timeout: "SandboxTimeout",
  /** The program or the working folder is not there, or the command never started. */
  commandFailed: "SandboxCommandFailed",
  /** The file is missing, too big, or not UTF-8 when read as "utf8". */
  fileFailed: "SandboxFileFailed",
} as const;
export type SandboxErrorName = (typeof SANDBOX_ERRORS)[keyof typeof SANDBOX_ERRORS];
