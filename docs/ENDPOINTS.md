# xs endpoints

bagua-grep does not call any endpoint. It reads frames that you already have as
files or on stdin. This page records the xs (cablehead/xs) store contract from
SPEC.md so you know what frames look like and which fields are used.

## Store HTTP API (Unix socket `./store/sock`, or TCP/iroh)

- `GET /` cat stream. Query: `follow` (`true` or heartbeat ms), `new`, `after`, `from`, `limit`, `last`, `topic`, `with-timestamp`. NDJSON by default, SSE with `Accept: text/event-stream`. Topic globs: `prefix.*`, `*`, comma list.
- `POST /append/{topic}` append a frame body. Optional `?ttl=forever|ephemeral|time:<ms>|last:<n>`. Header `xs-meta: base64(JSON)`. Returns the frame JSON.
- `POST /append-batch` NDJSON lines `{topic,meta?,ttl?,hash?}`, at most 1024 frames, all-or-nothing.
- `GET /{id}` one frame by SCRU128 id (404 when absent).
- `DELETE /{id}` remove a frame (204). Refuse in append-only modes.
- `GET /last[/{topic}]` newest frame(s); `last=<n>` returns NDJSON.
- `POST /cas` store content, returns hash. `GET /cas/{hash}` fetch raw content.
- `POST /gc`, `POST /import`, `POST /eval` (Nushell), `GET /version`.

Topics match `[A-Za-z_][A-Za-z0-9_.-]*`, at most 255 bytes, no `..`, no trailing
dot. `xs.*` is runtime-owned (`xs.actor.*`, `xs.service.*`, `xs.action.*`,
`xs.module.*`, `xs.threshold`, `xs.pulse`, `xs.lagged`) and uses the lifecycle
vocabulary `create`, `active`, `term`, `fin.*`. A lagging follower receives
`xs.lagged` with `{skipped:N}` and resumes with `after=<last id>`.

## What `bagua-grep xs` reads

Frames as NDJSON (one object per line) or one pretty-printed JSON object, from
files or stdin. For each frame it reports the object under `bagua` or
`meta.bagua`, with the frame `id` and `topic`:

    {"id":"03A...","topic":"agent.turn","meta":{"bagua":{"v":1,"trigram":"li","bits":"101","code":5,"meaning":"evidenced-policy","act":"ground","byte":5}}}

    bagua-grep xs frames.ndjson --only invalid --format ndjson
    some-producer | bagua-grep xs

Non-JSON lines and frames without a `bagua` object are ignored in this mode.
