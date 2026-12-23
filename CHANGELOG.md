# Changelog

## Unreleased

- **Sandboxes are on**, for the paid plans. No SDK update needed after v0.11.0. See
  [Sandboxes](docs/sandboxes.md).

## v0.11.0

- **Sandbox steps, coming soon.** `step.sandbox.create` / Go `step.CreateSandbox` start a
  small, separate Linux machine for the run, with steps to run commands, write and read
  files, and remove it. Sandboxes are not turned on in Clevix Flow yet, so do not use
  these steps: the run would fail. See [Sandboxes](docs/sandboxes.md).
- **TypeScript: a step call with wrong input now throws on every call.** Before, a caught
  error from `step.sleep("id", "nonsense")` was not thrown again while the engine ran a
  parallel step, and the run failed with `StepNotFound`.

- **Engine change (v2.7.0), no SDK update needed.** While a whole app is paused
  (**Pause all** in the dashboard, or billing), `flow.functions.resume(fn)` / Go
  `client.Functions().Resume` gets `409`, on every plan. Before, it resumed the
  function and ended the app's pause. Resume the app in the dashboard. Pausing works
  as before. While the app is paused, a deploy adds its new (or returning) functions
  paused too.

## v0.10.0

- **`FLOW_DEV` is now `FLOW_LOCAL_DEV`.** Dev mode (no signature checks, and no keys
  needed with a local engine) is turned on with `FLOW_LOCAL_DEV=1`, the same name the
  local engine uses. `FLOW_DEV` is no longer read: if you set it, set `FLOW_LOCAL_DEV=1`
  instead. `isDev` / `Dev` in code are unchanged.
- **Dev mode turns on by itself for a local engine.** When `FLOW_LOCAL_DEV` is not
  set and `FLOW_BASE_URL` is on `localhost`, `127.0.0.1` or `host.docker.internal`, the
  app is in dev mode, and logs that it is. `FLOW_LOCAL_DEV=1` turns it on for any
  address. An app that runs with keys against a local engine and should check
  signatures must now pass `isDev: false` / `Dev: flow.BoolPtr(false)` in code.
- **A `PUT` to your app's endpoint must be signed.** Before, anyone could send one and
  make the app sync, with a URL taken from their own `Host` header. Now the app checks
  the signature, like it does for `GET` and `POST`, and answers an unsigned `PUT` with
  `401`. In dev mode (`FLOW_LOCAL_DEV=1`) it checks nothing, as before. If your deploy
  sends `curl -X PUT https://your-app/api/flow`, change it to a plain request
  (`curl https://your-app/api/flow`): any request starts the sync at boot. Or press
  **Resync**. Apps that wrapped `Serve()` to refuse `PUT` can drop that.

## v0.9.0

- **Local dev with no keys.** With `FLOW_DEV=1` and no keys, the app now syncs, sends
  events, loads big run state and calls `/v1/...` with no key, where it used to refuse
  or skip. A local engine in local mode (`FLOW_LOCAL_DEV=1`, set by `bun run dev` and
  the Docker image) takes these calls and adds the app to its built-in workspace. Any
  other engine still answers `401`. Nothing changes when a key is set, or without
  `FLOW_DEV=1`. See [Local development](docs/local-dev.md#with-no-keys).

## v0.8.0

Calls so an app can run its own queue tools on Flow: pause a function, see a failed
run, and retry it. Each needs an engine that has the new routes; with an older engine
they fail with `404`.

- **Pause and resume a function.** TypeScript `flow.functions.pause(fn)` and
  `resume(fn)`, Go `client.Functions().Pause(ctx, id)` and `Resume`. As the dashboard's
  Pause: new runs are refused, and active runs pause at their next step. Routes:
  `POST /v1/functions/{id}/pause` and `/resume`.
- **Hold a start while paused.** `flow.start(fn, { whenPaused: "hold" })`, Go
  `StartOpts.WhenPaused: "hold"`: a paused function takes the run, which waits paused
  and starts on resume. The default stays `"refuse"`.
- **One run, and retry.** TypeScript `flow.runs.get(runId)` and `retry(runId)`, Go
  `client.Runs().Get` and `Retry`. `get` gives the run's status, tags, attempts, error
  and the event that started it, with no index lag. `retry` is the dashboard's Retry:
  a failed or cancelled run goes on from where it stopped, under the same ID. Routes:
  `GET /v1/runs/{id}` and `POST /v1/runs/{id}/retry`.
- **Delete a run that has ended.** TypeScript `flow.runs.delete(runId)`, Go
  `client.Runs().Delete`: as its retention would later, now. Route:
  `POST /v1/runs/{id}/delete`.
- **List oldest first.** `flow.runs.list({ order: "oldest" })`, Go
  `ListRunsOpts.Order: "oldest"`.
- **A start right after a delete.** A start with the `id` of a run just deleted now
  answers `reason: "deleted"` until the run is gone (a few seconds), not a start that
  never runs.
- Pausing, resuming and deleting need an app's own signing key. A shared key from
  before gets `403`.

## v0.7.0

New calls so an app can run a job queue, an event bus and live output streams on
Flow (what agentic-kit needs). Each needs an engine that has the new routes; with
an older engine they fail with `404`.

- **Start a run directly, and learn if it did not start.** TypeScript
  `flow.start(fn, { data, id, user })`, Go `client.Start(ctx, functionID, flow.StartOpts{...})`.
  It answers `{ started: true, runId, eventId }`, or `{ started: false, reason }` with
  `reason` `"singleton"` (and the `activeRunId` that holds the key), `"paused"` or
  `"not_found"`. It does not throw for those. Singleton, throttle, concurrency and
  priority apply; rate limit, debounce and batching do not. The same `id` lands on the
  same run (`existed: true`). Route: `POST /v1/functions/{id}/start`.
- **Run tags.** A new function option: up to 3 named expressions over `event`,
  worked out when a run starts. TypeScript `tags: { orderId: "event.data.orderId" }`,
  Go `FunctionOpts.Tags`. They go to the engine in the manifest (`tags` in the
  function config). Both SDKs check the count and the names at `createFunction`.
- **Find, count and cancel runs.** TypeScript `flow.runs.list`, `counts`, `singleton`
  and `cancel`; Go `client.Runs().List`, `Counts`, `Singleton` and `Cancel`. List by
  function, status and tag; count by status; look up the run that holds a singleton
  key (no index lag); cancel by run ID, singleton key or tag. Routes: `GET /v1/runs`,
  `GET /v1/runs/counts`, `GET /v1/functions/{id}/singleton`, `POST /v1/runs/cancel`.
- **Attempts in the failure event.** `inngest/function.failed` has `attempts`: how
  many times the call that failed the run was tried (0 when no try failed). TypeScript: `onFailure` gets `attempts`. Go:
  a new `FailedEventData` type for a failure function's event data.
- **Subscribe to realtime from a server.** TypeScript `flow.realtime.subscribe({ channel, topics, onMessage })`,
  Go `client.Realtime().Subscribe(ctx, flow.SubscribeOpts{...})`. Each makes its own
  token before every connect, and connects at the client's `baseUrl`. Messages can be
  lost on a reconnect: read missed state from your own store.
- **Many channels on one socket.** `flow.realtime.token` and `subscribe` take
  `channels` (1 to 100) instead of `channel`. Go: `Realtime().TokenMany` and
  `SubscribeOpts.Channels`. `RealtimeToken` has an optional `channels`.
- **Type change: `RealtimeToken.channel` is now optional** (`channel?: string`), since
  a token for many channels has `channels` instead. TypeScript code that reads
  `token.channel` as a `string` no longer type-checks: use `token.channel ?? ""`, or
  check it first.
- **Publish many at once.** TypeScript `flow.realtime.publishMany(messages)`, Go
  `Realtime().PublishMany(ctx, []flow.RealtimeOut{...})`: 1 to 100 messages in one
  call, all or none.
- **Streams: kept output, read from any offset.** TypeScript `flow.streams.open`,
  `append`, `snapshot`, `close`, `delete`, `token` and `read` (an async iterable), and
  `readStream` in `@clevix/flow/realtime` for the browser. Go `client.Streams()` with
  the same calls, `Read` as an `iter.Seq2`. New errors: `StreamGoneError` and
  `StreamClosedError` (TypeScript), `ErrStreamGone` and `ErrStreamClosed` (Go). See
  [docs/streams.md](docs/streams.md).
- **Go has its first dependency:** `github.com/coder/websocket`, for `Subscribe` and
  `Streams().Read`.
- Docs: sleeps have no upper limit, and a sleeping run is never deleted while it
  sleeps.

- **New default engine URL: `https://worker.flow.clevixstudio.com`.** Both SDKs
  use it when `FLOW_BASE_URL` is not set (`flow.DefaultBaseURL` in Go,
  `DEFAULT_BASE_URL` in TypeScript). The old host, `https://worker.clevixstudio.com`,
  still works for now, so apps on older SDKs keep running. It will be turned off
  later. If you set `FLOW_BASE_URL` to the old host, change it to the new one.
- **Docs website:** the guides in `docs/` are now also built as a website with
  VitePress, and put on GitHub Pages from `main`
  ([eadwincode.github.io/flow-sdk](https://eadwincode.github.io/flow-sdk/)). The docs
  are rewritten for readers new to durable functions, with full guides for
  background jobs, webhooks and crons, and new reference pages (settings, HTTP API,
  limits). Every code example is a file in `examples/` that CI type-checks (and, for
  Go, vets and builds) against the SDK. `docs/scheduling.md` is now `docs/crons.md`.
- **This repo uses Bun instead of pnpm** to install, test and pack. Apps change
  nothing: the release `.tgz` files hold the same files and the same code as
  before. Only small details of the packed `package.json` differ (no `prepack`
  script, keys in another order).

## v0.6.5

- **Sync at boot: a deploy needs no Resync.** When the app starts, both SDKs ask the
  engine for the hash of the app's last sync (`GET {base}/apps/{appId}/sync?hash=<own
  hash>`) and send the manifest (`PUT`) only when it is not their own. The hash covers
  every function's config and the SDK language and version, so an SDK upgrade syncs
  too. Go: at the first `client.Serve()`. Express: when `serve` is called. Next.js
  and Hono: on the first request. Cloudflare Workers: on the first request of each
  isolate, in `ctx.waitUntil`, so it never slows the request.
- **The check repeats** every `checkEveryMs` the engine gives (5 minutes), so a copy
  left on a new version (a kept canary) still syncs. Node: a timer that does not
  keep the process alive. Go: a goroutine, 1 second after `Serve`; new
  `client.Close()` stops it. Workers: the first request after that time. Next.js on
  Vercel: in the request's `waitUntil`. The check and its `PUT` try the fallback
  signing key on a `401`. It runs in the background, sends
  no URL (the engine keeps the one it has), and only logs when it fails. Needs an
  engine with `GET /apps/:id/sync`; with an older one it logs a warning and the app
  runs as before.
- **Rolling deploys:** while the engine's guard is on, its check answer has
  `retryAt`; the SDK then does not `PUT`, and checks again at that time. A `PUT` that
  still gets `409 ManifestReplaced` is logged as a warning and handled the same way.
  So a rollback by deploy still syncs, a little later.
- New option to turn it off: `serve({ ..., syncOnBoot: false })` (TypeScript),
  `ClientOpts.NoSyncOnBoot` (Go).
- The manifest (`PUT` sync body and `GET` answer) has a new `manifestHash` field:
  `v1:` and the sha256 of its SDK and functions. New: `manifestHash()` (TypeScript),
  `client.ManifestHash()` (Go), and `AppManifest.ManifestHash` (Go). In Go,
  `AppManifest.URL` is now left out of the JSON when empty.
- The Cloudflare adapter now passes `ctx` on, and the fetch handler takes it as a
  third argument (`handler(request, env, ctx)`).
- A Worker with no traffic after a deploy syncs only on its first request. If that
  matters (for example, an app with only cron functions), keep
  `curl -X PUT <app-url>` as the last step of the deploy. See
  [docs/production.md](docs/production.md#sync-on-every-deploy).

## v0.6.0

- **Streamed answers: long steps behind a proxy.** Cloudflare's proxy ends a call
  that sends nothing for about 100 seconds (`524`), and nginx stops after 60. When
  the engine asks (`X-Flow-Stream: 1`), both SDKs now answer `200` at once, send a
  `\n` heartbeat every 20 seconds while the function runs, and send the real answer
  (status, retry headers, signature, body) at the end. So a step can run up to its
  step timeout behind a proxy or a tunnel. See "Streamed answers" in
  [docs/protocol.md](docs/protocol.md). Works with older engines: they do not ask,
  so the SDK answers as before.
- New options: `serve({ ..., streaming: false | { heartbeatMs } })` (TypeScript),
  `ClientOpts.NoStreaming` and `ClientOpts.HeartbeatInterval` (Go).
- `@clevix/protocol`: `HEADERS.stream`, `streamedAnswerTail`, `parseStreamedAnswer`,
  `STREAM_ANSWER_HEADERS`, `STREAM_HEARTBEAT`, `DEFAULT_HEARTBEAT_MS`.
- The Express adapter now sends answers chunk by chunk instead of all at once.

## After v0.5.0 (docs only, shipped in v0.6.0)

- **Docs fix for v0.5.0:** the engine turns on "answers must be signed" for an app
  only when an admin's **Add app**, **Resync** or **Change URL** gets a signed
  answer, never from a normal call or a `PUT` sync (eadwinCode/clevix-worker#43).
  So a rolling deploy to v0.5.0 is safe: old copies of the app keep working while
  the deploy runs. Press **Resync** once when the deploy is done. A `PUT` from an
  SDK older than v0.5.0 still turns it off. The v0.5.0 entry below said the first
  signed answer turned it on; that was wrong after the engine change.
- **Going back to an SDK older than v0.5.0:** send the app's `PUT` sync at once
  (`curl -X PUT https://app/api/flow`). Until then the engine refuses its unsigned
  answers (steps that already ran may run again), and **Resync** can not turn the
  check off. The engine may keep the old setting for up to 10 seconds.
- Add app, Resync and Change URL also refuse an unsigned answer when the app's last
  sync said SDK v0.5.0 or later, so a relay can not strip the header and say the app
  runs an older SDK. The one case the engine can not catch is a new app's very first
  Add app.

## v0.5.0

- **Signed answers.** Both SDKs sign every answer to a signed call (the manifest
  `GET`, and every `POST` answer) with `X-Flow-Answer-Signature`, using the key that
  passed the call. The engine checks it, so a relay at a wrong URL can not change a
  manifest or a step result, and Add app and Change URL can check that the app is
  really at the URL typed in. See "Answer signature" in
  [docs/protocol.md](docs/protocol.md). Needs a proxy in front of the app to pass the
  `Host` header on, for Add app and Change URL.
  Works with older engines (they ignore the header). Once an engine has seen a
  signed answer from an app, it refuses unsigned ones; to go back to an older SDK,
  sync with `PUT` after the downgrade.
- New in `@clevix/protocol`: `signAnswer`, `verifyAnswer`, `matchSignature`
  (`verifySignature` that says which key matched), `HEADERS.answerSignature`.

## v0.4.0

- **Realtime.** Functions send live messages to browsers:
  `flow.realtime.publish()` / `client.Realtime().Publish()`, tokens for the browser
  with `flow.realtime.token()` / `client.Realtime().Token()`, and in the browser
  `subscribe()` from `@clevix/flow/realtime` or the `useRealtime()` hook from
  `@clevix/flow/react` (React is an optional peer dependency). See
  [docs/realtime.md](docs/realtime.md). Needs an engine with realtime
  (eadwinCode/clevix-worker#39) and its `REALTIME_TOKEN_SECRET` set.
  A token holds **one open socket at a time**: get a new token for every connect
  (`subscribe()` and `useRealtime()` do). Do not cache or share a token between
  tabs; the second connect fails and keeps retrying.
- **`timeouts.finish`** (Go: `Timeouts.Finish`): the longest a whole run may take,
  counted from its first step call. A run still going then is cancelled with
  `FunctionTimeout`. Needs an engine that has it; an older engine ignores it.
- Docs: the engine now sends `inngest/function.cancelled` when a run is cancelled,
  with the same data as `inngest/function.failed`.

## v0.3.0

- **Apps are added by URL.** In the engine's dashboard, **Apps → Add app** makes the
  app's own signing key (shown once), and then the engine calls the app's endpoint
  to read its functions. The new flow: Add app → copy the key into the app as
  `FLOW_SIGNING_KEY` → deploy the app → Connect. See
  [docs/getting-started.md](docs/getting-started.md).
- **One signing key per app.** No SDK change: each app gets its own
  `FLOW_SIGNING_KEY`, and `FLOW_SIGNING_KEY_FALLBACK` while you rotate that app's
  key. An app's key can not sync another app. Needs an engine with per-app keys.
- **`FLOW_SERVE_URL` and the `serveUrl` / `ServeURL` option are gone.** The engine
  already knows the app's URL. A `PUT` sync sends the URL of the request it got
  (origin and path), as before when the setting was not set. Remove the variable
  from your apps; it is ignored.
- **`FLOW_BASE_URL` defaults to `https://worker.clevixstudio.com`** (option, then the
  env var, then the default; empty counts as not set). Set it only if you run your
  own engine. New exports: `DEFAULT_BASE_URL` (TypeScript), `flow.DefaultBaseURL` (Go).
  The `500 NoBaseUrl` answer to a sync is gone.

## v0.2.0

- **New signing key format: `signkey-<64 hex>`.** The engine no longer has
  environments, so keys no longer carry one (was `signkey-<env>-<64 hex>`).
  Both SDKs refuse the old format, and SDK v0.1.0 refuses the new one.
  Upgrade an app together with its new `FLOW_SIGNING_KEY`, made in the
  dashboard of an engine that has this change.
- The sync answer has no `env` field.
- The SDK code now lives in this repo. `@clevix/protocol` is released here too,
  for the engine.

## v0.1.0

- First release: the Go SDK and `@clevix/flow`.
