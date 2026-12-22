# ai-model-facade

**An LLM gateway supporting OpenAI and Anthropic compatible clients, most popular LLM backends, and translation between all supported protocols.**

A facade is a model name, such as `assistant`, that the gateway presents to clients.
Behind it is a list of real models, and each request goes to the first one in the list that's loaded, with the parameters you set.
Models, and even backends, can change without touching a client.

ai-model-facade is one compiled binary with a configuration file and an optional secrets file, and runs as a service or as a container from the published image.
It serves OpenAI's Chat Completions and Responses APIs and Anthropic's Messages API at the same time, and translates between them, so a client built for any of them works with any backend.
OpenAI, Claude, llama-swap, llama.cpp's llama-server, LM Studio, LocalAI, Ollama and Open WebUI are all supported.

The simplest config would map a single facade to a single backend model.
Fully configured, one gateway could present multiple facade models, each choosing from a mix of models from multiple backends.
An Open WebUI backend gives a facade Open WebUI's tools, such as web search, memory and tool servers, so a client with no tool support of its own can use them.

*Requires a model server to point it at. Runs on Linux, macOS and Windows, or in Docker.*

> [!NOTE]
> **Early releases (0.x).** Config keys may still change from one 0.x release to the next; [CHANGELOG.md](CHANGELOG.md) lists each change and what a config has to change.

## Use cases

**Swap models without touching clients.** On a server that loads models on demand, such as llama-swap or Ollama, fixed model names can cause the server to waste time juggling models in and out of memory when an already loaded model could easily handle many of the simpler requests. A facade names a list instead, and the first model on it that is already loaded wins. [Open WebUI's background tasks](#open-webui-task-model) run on whatever LLM is up, with thinking off; [a voice assistant](#voice-assistant-on-whichever-preset-is-loaded) always has a fast, non-thinking model, whether the coding set or the general set is loaded. Nothing is evicted unless nothing on the list is loaded, and the config decides what happens then.

**Evaluate models without re-pointing clients.** A facade wired into clients such as Cline, llama.vscode or Home Assistant can list every model under evaluation as its candidates: quants of one model, or entirely different generations and families. Requests are routed to whichever model is loaded, so trying the next model means loading it on the backend, with no change to any client or to the gateway's config. Each response carries an `X-Gateway-Target` header naming the model that answered, so each result can be attributed to the model that produced it.

**Claude and Responses clients on local models.** The gateway translates between all three chat APIs, Anthropic's Messages, OpenAI's Responses and Chat Completions, so clients such as Claude Code and Codex can reach any backend, including local models. A facade can also list a hosted provider after the local candidates, so it answers only when no local model is loaded.

**Consolidate endpoints.** Backends across servers, including hosted providers, are given a single endpoint, so a client is set up once to reach all of them.

**Keep keys and addresses out of clients.** Clients get one address and one gateway key. Backend keys live in the gateway's config and can be sent on behalf of the user. A `keyMap` setting allows backends to assign different keys to each client or group. A client's own key reaches a backend only where you turn passthrough on. In that respect it is a reverse proxy for LLM endpoints, limited to each API's chat, completion and model-list endpoints, and Claude's token count.

**Open WebUI's tools for any client.** An Open WebUI backend runs each request through Open WebUI's own chat, so the model gets its tools: web search, memory, your knowledge bases, and any connected tool server or MCP integration. The client needs no tool support, and gets back an ordinary response or stream.

The gateway doesn't retry, fail over or balance load: each request goes to exactly one model, and an error from it reaches the client.
It relays chat and completions only, so embeddings, images and audio go straight to the backend.

## Installation

The gateway is one executable that reads a YAML config file and an optional secrets file.
Each [release](https://github.com/MadReasonable/ai-model-facade/releases) publishes it as a Docker image for amd64 and arm64, and as an archive for Linux (amd64, arm64), macOS (amd64, arm64) and Windows (amd64).
Each archive holds the binary, `LICENSE`, this README, `CHANGELOG.md` and `config.example.yaml`.
Every install below ends with the gateway running `serve` on a config.

The `init` command is recommended for new installs.
It generates an admin key, prints the key, and writes the config.
The key signs you in to the [admin UI](#the-admin-ui) at `/amf/ui/`, which allows configuration of server settings, backends, and facades.
Manual editing is still possible, and documented in [Manual configuration](#manual-configuration).

```bash
ai-model-facade init config/config.yaml --secrets config/secrets.yaml
```

The admin UI saves its changes to the config's folder, so each install below gives the gateway write access to it.

### Docker

The image is a static binary on distroless, about 10 MB, published as `ghcr.io/madreasonable/ai-model-facade`.
It is tagged with each release's version, such as `0.4.0`, with its minor version, such as `0.4`, and with `latest`; `latest` and the minor tag move to each new release, and a version tag stays on its release.

#### Initial config

The image runs as uid 65532, so the config's folder belongs to that user:

```bash
mkdir ai-model-facade && sudo chown 65532 ai-model-facade
docker run --rm -v "$PWD/ai-model-facade:/config" ghcr.io/madreasonable/ai-model-facade:latest \
  init /config/config.yaml --secrets /config/secrets.yaml
```

#### Running it

Run it as a service in the same compose project as your backends, so `baseUrl` can use their service names:

```yaml
services:
  ai-model-facade:
    image: ghcr.io/madreasonable/ai-model-facade:0.4
    restart: unless-stopped
    volumes:
      - ./ai-model-facade:/config
    command: ["serve", "/config/config.yaml", "--secrets", "/config/secrets.yaml"]
    # ports:
    #   - "8088:8088"
```

The folder is mounted, rather than each file, and writable, since a save writes each file anew beside the old one, renames it into place, and keeps its backups in `backups/` there.
Inside a container, `server.listen` is `0.0.0.0:8088`, as `init` writes it, since `127.0.0.1` there accepts connections only from the container itself.
Other containers on the compose network reach the gateway by its service name, so publish the port only for clients outside that network.

The image has a health check: every 30 seconds it runs `ai-model-facade health /config/config.yaml`, which calls `/health` on the address in `server.listen`, so `docker ps` shows the container as `healthy` and compose's `depends_on: condition: service_healthy` works.
If you mount the config somewhere other than `/config/config.yaml`, override the command and the health check to the same path.

To reload the config without a restart, see [Reloading the config](#reloading-the-config):

```bash
docker compose kill -s SIGHUP ai-model-facade
```

To run `check` against the backends, run it on their network:

```bash
docker run --rm --network <backend network> \
  -v "$PWD/ai-model-facade:/config" \
  ghcr.io/madreasonable/ai-model-facade:0.4 check /config/config.yaml --secrets /config/secrets.yaml
```

### Linux

Download the archive for your architecture and `checksums.txt`, check the archive against it, and install the binary:

```bash
VERSION=v0.4.4
ARCH=amd64   # or arm64
curl -LO https://github.com/MadReasonable/ai-model-facade/releases/download/$VERSION/ai-model-facade_${VERSION}_linux_${ARCH}.tar.gz
curl -LO https://github.com/MadReasonable/ai-model-facade/releases/download/$VERSION/checksums.txt
sha256sum --ignore-missing -c checksums.txt
tar -xzf ai-model-facade_${VERSION}_linux_${ARCH}.tar.gz
sudo install ai-model-facade_${VERSION}_linux_${ARCH}/ai-model-facade /usr/local/bin/
```

#### Initial config

The gateway runs as a system user of its own, which owns the config's folder:

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin ai-model-facade
sudo install -d -m 700 -o ai-model-facade /etc/ai-model-facade
sudo -u ai-model-facade /usr/local/bin/ai-model-facade init /etc/ai-model-facade/config.yaml --secrets /etc/ai-model-facade/secrets.yaml
```

#### Running it

To run it as a systemd service, save this unit as `/etc/systemd/system/ai-model-facade.service`:

```ini
[Unit]
Description=ai-model-facade LLM gateway
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=/usr/local/bin/ai-model-facade serve /etc/ai-model-facade/config.yaml --secrets /etc/ai-model-facade/secrets.yaml
ExecReload=/bin/kill -HUP $MAINPID
User=ai-model-facade
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

The gateway logs to the journal.
`ExecReload` makes `systemctl reload ai-model-facade` reload the config without a restart; see [Reloading the config](#reloading-the-config).

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now ai-model-facade
journalctl -u ai-model-facade -f
```

### macOS

Download the archive for your Mac, `arm64` for Apple silicon or `amd64` for Intel, check it, and install the binary:

```bash
VERSION=v0.4.4
ARCH=arm64   # or amd64
curl -LO https://github.com/MadReasonable/ai-model-facade/releases/download/$VERSION/ai-model-facade_${VERSION}_darwin_${ARCH}.tar.gz
curl -LO https://github.com/MadReasonable/ai-model-facade/releases/download/$VERSION/checksums.txt
grep _darwin_${ARCH}.tar.gz checksums.txt | shasum -a 256 -c
tar -xzf ai-model-facade_${VERSION}_darwin_${ARCH}.tar.gz
sudo mkdir -p /usr/local/bin
sudo cp ai-model-facade_${VERSION}_darwin_${ARCH}/ai-model-facade /usr/local/bin/
```

The binary isn't signed by an Apple developer ID.
macOS refuses to run an unsigned file that a browser downloaded, because the browser marks it as quarantined; `curl` doesn't, so the commands above need nothing more.
For an archive downloaded with a browser, remove the mark: `xattr -d com.apple.quarantine ai-model-facade`.

#### Initial config

The gateway runs as `nobody`, which owns the config's folder:

```bash
sudo mkdir -p /usr/local/etc/ai-model-facade
sudo chown nobody /usr/local/etc/ai-model-facade && sudo chmod 700 /usr/local/etc/ai-model-facade
sudo -u nobody /usr/local/bin/ai-model-facade init /usr/local/etc/ai-model-facade/config.yaml --secrets /usr/local/etc/ai-model-facade/secrets.yaml
```

#### Running it

To run it as a launchd service, save this as `/Library/LaunchDaemons/com.github.madreasonable.ai-model-facade.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.github.madreasonable.ai-model-facade</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/bin/ai-model-facade</string>
    <string>serve</string>
    <string>/usr/local/etc/ai-model-facade/config.yaml</string>
    <string>--secrets</string>
    <string>/usr/local/etc/ai-model-facade/secrets.yaml</string>
  </array>
  <key>UserName</key>
  <string>nobody</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardErrorPath</key>
  <string>/Library/Logs/ai-model-facade.log</string>
</dict>
</plist>
```

The gateway logs to `/Library/Logs/ai-model-facade.log`, and `KeepAlive` restarts it if it exits.

```bash
sudo touch /Library/Logs/ai-model-facade.log && sudo chown nobody /Library/Logs/ai-model-facade.log
sudo launchctl bootstrap system /Library/LaunchDaemons/com.github.madreasonable.ai-model-facade.plist
```

To reload the config without a restart, see [Reloading the config](#reloading-the-config):

```bash
sudo launchctl kill HUP system/com.github.madreasonable.ai-model-facade
```

### Windows

Unzip `ai-model-facade_v0.4.4_windows_amd64.zip`.

#### Initial config

From a console in the unzipped folder:

```
mkdir config
ai-model-facade.exe init config\config.yaml --secrets config\secrets.yaml
```

#### Running it

```
ai-model-facade.exe serve config\config.yaml --secrets config\secrets.yaml
```

Windows runs a program as a service only if it is written for Windows' service manager, which the gateway isn't, so a service needs a wrapper that runs it and stops it.
Two open-source wrappers, each with its own documentation:

- [Shawl](https://github.com/mtkennerly/shawl) is a single small executable that does only that. Its release binaries aren't code-signed.
- [Servy](https://github.com/aelassas/servy) adds a GUI, health checks and alerts, and its releases are code-signed.

Whichever you use, it needs these settings for the gateway:

- The command, with full paths: `ai-model-facade.exe serve C:\path\to\config\config.yaml --secrets C:\path\to\config\secrets.yaml`. A service starts in `C:\Windows\System32`, so a relative path would be looked up there.
- A stop that sends Ctrl+C, which both send. The gateway then stops accepting requests and gives those in flight up to 10 seconds to finish, so the wrapper's stop timeout should be longer than that; Shawl's default is 3 seconds (`--stop-timeout`, in milliseconds).
- A restricted account, such as Network Service, instead of the default Local System, with write access to the config's folder, so the admin UI can save.

Windows has no `SIGHUP`, so there the config is reloaded in place through [`POST /amf/reload`](#reloading-the-config), or the admin UI's **Reload**.

### From source

Building needs Go 1.26 or newer:

```bash
go install github.com/MadReasonable/ai-model-facade/cmd/ai-model-facade@latest
```

Or, from a clone:

```bash
git clone https://github.com/MadReasonable/ai-model-facade.git
cd ai-model-facade
go build -o ai-model-facade ./cmd/ai-model-facade
docker build -t ai-model-facade .
```

`ai-model-facade version` and the startup log report the version Go reads from the module or the git checkout: the tag on a tagged commit, otherwise a pseudo-version such as `v0.1.3-0.20261025182945-7cbab4d5a404`, with `+dirty` if there are uncommitted changes.
`docker build --build-arg VERSION=...` sets it instead, and a build outside a git checkout without it reports `dev`.

## Manual configuration

This walkthrough writes a config by hand, instead of with [`init`](#installation), and connects the gateway to one llama-swap instance, so you need one running.
Every other backend differs only in its `backends` entry; see [Backends](#backends).

Save this as `config.yaml`, with your llama-swap address and your own model IDs:

```yaml
server:
  listen: 127.0.0.1:8088

logging:
  logSelection: true

backends:
  llamaSwap:
    type: llamaSwap
    baseUrl: http://localhost:8080

models:
  quick:
    backend: llamaSwap
    params: { max_tokens: 1000 }
    candidates:
      - model: qwen3.8-flash-next:iq3_s
      - model: qwen3.8-27b:*
        params: { chat_template_kwargs: { enable_thinking: false } }
      - model: qwen2.5-coder-3b:q8_0
        loadIfNone: true
```

- `server.listen` is where clients connect. `127.0.0.1` accepts connections from this machine only.
- `logging.logSelection` logs one line per request, saying which model answered and why.
- `backends` names each server the gateway forwards to. This one is called `llamaSwap`, and its `type` says how to talk to it.
- `models` defines the facades, here one called `quick`, which is the name a client asks for.
- `candidates` are the real models behind `quick`, in order of preference. The first one that llama-swap has loaded wins; `qwen3.8-27b:*` is a pattern that matches whichever quant of that model is loaded; and `loadIfNone` makes the small coder model the one to load if none of them is. [Choosing a model](#choosing-a-model) has the full rule.
- `params` are patched into each request: the facade's into every request, and a candidate's only when it wins. Here every request gets a 1000-token limit, and the 27B model also gets thinking turned off. [Params](#params) explains how a patch combines with what the client sent.

`check` loads the config, asks llama-swap which models it has, and prints what each candidate would send:

```bash
ai-model-facade check config.yaml
```

```
quick
  backend: llamaSwap
  1. qwen3.8-flash-next:iq3_s
     params: {"max_tokens":1000}
  2. qwen3.8-27b:*
     base models: qwen3.8-27b:q6_k
     aliases: none
     params: {"max_tokens":1000,"chat_template_kwargs":{"enable_thinking":false}}
  3. qwen2.5-coder-3b:q8_0 (loadIfNone)
     params: {"max_tokens":1000}
```

A pattern lists the models it matches now.
A model ID that llama-swap doesn't list is an error here, with the IDs it does list that differ only by tag.
Then start the gateway:

```bash
ai-model-facade serve config.yaml
```

An OpenAI client uses `http://localhost:8088/v1` as its base URL and `quick` as its model:

```bash
curl -i http://localhost:8088/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "quick", "messages": [{"role": "user", "content": "Reply with exactly one word: hello"}]}'
```

```
HTTP/1.1 200 OK
Content-Type: application/json
X-Gateway-Target: qwen3.8-27b:q6_k

{"choices":[{"finish_reason":"stop","index":0,"message":{"role":"assistant","content":"hello"}}], ...}
```

A client built for Claude uses `http://localhost:8088/anthropic` as its base URL, and the same facade:

```bash
curl -i http://localhost:8088/anthropic/v1/messages \
  -H "Content-Type: application/json" \
  -d '{"model": "quick", "max_tokens": 100, "messages": [{"role": "user", "content": "Reply with exactly one word: hello"}]}'
```

```
HTTP/1.1 200 OK
Content-Type: application/json
X-Gateway-Target: qwen3.8-27b:q6_k

{"content":[{"text":"hello","type":"text"}],"model":"qwen3.8-27b:q6_k","role":"assistant","stop_reason":"end_turn", ...}
```

`X-Gateway-Target` names the model that answered.
The log has one line for each request, with every candidate checked, the winner, and why it won:

```
level=INFO msg=selection model=quick checked="[qwen3.8-flash-next:iq3_s: not loaded qwen3.8-27b:*: loaded as qwen3.8-27b:q6_k]" winner=qwen3.8-27b:q6_k reason=loaded status=200 durationMs=3 path=/v1/chat/completions
level=INFO msg=selection model=quick checked="[qwen3.8-flash-next:iq3_s: not loaded qwen3.8-27b:*: loaded as qwen3.8-27b:q6_k]" winner=qwen3.8-27b:q6_k reason=loaded status=200 durationMs=2 path=/anthropic/v1/messages
```

The first candidate wasn't loaded, so the pattern won with the quant llama-swap had loaded, and nothing was loaded for the request.
`durationMs` is the time from the request's arrival to the end of its response, a stream's included, in whole milliseconds.
`path` is the request's URL path, so the API a client used shows, wherever a base path puts it.
The second line's request was translated from Messages to Chat Completions, since the gateway reaches llama-swap through Chat Completions; see [Client APIs](#client-apis).

`config.example.yaml` is a fuller starting point, with two facades for Open WebUI's background tasks and a voice assistant, and a commented-out entry for each other backend.

## How it works

Handling a request has two parts: choosing the model, then rewriting the request for it.
The sections after those cover the client APIs, who may call, and Open WebUI, which works differently from every other backend.

### Facades and candidates

Each facade has an ordered list of candidates, and each candidate is a model on a backend.
A candidate's `model` is one of three things.

- **An exact model ID.** If the backend doesn't list it, the gateway warns at startup and `check` reports an error, either way suggesting IDs that differ only by tag.
- **A pattern** such as `qwen3.8-27b:*`, using `*`, `?` or `[...]`. It matches ready (or starting) models, and the matched ID is forwarded. If several match, the first in sorted order wins. Quote a pattern that starts with `*`, because a leading `*` is YAML alias syntax.
- **An alias**, a variant of a base model that the backend serves under its own ID: a llama-swap preset such as `qwen3.6-35b:Slacker`, a llama-server or LocalAI alias, or, through Open WebUI, a workspace model or a llama-swap preset whose base model Open WebUI also lists. It is ready (or starting) whenever its base model is, and is forwarded under its own ID so the backend applies the variant's settings. A pattern matches base models before aliases, so a pattern that matches both resolves to one well-defined model: `qwen3.8-27b:*` picks the quant, not its `:Dreamer` preset. A pattern can also pick a preset across model families: if each family defines an `:Assistant` preset, `"*:Assistant"` matches whichever one is loaded.

A llama-swap preset can set params of its own, and llama-swap applies them after the gateway's.
Each top-level key the preset sets replaces the gateway's value entirely, even an object such as `chat_template_kwargs`; every other key keeps the gateway's value.
The gateway logs an INFO line at startup for each alias candidate that has params, and `check` notes it.
That includes a llama-swap preset that Open WebUI lists without its base model: with no base to group it under, it is an ordinary model there, but llama-swap still applies its params.
A llama-server or LocalAI alias is only another name for its model, with no params of its own, so it gets no such note.

A candidate with `loadIfNone: true` is used like any other candidate when it is ready or starting, and is also the fallback when nothing else is.
It can sit anywhere in the list: its position sets its priority among ready and starting candidates, while the fallback happens only after the entire list has been checked.

Each candidate may name its own `backend`, so one facade can span several backends; the list is still walked in order as one list.

### Choosing a model

The gateway reads each backend's state, walks the facade's list up to three times, and stops at the first match:

1. **Ready.** The first candidate that is loaded wins.
2. **Starting.** If nothing is ready, the first candidate that is still loading wins, and the request waits for that load to finish. This avoids an extra swap: asked for a second model during a load, llama-swap finishes the first load, serves its requests, and only then unloads it to load the second.
3. **Fallback.** If nothing is ready or starting, the first `loadIfNone` candidate wins, and the backend loads it.

A model that is stopping or stopped never counts.
If nothing matches, the request gets `503`; Open WebUI, for example, then skips the task.
There is no failover: a request is never retried against another model.

Some backends can't take every request while they load a model, so the gateway holds back what would fail or interrupt the load:

- Single-model llama-server answers every request with an error while it starts, and so does LM Studio while it unpacks its engines after starting, so such a backend is skipped until it has finished.
- LM Studio aborts a load to start another, so while it loads a model for one request, the gateway asks it for no other model.
- LocalAI with a limit on loaded models evicts a load under way for a request for any model that isn't loaded, so while it loads a model for one request, the gateway asks it for nothing; see [LocalAI](#localai).

#### Where state comes from

Each backend reports which models are loaded in its own way, and that decides how exact the three steps can be:

| Backend | What it reports | What that means for selection |
|---|---|---|
| llama-swap | `ready`, `starting` and `stopping` for each running model | All three steps apply exactly. |
| llama-server, router mode | `loaded` and `loading` for each model, and nothing for one being unloaded | A model being unloaded reads as loaded until it is gone. |
| llama-server, single-model mode | Its one model, once the server has finished starting | The model is loaded unless it is sleeping. |
| LM Studio | The models it has loaded, including one still loading, and none as loading | A model counts as loaded from the moment its load begins. |
| LocalAI, Ollama | A model only once it has finished loading | A load shows as starting only through the gateway's own requests, below. |
| OpenAI's API, Anthropic's Claude API | Every model they serve | Every listed model counts as loaded while the API answers, since a hosted model needs no load. |
| Open WebUI | What its connections report, which varies by connection | See [Loaded state through Open WebUI](#loaded-state-through-open-webui). A model whose state it can't report is unknown, which counts as not loaded, so only `loadIfNone` can pick it; the log says `state unknown`. |

On top of what a backend reports, a model counts as starting while a request the gateway forwarded to it is waiting for the model: until the response headers arrive, or for Open WebUI, until the reply's first output appears.
This covers a backend that lists a model only once loaded, and a cached state (`stateCacheSeconds`) that predates the load, so a second request waits for that load instead of starting another.
A request for an alias counts for its base model, since loading the alias loads the base.
What the backend reports as ready or starting is kept; only a model it doesn't list, or can't report, is marked starting this way.
A load started by a client that goes straight to the backend isn't visible this way.

#### Candidates on several backends

Each backend's state is read once per request, concurrently.
A loaded candidate is chosen as soon as its own backend and the backends of every candidate before it have answered, so a slow backend whose candidates all come later doesn't delay the request.
Choosing a starting or `loadIfNone` candidate waits for every backend, because a loaded candidate anywhere in the list comes first.
If one backend's state can't be read, its candidates count as not loaded (logged as `state unavailable`) and the others still serve; only when none can be read does the request fail with `502`.
Wherever a candidate's backend isn't the facade's own, the log, `check` and `current` name it, e.g. `qwen3:1.7b on ollama: loaded`.

#### Seeing the choice before a request

`GET /amf/models` runs the three steps for each facade without sending a request, so it never triggers a load.
Its entry for `quick` from [Manual configuration](#manual-configuration):

```json
{"id":"quick",
 "current":{"model":"qwen3.8-27b:q6_k","reason":"loaded"},
 "candidates":[
  {"model":"qwen3.8-flash-next:iq3_s","backend":"llamaSwap","state":"not loaded"},
  {"model":"qwen3.8-27b:*","backend":"llamaSwap","state":"loaded","match":"qwen3.8-27b:q6_k","winner":true},
  {"model":"qwen2.5-coder-3b:q8_0","backend":"llamaSwap","loadIfNone":true,"state":"not loaded"}]}
```

`current` is where a request made now would go:

- `reason` is `loaded`, `starting` or `loadIfNone`, matching the step that would pick `model`.
- When no request would succeed, `model` is absent and `reason` is `no candidate loaded`, or `no backend this client may use` if the caller may use none of the candidates' backends.
- `aliasOf` is present when `model` is an alias, and `backend` when the model is on another backend than the facade's own.
- If no backend's state can be read, `current` is left out.

A candidate's `state` is `loaded`, `starting` or `not loaded`, or one of these:

- `unknown`: its backend doesn't report this model's state, which selects like not loaded.
- `unavailable`: its backend's state couldn't be read.
- `busy`: its backend is loading a model and serves nothing until it has.
- `blocked`: its backend has a request pending for another model, which a request for this one would abort.

`match` is the model a pattern resolved to, `aliasOf` is present when that model is an alias, and `winner` marks the candidate a request made now would go to.
Both `current` and the candidates are for the caller that asks: a candidate on a backend the caller may not use is left out; see [Access](#access).
It is a snapshot, so the next request can be routed differently if what is loaded changes.
The client APIs' own model lists can carry `current` too, with [`addCurrent`](#api).

`?follow` streams the list as server-sent events instead, for a client that watches what each facade routes to, such as the [admin UI](#the-admin-ui):

```bash
curl -N -H "Authorization: Bearer $KEY" "http://127.0.0.1:8088/amf/models?follow"
```

The first event is the list as `GET` gives it, and each later one the list again after it changed.
A change the gateway makes itself is sent at once: a request it sends starting a load, that load ending, a reload or an apply.
A backend tells the gateway nothing of a load another client starts there, so the gateway reads every backend's state every 15 seconds to find one, once for all the streams open, and only while one is.
A busy gateway checks at most once a second for its own changes, however many requests it sends.
Keep-alives come every 30 seconds with nothing to send, and a stream ends with an `event: end` that gives the reason, once a reload leaves the gateway no longer accepting the caller's key, or when the gateway shuts down.

### Params

Every `params` value is applied to the request body as a JSON Merge Patch ([RFC 7386](https://www.rfc-editor.org/rfc/rfc7386)):

- Objects merge key by key, so `chat_template_kwargs: { enable_thinking: false }` keeps any other kwargs the client sent.
- Scalars and arrays replace the client's value.
- `null` deletes a key, e.g. `think: null`.

The steps run in this order, with later ones overriding earlier ones:

```
client body → translation, if the backend takes another API → facade params → winning candidate params → model set to the concrete ID
```

Gateway params override the client: they are patches, not defaults.
The rest of the request passes through byte for byte, including messages, tools, `response_format` and vendor fields, in their original order.
A translated request is the exception: it is rebuilt in the backend's API, and params patch it in that API's spelling; see [Client APIs](#client-apis).

A setting can be spelled differently in each API, so `params`, at both levels, can hold a block per protocol, plus `all` for what applies whatever the protocol:

```yaml
params:
  all:
    max_tokens: 1000
  openAiChat:
    reasoning_effort: low
  anthropicMessages:
    output_config: { effort: low }
```

The patches apply in this order: the facade's `all`, its block for the protocol, the candidate's `all`, its block.
The protocol is the one the backend receives, after any translation.
Each block takes what `params` takes, a map or a list of maps.
A `params` with neither `all` nor a protocol name among its keys is treated as `all`, and one that mixes them with other keys is a startup error.
The block names are `openAiChat` (Chat Completions), `openAiCompletions` (legacy completions), `openAiResponses` (OpenAI's Responses API) and `anthropicMessages` (Messages).

Without blocks, the same params apply to every protocol.
That includes every protocol a candidate's backend supports, at the facade and the candidate alike: an `openAi` candidate supports Chat Completions, legacy completions and Responses, so an unblocked key spelled for Chat Completions reaches its Responses requests too, where OpenAI refuses `max_tokens` and `reasoning_effort` (verified 2026-11-12).
A key in a protocol's block reaches only that protocol, and `null` in a candidate's block removes a facade's unblocked key for that protocol alone.
Some params only mean something for chat: `chat_template_kwargs` has no effect on `/v1/completions`, which applies no chat template.

A block can also be a list of maps, applied in order.
Use the list form to combine YAML anchors, because YAML's `<<:` merge is shallow and would overwrite nested objects like `chat_template_kwargs`.
An anchor holds one protocol's spelling, so a setting spelled differently in each API needs an anchor per protocol:

```yaml
vars:
  lowEffortChat: &lowEffortChat
    chat_template_kwargs: { enable_thinking: true, reasoning_effort: low }

# ...in a facade or candidate:
params:
  openAiChat:
    - *lowEffortChat
    - thinking_budget_tokens: 2048
```

The list goes inside a block: a list in place of the blocks is a `params` without blocks, applied to every protocol as it is.

### Client APIs

The gateway serves two families of client APIs, each under a base path of its own, because both have a `/v1/models`, with different shapes:

- **OpenAI's**, under `/openai`: Chat Completions at `/v1/chat/completions`, Responses at `/v1/responses`, and legacy completions at `/v1/completions`. Most clients and servers speak Chat Completions, and every backend except the Claude API serves it; the gateway sends Responses requests as they are only to `openAi`, and translates them for the others.
- **Anthropic's**, under `/anthropic`: Messages at `/v1/messages`, and its token count. Clients built for Claude speak it, and only the Claude API serves it.

These four protocols, Chat Completions, legacy completions, Responses and Messages, with each API's model list and the Messages token count, are everything the gateway serves, and not every part of them is supported:

- **Other APIs.** OpenAI's other APIs, such as embeddings, images, audio, Realtime, Batch, Files, Conversations and Moderations, and Anthropic's, such as Message Batches and Files, are unsupported.
- **Kept responses.** `GET` and `DELETE /v1/responses/{id}` and its `input_items` are unsupported, and so is background mode. A `previous_response_id` the gateway never kept, or has evicted, is refused with `400`.
- **Legacy completions** have no translation, so a candidate on the Claude API or Open WebUI, or one sent as Responses, is skipped for them.
- **Toward the Claude API**, a request is refused with `400` for `n` above 1, `logprobs`, audio, a `json_object` `response_format`, a custom tool, a tool only OpenAI's servers run, such as file search or image generation, or an MCP tool whose `require_approval` isn't `never`.
- **Toward a Chat Completions backend**, a request is refused with `400` for code execution, remote MCP, `container`, any other tool only Claude's or OpenAI's servers run apart from web search, or a document, image or file by file ID. Web search becomes `web_search_options`, which only search models act on; local servers ignore it.
- **Toward OpenAI's Responses**, through `useProtocol`, a request is refused with `400` for stop sequences, `n` above 1, audio, or a tool only Claude's servers run, such as web fetch or memory.
- **From Responses toward any other backend**, a request is refused with `400` for `background`, `conversation`, a stored `prompt`, an `item_reference`, or an image or file by file ID.
- **Client tools.** Computer use and text editors before `text_editor_20250728` are refused toward the other vendor. A client function named like the tool that stands for the client's `shell` or `apply_patch`, and a namespaced function whose joined name is another tool's, are refused wherever the request is translated, since their calls couldn't be told apart.
- **Open WebUI** runs only its own tools, so a client's own tools don't work through it, and neither do the tools it runs in a browser: direct tool servers, asking the user a question mid-answer, and the code interpreter on its default Pyodide engine.
- **Thinking.** A Chat Completions client can't send Claude's thinking back, so in a tool loop Claude continues without its earlier reasoning.
- **Dropped fields.** A field with no counterpart, where the request means the same without it, is dropped rather than refused, and named in `X-Gateway-Dropped`.

The root serves the OpenAI API too, so `http://<gateway>:8088/v1` is an OpenAI client's base URL; [`api.default`](#api) can give the root to Anthropic's instead.
A client built for Claude uses `http://<gateway>:8088/anthropic`, with the gateway's key in `x-api-key` or `Authorization`.
A facade's `protocols` list can narrow which APIs reach it; a request in a protocol it leaves out gets `404`.
Each API's model list holds every facade that serves it, in that API's format.

A request in the API its backend serves is forwarded as it came, apart from params and the model.
A request for a backend that serves another API is translated, and the reply, streamed or not, is translated back, so every facade works from every API.
A backend that serves several APIs is sent the client's own, else Chat Completions, unless the candidate names the API with [`useProtocol`](#chat-completions-and-messages-through-responses).
Legacy completions are the exception: neither the Claude API nor Open WebUI serves them, and there is no translation for them, so a candidate on either, or one sent as Responses, is skipped for a legacy completion.

Of a client's request headers, only Anthropic's `anthropic-version` and `anthropic-beta` reach a backend, and only an `anthropic` one.

#### Messages on a Chat Completions backend

A Messages request that selects a candidate on any backend but the Claude API is translated to Chat Completions:

- `system`, tools, tool calls and results, images, inline PDFs and text documents translate both ways.
- `max_tokens`, `stop_sequences`, `tool_choice`, `output_config.effort` (as `reasoning_effort`), `output_config.format` (as a `json_schema` `response_format`) and `metadata.user_id` (as `user`) translate to their Chat Completions counterparts, and other unknown keys, such as `top_k`, pass on unchanged.
- `thinking`, `cache_control`, `service_tier`, `context_management` and thinking blocks in the history are dropped, since a Chat Completions model has no use for them.
- A model's reasoning comes back as a thinking block whose signature is the fixed marker `amf-unsigned`. Only Anthropic can sign one, so if that history later reaches the Claude API, the gateway removes the marked blocks first, and a conversation can move from a local model to Claude.
- A failed tool call says so in its result's text, since a tool message has no error flag.

A request that needs what only the Claude API provides is refused with `400`: a tool that only Claude's servers run, other than web search (see [Tools](#tools)), `mcp_servers`, `container`, or a document or image by file ID.

Open WebUI is one of these backends, so a Messages client gets its server-side tools through a facade on `openWebUi`.
It sees the final answer rather than those tool calls, as a Chat Completions client does.
A client's own tools don't work through Open WebUI, which runs the tool loop itself and answers that it has no such tool, so a coding client such as Claude Code needs a facade with no `openWebUi` candidate.

#### Chat Completions on the Claude API

A Chat Completions request that selects a candidate on an `anthropic` backend is translated to Messages, keeping what a Chat Completions client relies on:

- System and developer messages become the Messages system prompt, wherever they stand in the conversation.
- Tools, tool calls and tool results, images by URL or base64 data URL, and inline PDF files translate both ways.
- `max_completion_tokens` or `max_tokens` becomes `max_tokens`; a request without either gets the model's output limit, since the Claude API requires one.
- `stop`, `tool_choice`, `parallel_tool_calls`, `reasoning_effort` (as `output_config.effort`), a `json_schema` `response_format` and `user` translate to their Messages counterparts; `temperature`, `top_p` and `top_k` pass on as they are.
- Thinking comes back as `reasoning_content`, as llama-server reports it; cache reads count into `prompt_tokens` and again as `cached_tokens`.
- An API error keeps its status and `Retry-After`, with its message in OpenAI's error shape.

Fields that only tune sampling or configure OpenAI's own services, such as `seed`, `presence_penalty`, `frequency_penalty`, `logit_bias`, `store` and `service_tier`, are dropped, since the Claude API refuses fields it doesn't know.
A request that asks for what the Claude API can't give is refused with `400` before it is sent: `n` above 1, `logprobs`, audio, a `json_object` `response_format`, or a custom tool.
`web_search_options` becomes Claude's web search, as [Tools](#tools) describes.

A Chat Completions client can't send thinking back, since Chat Completions has no place for the signature it needs, so in a tool loop Claude continues without its earlier reasoning.

#### Responses on other backends

A Responses request that selects a candidate on any backend but `openAi` is translated: to Messages on the Claude API, and to Chat Completions everywhere else.

- `instructions`, and system and developer messages wherever they stand, become the system prompt.
- Messages, function calls and their outputs, images by URL or base64 data URL, and inline files translate both ways; the Claude API takes a file only as a PDF.
- `max_output_tokens`, `reasoning.effort`, `text.format`, `tool_choice`, `parallel_tool_calls` and `user` translate to their counterparts, and other unknown keys, such as `top_k`, pass on unchanged.
- Usage comes back in Responses' terms, with cache reads within `input_tokens`, and a reply cut off at its token limit comes back `incomplete`.

Reasoning comes back as a reasoning item.
A local model's reasoning is its `reasoning_text` content.
Claude's thinking is its summary, since the thinking Claude returns is a summary of its own; recent Claude models, such as Claude Haiku 5.5, return no thinking text unless asked, so a request with `reasoning.summary` set asks Claude for it, as `thinking.display: summarized`.
Claude accepts its thinking back only with the signature it was made with, so the item's `encrypted_content` carries the signed thinking block, and a client that sends the item back, as Responses clients do in a tool loop, gives Claude its own thinking.
Any other reasoning item a request carries is dropped, since only the backend that made it can read it.

Fields that only tune OpenAI's own services or what it returns beyond the response, such as `include`, `metadata`, `service_tier` and `prompt_cache_key`, are dropped.
A request that needs OpenAI's servers is refused with `400`: a tool the backend has no counterpart for, such as file search (see [Tools](#tools)), `background`, `conversation`, a stored `prompt`, an `item_reference`, or an image or file by file ID.

#### Conversations

A Responses client can send only its new input and name the response it follows in `previous_response_id`, so the service supplies the rest of the conversation.
No backend but OpenAI's is sent Responses requests: the gateway reaches the others through Chat Completions or Messages, which carry no conversation of their own, and the next turn may select another candidate than the last, so the gateway keeps them itself.

Each response the gateway serves is kept, unless the request sets `store: false`: the input the client sent and the response's output.
A request that names one is sent the conversation up to it in its `input`, without `previous_response_id`, to whichever candidate wins.
A conversation started on a local model therefore continues on OpenAI's API or the Claude API when the local model is unloaded, and back.
A response that was never kept, or has been evicted, is refused with `400`, as OpenAI refuses an unknown one.
A response served to a key in `server.apiKeys` belongs to that key: any other caller that names it, or a later turn of its conversation, gets the same `400`, so it can't read the conversation or learn that it exists.
A response served to a caller the gateway can't tell apart from others, an unlisted key or no key, can be continued by anyone.
A response belongs to the key's name, not to the key, so rotating a key keeps its conversations; giving an existing name to a different key, on a reload, gives that key the name's conversations too.
The request's `store` is passed on unchanged, so OpenAI keeps its own copy if the client asked it to.

Conversations live in memory: a reload keeps them, and a restart loses them.
[`server.responses`](#server) limits their total size and how long one is kept after its last turn, and evicts a conversation with every turn in it, the least recently used first.

A candidate on an `openAi` backend can leave its conversations to OpenAI instead, with `responsesHistory: service`.
The gateway then keeps only which backend served each turn, and a request for the same backend is passed its `previous_response_id`, so the conversation isn't sent again.
When another candidate continues such a conversation, the gateway reads it from the service first; that read fails if the service is down, and an outage is when another candidate is most likely to take over.

Reasoning items in a conversation that reaches another backend than the one that made them are dropped, and reported in [`X-Gateway-Dropped`](#dropped-fields).
The gateway serves no endpoint to read back or delete a kept response, `GET` and `DELETE /v1/responses/{id}` and its `input_items`, and no background mode.

#### Chat Completions and Messages through Responses

A candidate on an `openAi` backend can be sent Responses instead of Chat Completions, with `useProtocol: openAiResponses`.
OpenAI serves some models, such as its codex models, only through Responses, and Responses carries a reasoning model's reasoning from one turn to the next, which Chat Completions doesn't.
A Chat Completions or Messages request for such a candidate is translated to Responses, and the reply, streamed or not, translated back.

- Each Chat Completions message becomes an input item in its place, system and developer messages included; Messages' `system` becomes `instructions`.
- Messages' `metadata.user_id` becomes `safety_identifier`, as its SHA-256 when it is longer than the 128 characters OpenAI takes.
- Tool calls and their results, images by URL or base64, inline files and, from Messages, text documents translate both ways.
- `max_tokens` or `max_completion_tokens`, `reasoning_effort` or `output_config.effort`, `response_format` or `output_config.format`, `verbosity`, `tool_choice` and `parallel_tool_calls` translate to their Responses counterparts, and other unknown keys pass on unchanged.
- From Chat Completions, `logprobs` and `top_logprobs` translate, and the log probabilities come back in Chat Completions' shape, streamed or not.
- From Chat Completions, `web_search_options` becomes Responses' `web_search` tool, with the same settings, and its citations come back as the message's `annotations`.
- From Chat Completions, custom tools, their calls and outputs, and a `tool_choice` naming one or listing `allowed_tools`, translate both ways.
- Tools are sent not strict unless the client says otherwise, since Responses makes a tool strict by default, which needs every property required, and neither of the other APIs does.
- The request isn't kept at OpenAI, unless a Chat Completions client set `store`, since both clients send their conversation every turn.

A Chat Completions client gets a model's reasoning as `reasoning_content` when OpenAI returns a summary of it, which a facade's params can ask for with `reasoning.summary`.
A Messages client with thinking on is sent the summary as thinking blocks, and the block's signature carries OpenAI's encrypted reasoning, so a client that sends the block back, as Claude's clients do in a tool loop, gives OpenAI its own reasoning.
Before a Claude candidate sees that history, the gateway removes those blocks, as it removes `amf-unsigned` ones, and the Messages request to OpenAI leaves out Claude's own thinking blocks, which only Anthropic can read.

Fields with no Responses counterpart that only tune sampling or Claude are dropped: `seed`, `presence_penalty`, `frequency_penalty` and `logit_bias`, and `top_k`, `cache_control` and a thinking budget.
Thinking can't be turned off through Responses, where a reasoning model always reasons, so `thinking: {type: disabled}` is dropped too.
A request that asks for what Responses can't give is refused with `400`: stop sequences, `n` above 1, audio, or a tool Responses has no counterpart for (see [Tools](#tools)).

#### Tools

A tool crosses to another API in one of three ways, decided by who runs it: the client, the vendor's servers, or the client following a schema the vendor defines.

**Functions.**
A tool the client defines with its own schema, a function in OpenAI's APIs or a tool with an `input_schema` in Messages, reaches every backend as that backend's function tool, and its calls and results translate both ways, streamed or not.
OpenAI's custom tools, which take free text instead of JSON, cross between Chat Completions and Responses only, and are refused toward the Claude API, which has no counterpart.
A Responses `namespace` tool groups the client's own functions under one name, as Codex groups its sub-agent functions.
Toward Claude and Chat Completions, which have no namespaces, each function it holds becomes a function named the namespace's name and its own joined by `__`, such as `multi_agent_v1__close_agent`, and a call of it comes back with its `namespace` and its own name.

**Server tools.**
Web search, code execution and remote MCP run on the vendor's servers, so each reaches a backend only where its API has a counterpart:

| Tool | Claude API | OpenAI Responses | Chat Completions backend |
|---|---|---|---|
| Web search | `web_search_20250305` | `web_search` | `web_search_options` |
| Code execution | `code_execution_20260120` | `code_interpreter` | refused |
| Remote MCP | `mcp_servers` and `mcp_toolset` | `mcp` | refused |

A setting both sides have crosses, such as a search's location and allowed domains, and one with no counterpart, such as Claude's `max_uses` or a `code_interpreter` container other than `auto`, is dropped and reported in [`X-Gateway-Dropped`](#dropped-fields).
A Chat Completions or Responses client's web search reaches Claude as `web_search_20250305`, since the two later versions filter results with code execution and returned no citations in three runs, against citations from `web_search_20250305` every time (2026-11-10); a Messages client's own version is sent as it is.
A `web_search` tool with `external_web_access: false`, which limits OpenAI's search to its cached index, as Codex sends it, is dropped toward Claude and Chat Completions and reported, since their searches are live.
`web_search_options` is acted on only by models that search, such as OpenAI's search models; other Chat Completions servers ignore it (not checked on each local server).
Toward the Claude API, an MCP tool's `require_approval` must be `never`, since Claude runs MCP tools without asking, and the gateway adds the beta header the API needs for MCP, `mcp-client-2025-11-20`.
A Chat Completions client can ask only for web search, since its API has no code execution or MCP.

The record of a server tool's call comes back in the client's API: as `web_search_call`, `code_interpreter_call` and `mcp_call` items to a Responses client, and as `server_tool_use` blocks and their results to a Messages client.
Chat Completions has no place for a record, so its client gets the answer's text.
A search's citations become the client's own, `url_citation` annotations for an OpenAI client and citations on text blocks for a Messages client, with their ranges measured in the text.
The Claude API accepts only search results and citations it made, which carry encrypted fields only it can write, so the records and citations the gateway writes for a Messages client are marked, and removed before that history reaches the Claude API; the answer's text stays.
A record in a conversation that reaches a backend of another API is sent as text, and reported as dropped.

A Claude turn whose server tools run long stops with `stop_reason: pause_turn`, for the client to send the turn back so Claude carries on.
A Messages client gets the pause, and sends the turn back itself.
A Chat Completions or Responses client has no such stop, so the gateway sends the turn back for it, up to 5 times, and returns the parts as one reply with their usage summed; after the fifth, the pause ends the reply.

Web fetch, file search, image generation, memory, Claude's tool search and the other tools only one vendor runs are refused when the backend's API is the other's.

**Tools the client runs to a vendor's schema.**
OpenAI's `shell` and `apply_patch`, and Claude's `bash` and text editor, are defined by a vendor and run by the client.
Each reaches the other vendor's model as that vendor's counterpart where the two map, and otherwise as an ordinary function with the tool's own schema and description, so the client gets back the calls it knows how to run:

| Client's tool | Claude API | OpenAI Responses | Chat Completions backend |
|---|---|---|---|
| `shell` | Claude's `bash` | itself | function `shell` |
| `apply_patch` | tool `apply_patch` | itself | function `apply_patch` |
| `bash` | itself | OpenAI's `shell` | function `bash` |
| `text_editor_20250728` | itself | function `str_replace_based_edit_tool` | function `str_replace_based_edit_tool` |

Shell maps: a list of commands crosses as one bash command a line, and the output comes back with each command's exit status.
File editing doesn't: Claude's editor views files and inserts at a line number, which a patch can't express, and a patch deletes files, which the editor can't, so each crosses as a function.
Claude Sonnet 5.5 and Haiku 5.5 wrote `apply_patch` diffs that applied, gpt-5.4-nano used each of the editor's commands, and Qwen3-0.6B on llama-server called all four tools correctly (verified 2026-11-10).
A client function named like the tool that stands for its `shell` or `apply_patch` (`bash` toward Claude, `shell` toward a Chat Completions backend, or `apply_patch`) is refused, since its calls couldn't be told from the client tool's.
Text editors before `text_editor_20250728`, which serve Claude models before Claude 4, are refused, and so is computer use, whose actions and screen coordinates differ between vendors.

#### Dropped fields

A translation can't carry every field across, so the response names what it left out of the client's request:

```
X-Gateway-Dropped: thinking, context_management, cache_control
```

Each name appears once, in the order found, and the selection log line has the same list as `dropped`.
A request forwarded without translation has no such header, and neither does a field converted to its counterpart, such as `stop_sequences` to `stop`.
The list covers only what this gateway translated, so a field dropped by Open WebUI or by a gateway behind it isn't reported.

#### Counting tokens

Clients built for Claude can ask how many input tokens a request would use, at `POST /anthropic/v1/messages/count_tokens`.
It runs selection as a chat would, so it may load the same `loadIfNone` model a chat would.
An `anthropic`, `llamaServer` or `llamaSwap` candidate answers with the backend's own count, which includes its chat template and tools.
The facade's params in Messages spelling apply, since they change what is counted, and fields that only shape a reply, such as `max_tokens`, are left out.

A `localAi` candidate has the request's text counted by the model's own tokenizer, through LocalAI's `/v1/tokenize`, which may load the model as a chat would; LocalAI applies no chat template there, so the template's few tokens around each message, and each image, are estimated, and the response is marked by the header `X-Gateway-Estimated: true`.
Any other backend gets an estimate of about four characters a token, marked the same way, and no request reaches it.
The estimate can be well off, and it can't see what a backend adds, such as Open WebUI's tools and context, so a facade on `openWebUi` counts far lower than it uses.

### Keys

Clients authenticate with `Authorization: Bearer <key>`.
Under the Anthropic API's base path, a client can send the key in `x-api-key` instead, as clients built for Claude do, and the `/amf` endpoints take either, since clients of both APIs call them.

- A key listed in `server.apiKeys` is accepted, and its name appears in the log as `client=<name>`.
- An unlisted key is rejected with `401`, unless `server.unknownKeys` is `allow`. Then it is accepted. Either way it is logged as `client=unknown` with a fingerprint: the first 8 hex characters of the key's SHA-256, so different callers can be told apart. Keys themselves are never logged.
- A request with no key is logged as `client=unknown`, with no fingerprint.
- With no `apiKeys` listed, every request is accepted.
- `GET /health` never needs a key.

An entry in `server.apiKeys` gives either the key's hash or the key itself:

```yaml
apiKeys:
  - name: alice
    hash: sha256:3b0f...
  - name: legacyClient
    key: ${GATEWAY_KEY_LEGACY}
```

A hash lets the config, and every copy of it, hold no usable key.
`ai-model-facade hash-key` prints a new random key, for the client, and its `hash:` line, for the config; `hash-key --stdin` prints the hash of a key you already have, read from standard input so it stays out of your shell history:

```bash
printf '%s' "$GATEWAY_KEY_LEGACY" | ai-model-facade hash-key --stdin
```

Run at a terminal without a pipe, `--stdin` waits for the key and the end of input, Ctrl+D, and shows the key as it is typed.
A plain SHA-256 protects these keys because they are long and random, which leaves nothing to guess; it would not protect a short key someone chose, so use generated keys with `hash`.
A `key` entry is the simpler setup, one key set in the environment with nothing to generate, and the gateway hashes it when the config loads, so both forms are matched the same way.
A name can have several entries, each a key of the same caller, such as an old and a new key while clients change over.
If two entries hold the same key, the config still loads, with a warning, and requests with that key are named after the first entry; keep a key's other form, such as the key beside its hash, in a comment instead.

By default, a client's key stays at the gateway, and each backend gets its own `apiKey`.
With `passthroughAuth: true` on a backend, completion requests to it carry the client's own key in `Authorization` instead, so the backend makes the access decision and sees each caller as themselves.
A key sent in `x-api-key` is forwarded as `Authorization: Bearer`.
A client that sent no key is forwarded without one; it never borrows the backend's key.
The backend's `apiKey` is still used for the gateway's own calls, such as checking which models exist and which are loaded.

Passthrough is set per backend, so a client's key only goes to backends that opted in.
To pass through every caller's key without listing them all, combine it with `unknownKeys: allow`, and name the keys you want to see in the log.

If a facade's candidates span two or more backends with `passthroughAuth`, the gateway warns at startup and `check` notes it: a client has one key, but it is sent to whichever of those backends wins, so it may be refused by some of them.

Passthrough only works if each caller's gateway key is also its key on the backend.
`keyMap` on a backend separates the two: it maps a key's name, or a group, to the key the backend receives for that caller, so a backend with accounts of its own, such as Open WebUI, sees each caller as themselves while the gateway's keys stay at the gateway:

```yaml
backends:
  openWebUi:
    type: openWebUi
    apiKey: ${OPEN_WEBUI_API_KEY}
    keyMap:
      alice: ${OPEN_WEBUI_KEY_ALICE}   # an account of its own
      family: ${OPEN_WEBUI_KEY_FAMILY} # every other member of the group shares one
```

A request on a caller's behalf carries the entry for its key's name, else the first entry, in the order the map lists them, for one of its groups, else what it would carry without `keyMap`: its own key with `passthroughAuth`, or the backend's `apiKey`.
So the order matters only for a key with no entry of its own in two groups with entries: it gets the key of the group listed first.
The gateway logs that at startup, and `check` shows it, once for each pair of groups, with the number of keys in both.
`all` and `unknown` can't have entries, since `apiKey` already serves every caller the map doesn't name.
The gateway's own calls, such as reading which models are loaded, use `apiKey`, and mapped keys are never logged.

### Access

A key names a caller, and the config decides what each caller may use: which facades it may ask for, and which backends may serve it.
Facades and backends take the same two lists, `allowedKeys`, of names from `server.apiKeys`, and `allowedGroups`, of groups:

```yaml
server:
  apiKeys:
    - {name: alice, hash: sha256:3b0f...}
    - {name: bob, hash: sha256:9a41...}
    - {name: openWebUi, hash: sha256:c07e...}
  groups:
    family: [alice, bob]
backends:
  claude:
    type: anthropic
    apiKey: ${ANTHROPIC_API_KEY}
    allowedGroups: [family]
models:
  research:
    backend: claude
    allowedGroups: [family]
    candidates: [...]
```

A group lists the names of its keys, in `server.groups`.
Two groups are built in: `all`, every key in `server.apiKeys`, and `unknown`, every other caller the gateway accepts, an unlisted key with `unknownKeys: allow` or a request with no key where no keys are listed.
`all` doesn't include `unknown`, so callers the gateway can't name reach only what names `unknown`.
Key names, group names, `all` and `unknown` are one set of names, so each may be used only once, and a list that names something undefined is a startup error.

A caller is allowed if its key is in `allowedKeys` or one of its groups is in `allowedGroups`.
With both lists left out, every caller the gateway accepts is allowed, as before access lists existed; an empty list, `allowedGroups: []`, allows no one.

A facade a caller may not use is left out of that caller's model lists, `/v1/models` and `/amf/models` alike, and a request for it gets the same `404` as a facade that doesn't exist, so a name isn't confirmed to someone who can't use it.
The log line says the caller wasn't allowed.

A backend's lists act during selection: a candidate on a backend the caller may not use is skipped, and the next candidate is considered, so one facade can serve some callers from a hosted API and the rest from local models.
The selection log line lists the skipped candidate with the reason, and `current` and `/amf/models` show the caller only the candidates it may use.
If the caller may use none of a facade's backends, the request gets `403`, which, unlike `503`, won't change on a retry.

The lists apply to the callers the gateway sees.
A request that comes back through Open WebUI carries the key of Open WebUI's connection to the gateway, not the user's, so it is checked as that connection.

The admin endpoints show the config and the log and change what the gateway runs, so `server.adminApi`, which holds every setting of those endpoints, guards them with two lists of the same two keys, `read` and `write`:

```yaml
server:
  adminApi:
    read: {allowedGroups: [family]}
    write: {allowedKeys: [alice]}
```

`write` covers every endpoint that changes the draft, what is running or the files: `PUT` and `DELETE` on [`/amf/config`](#editing-the-config), `POST` on `/amf/config-apply`, `-load`, `-revert` and `-save`, and [`POST /amf/reload`](#reloading-the-config).
It covers `POST /amf/backend-test` too, which changes nothing but makes the gateway call the address a draft names.
`read` covers the endpoints that only show: `GET` on `/amf/config`, `/amf/config-status`, `/amf/config-backups` and [`/amf/logs`](#reading-the-log).
The log shows each client's requests, the facade and model each got, and backend errors, so a key in `read` sees what every client does, though never a secret.
A key in `write` may use those too, since a client that edits the config reads it to see what it changes, and could list itself in `read` anyway.
Unlike a facade's or a backend's lists, a list under `adminApi` left out allows no one, and the endpoints it guards answer `404`, as a path that doesn't exist does, so a config written before `adminApi` existed grants no one admin.
`allowedGroups: [unknown]` there is a startup error, since an unknown caller can't be told apart from any other.
A key is a name, so one key can be an admin and a client at once.

### Open WebUI

An `openWebUi` backend is an Open WebUI instance, and its models are whatever Open WebUI serves: its Ollama and OpenAI connections, its workspace models, and the facades of any gateway it is connected to.
Instead of forwarding a request, the gateway runs it through Open WebUI's own chat flow, the one Open WebUI's UI uses, so Open WebUI's tools run on its server and any client gets them.

For each request, the gateway creates a chat, starts the completion, polls the chat for the answer while it is generated, and returns it as a normal response or stream.
The model's reasoning comes back as `reasoning_content`, streamed ahead of the answer as llama-server sends it, so a client that shows reasoning has something to show while the model thinks.
After the request, the chat is deleted, archived or kept, as `chats` says.
A refusal from a server behind Open WebUI, such as llama-swap's `429`, reaches the gateway only as an error in the chat, so the client gets `502` with Open WebUI's error text.

#### What a request can use

A request through the gateway gets the tools Open WebUI's chat UI would offer the same account, with the same switches.
The model decides which to call, and Open WebUI runs them before the answer comes back.

- **Tool servers and tools**, listed by ID in `tool_ids`: MCP servers and OpenAPI tool servers connected to Open WebUI (an MCP server's ID looks like `server:mcp:<name>`), and Python tools from Open WebUI's workspace. Tools attached to a workspace model are added by Open WebUI's browser UI, not its server, so list them in `tool_ids` too.
- **Built-in tools turned on per request**, through `features`: `web_search` (search the web and fetch pages), `memory` (read and update the memories Open WebUI keeps between conversations), `image_generation`, and `code_interpreter`.
- **Built-in tools that need no switch**, offered whenever they are enabled in Open WebUI and the account has permission: search and read the knowledge bases the account can access (or only those attached to the model), the account's notes and past chats, the current time, and, where enabled, calendar, automations and notifications.

Tools and features are fields of Open WebUI's Chat Completions request, so set them in the `openAiChat` block of `params`.
Open WebUI's request also has a `params` field of its own, for model options such as `think` and `num_ctx`, which is why that key appears twice:

```yaml
params:
  openAiChat:
    features: { web_search: true, memory: true }
    tool_ids: [server:mcp:home-assistant]
    params: { think: false }
```

Some tools can't work through the gateway, because Open WebUI runs them in the user's browser and a gateway request has no browser behind it: direct tool servers, asking the user a question mid-answer, and the code interpreter when it uses the default Pyodide engine.
Set Open WebUI's code interpreter to its Jupyter engine to use it through the gateway.
A client's own tools don't work either, since Open WebUI runs the tool loop with its own tools only.

Everything a tool reads or writes belongs to an Open WebUI account: the account behind `apiKey`, or each client's own account with `passthroughAuth` or [`keyMap`](#keys).
That account's permissions decide which built-in tools are offered.
Without passthrough, every client of the gateway shares that account's memories, notes and chat history; with it, each caller has their own.

The built-in tools' definitions take about 2,000 tokens of context.
On a small Ollama model, raise its context in the same `params` block (e.g. `params: { num_ctx: 8192 }`) or the start of the conversation is cut off.

#### The gateway on both sides

One of Open WebUI's connections can be this same gateway, so a request can pass through the gateway twice: a client asks for a facade on Open WebUI, and Open WebUI's model is a facade of the same gateway, which picks whichever model is loaded.
Passing through one gateway twice for two different facades is fine.
A request that comes back to the same facade of the same gateway is a loop, and is refused with `508`.

#### Loaded state through Open WebUI

Open WebUI's model list reports load state precisely only for its Ollama connections.
For an OpenAI-compatible connection there is no standard way to ask which models are loaded, so Open WebUI passes on whatever that server's own model list says, and the gateway reads what it can:

- Ollama models: whether Ollama has them loaded, as Open WebUI reports it.
- llama-swap models: llama-swap's `status` field, which says `loaded` for any model that isn't stopped. A model that is still starting, or already stopping, looks ready.
- Facades of a gateway connected to Open WebUI: that gateway's own `current` selection, which it reports only with [`api.openAi.addCurrent`](#api) on. With it off, they are unknown.
- Workspace models: their base model's state, as aliases of it; see [Facades and candidates](#facades-and-candidates).
- Anything else, such as LM Studio, llama-server or a hosted OpenAI-compatible provider: unknown, which selects like not loaded.

A gateway can read its own facades this way, when it is itself one of the connections of the Open WebUI it reads.
Reading Open WebUI's state then makes Open WebUI call this gateway's `/v1/models`, which with `api.openAi.addCurrent` on reads the same state, so the `openWebUi` backend needs `loopsBack: true`.
Without it, the read waits on itself until `stateTimeoutSeconds` and fails: listings and Open WebUI's own model list stall, and chats on that backend fail with `502`.

If the gateway also has a backend for a server that Open WebUI connects to, a link lets the gateway skip Open WebUI for that server's state and ask its backend directly.
Each link names the gateway's backend entry for the same server, and `prefixId`, the prefix Open WebUI's connection adds to its model IDs, if it has one:

```yaml
backends:
  llamaSwap:
    type: llamaSwap
    baseUrl: http://llama-swap:8080
  lmStudio:
    type: lmStudio
    baseUrl: http://lm-studio:1234
  openWebUi:
    type: openWebUi
    baseUrl: http://open-webui:8080
    apiKey: ${OPEN_WEBUI_API_KEY}
    links:
      - backend: llamaSwap
      - backend: lmStudio
        prefixId: studio
```

An Open WebUI model belongs to a link when its ID, with the prefix removed, is a model or alias that the linked backend lists.
Open WebUI's list marks llama-swap's models and those of its Ollama connections, so those match only a link to a backend of the same type; any other model can match any link.
A linked model takes the state its backend reports, so the selection steps apply exactly, as they do for a facade on that backend: llama-swap's `starting` and `stopping`, llama-server's `loading`, LM Studio's loaded instances.
The gateway reads that state through the linked backend each time it needs Open WebUI's state, not only when it fetches Open WebUI's model list.
It also counts its own requests to linked models through Open WebUI in that backend.
So a load the gateway started through either backend shows as starting for facades on both at once.
A llama-swap preset takes its base model's state this way even if Open WebUI doesn't list the base.
LM Studio's rule of one load at a time does not extend through a link: a facade on Open WebUI can still send a request for another LM Studio model during a load, which aborts it.

If a linked backend can't be reached, its models fall back to the state Open WebUI reports, as without the link.
A link that can't be right gets a warning, at startup, or once the backends answer if one of them was down: a linked backend that lists none of Open WebUI's models, a llama-swap model that no linked `llamaSwap` backend lists, or a model that two linked backends list, which takes the state of the first.
Each means a wrong `backend` or `prefixId`, and two links to servers with the same model IDs need a prefix on at least one connection.

## Recipes

Each recipe is a complete setup for one use, built from the parts explained under [How it works](#how-it-works).

### Open WebUI task model

Open WebUI runs background tasks (titles, tags, follow-ups and search queries) on a configurable task model, and loading a model only for a title evicts the one you are chatting with.
A facade whose candidates are your chat models, with thinking off, runs each task on whichever is loaded, and `config.example.yaml` has one, `task-monkey`.
Here Open WebUI is a client of the gateway:

1. In **Admin Panel → Settings → Connections**, add a second OpenAI connection with the URL `http://ai-model-facade:8088/v1`.
2. In **Admin Panel → Settings → Models**, hide `task-monkey` so it doesn't appear in the chat model picker.
3. In **Admin Panel → Settings → Interface**, set the **Task Model** to `task-monkey`.

Chat traffic keeps going straight to the backend; only background tasks go through the gateway.
If no candidate is loaded and the facade has no `loadIfNone` candidate, the task gets `503`, and Open WebUI skips it.

### Voice assistant on whichever preset is loaded

A voice assistant needs a fast answer with no thinking, whatever model set is loaded at the time.
With llama-swap, give each model family an `:Assistant` preset that turns thinking off, and point the assistant at a facade whose one pattern matches them all:

```yaml
models:
  assistant:
    backend: llamaSwap
    description: Voice assistant on whichever model is loaded
    candidates:
      - model: "*:Assistant"
      - model: qwen2.5-coder-3b:q8_0
        params:
          openAiChat:
            chat_template_kwargs: { enable_thinking: false }
        loadIfNone: true
```

A preset is an alias, so `"*:Assistant"` matches the preset of whichever family is loaded, and llama-swap applies that preset's own params, so this candidate sets none.
The second candidate is loaded only if no family with a preset is.

### Claude Code on local models

Claude Code reads its API address and model names from environment variables, so it can use a facade without any change to it.
A facade for it needs candidates that handle long contexts and tool calls, and no `openWebUi` candidate, since Open WebUI runs only its own tools:

```yaml
models:
  coder:
    backend: llamaSwap
    candidates:
      - model: qwen3.8-27b:*
      - model: qwen3.6-35b-a3b:q8_0
        loadIfNone: true
```

```bash
export ANTHROPIC_BASE_URL=http://localhost:8088/anthropic
export ANTHROPIC_AUTH_TOKEN=<a key from server.apiKeys>
export ANTHROPIC_MODEL=coder
export ANTHROPIC_DEFAULT_HAIKU_MODEL=quick
claude
```

`ANTHROPIC_AUTH_TOKEN` is sent as `Authorization: Bearer`; leave it out if the gateway has no `apiKeys`.
Claude Code runs its background work, such as summaries, on the model `ANTHROPIC_DEFAULT_HAIKU_MODEL` names, so that can be a facade on a smaller model, such as `quick` from [Manual configuration](#manual-configuration).
Its context limit is set for Claude's models, so set `CLAUDE_CODE_MAX_CONTEXT_TOKENS` to the context your local models are loaded with.
Claude Code's own instructions and tool definitions take about 18,000 tokens (Claude Code 2.1.319, 2026-11-12), so a model loaded with a smaller context can't take any of its requests; llama-server refuses them with `400`.

Each request is translated to Chat Completions, so Claude Code's thinking settings and prompt caching are dropped and named in [`X-Gateway-Dropped`](#dropped-fields).
A tool that only Claude's servers run reaches a local model only where Chat Completions has a counterpart: Claude's web search becomes `web_search_options`, which local servers ignore, so a search request is answered without searching, and the others are refused with `400`; see [Tools](#tools).
To fall back to Claude when no local model is loaded, add a candidate on an `anthropic` backend at the end of the list; a conversation can move between them, since the gateway removes local thinking blocks before the Claude API sees them.

### Codex on Claude

Codex speaks OpenAI's Responses API, so a facade on the Claude API serves it through the translation to Messages, and Codex runs on Claude with no change to Codex.

```yaml
backends:
  claude:
    type: anthropic
    baseUrl: https://api.anthropic.com
    apiKey: ${ANTHROPIC_API_KEY}

models:
  codex:
    backend: claude
    candidates:
      - model: claude-sonnet-5-5
```

Codex reads its model providers from `~/.codex/config.toml`, so the gateway is added there as one, and made the default:

```toml
model = "codex"
model_provider = "ai-model-facade"

[model_providers.ai-model-facade]
name = "ai-model-facade"
base_url = "http://localhost:8088/v1"
wire_api = "responses"
env_key = "AMF_API_KEY"
```

```bash
export AMF_API_KEY=<a key from server.apiKeys>
codex
```

Codex sends the variable that `env_key` names as `Authorization: Bearer`; if the gateway has no `apiKeys`, any value works.
Codex warns that it has no metadata for the model `codex`, since a facade isn't a model it knows, and uses its defaults.

Codex's own tools, such as `exec_command` for running commands, are functions, so they reach Claude as its function tools, and its sub-agent functions come in a `namespace`, which reaches Claude as functions named for it; see [Tools](#tools).
Claude's thinking comes back as reasoning items whose `encrypted_content` carries the signed thinking, and Codex sends them back with the rest of its conversation, so Claude keeps its reasoning through a task.
Codex sends its entire conversation every turn, with `store: false`, so the gateway keeps nothing for it.
Its web search is limited to OpenAI's cached index, which Claude has no counterpart for, so the tool is dropped and Codex has no web search on Claude; Codex's `client_metadata`, identifiers only OpenAI reads, is dropped too, and both are named in [`X-Gateway-Dropped`](#dropped-fields).
Codex 0.167.2 created, ran and edited a script this way on Claude Haiku 5.5 (verified 2026-11-12).

### Evaluating models

To compare models from the clients you already use, list every model under evaluation as a candidate of the facade those clients use:

```yaml
models:
  assistant:
    backend: llamaSwap
    candidates:
      - model: qwen3.8-27b:*
      - model: qwen3.6-35b-a3b:*
      - model: gemma4-31b:*
```

Whichever one is loaded answers, so the next model is tried by loading it on the backend, with no change to any client or to this config.
Each response's `X-Gateway-Target` header, and the `winner` on the log line, names the model that produced it.
A model that isn't loaded is never loaded for a request here, since no candidate has `loadIfNone`; a request when none is loaded gets `503`.

### Open WebUI's tools for any client

To give a client with no tool support of its own web search and memories, put a facade on an `openWebUi` backend, with the features turned on in its params:

```yaml
backends:
  openWebUi:
    type: openWebUi
    baseUrl: http://open-webui:8080
    apiKey: ${OPEN_WEBUI_API_KEY}

models:
  researcher:
    backend: openWebUi
    description: Assistant with web search and memory
    params:
      openAiChat:
        features: { web_search: true, memory: true }
        params: { think: false }
    candidates:
      - model: task-monkey
        loadIfNone: true
```

The candidate is a model as Open WebUI names it, and here it is a facade of this same gateway, reached through the gateway's connection from the [task model recipe](#open-webui-task-model), so the answer comes from whichever model is loaded.
Open WebUI loads nothing for a facade, so `loadIfNone` only makes the gateway willing to send to it when its state is unknown.

For the gateway to see whether `task-monkey` has a loaded model through Open WebUI, which it then reports as loaded rather than unknown, it has to report its own selection to Open WebUI, and reading that leads back to itself:

```yaml
api:
  openAi:
    addCurrent: true

backends:
  openWebUi:
    type: openWebUi
    baseUrl: http://open-webui:8080
    apiKey: ${OPEN_WEBUI_API_KEY}
    loopsBack: true
```

See [Loaded state through Open WebUI](#loaded-state-through-open-webui) for why both are needed.

## Configuration reference

The config is YAML, read by `serve`, `check` and `health`.
`config.example.yaml` is a complete setup with two facades: `task-monkey` for Open WebUI background tasks, and `assistant` for a voice assistant that uses whichever `:Assistant` preset llama-swap has loaded.
It also carries a commented-out entry for each other backend, and a commented-out `researcher` facade that gives any client Open WebUI's web search and memory.

`${NAME}` in any string value is replaced by the environment variable `NAME` when the config loads.
It is meant for secrets, so they can live outside the config file; there is no other substitution.
The environment is fixed when the gateway starts, so a reload expands `${NAME}` against the same values: a variable added or changed since needs a restart.

### Names

A name is what the config calls a facade, a backend, a key or a group, and the gateway prints names in the log, in `check`'s output and in its errors.
A name starts with a letter, and contains only letters, combining marks and digits, in any script, and `@`, `-`, `_`, `.` and `:`, at most 64 characters (Unicode code points).
A facade name may also contain `/`, so a facade can be named after a model ID such as `openai/gpt-4o`.
The rule keeps out characters that change how the text around a name reads: control characters, which a terminal acts on, and invisible and bidi formatting characters, which can make two different names read the same.
A zero-width non-joiner, which Persian spelling needs, is allowed between two Arabic-script letters.
Names are compared exactly as written, so `é` written as one character and `é` written as `e` and a combining accent are two different names.

A name that breaks the rule is a startup error naming the character, and so is a reference to a name that isn't defined; a character that isn't visible on its own is written as an escape, such as `\u200b`.

### Secrets file

A secrets file holds the config's secrets in a file of their own, which the config doesn't name: `serve` and `check` read it when given `--secrets <file>`.
One config can then be shared, committed or used by several deployments, each with its own secrets, and the file can be mounted from a secret store, such as Docker's secrets, with mode 0600.
Unlike the environment, it is read again on every reload, so a key can be added or rotated without a restart.

It has the config's shape, and holds only secrets:

```yaml
server:
  apiKeys:
    - {name: legacyClient, key: amf-...}
backends:
  claude:
    apiKey: sk-ant-...
  openWebUi:
    apiKey: sk-owui-...
    keyMap:
      alice: sk-owui-alice...
```

It may hold `server.apiKeys` entries, with `key` or `hash`, and a backend's `apiKey` and `keyMap`; any other key is a startup error, so the file can't change anything but secrets.
Its key entries come after the config's, and its backend values join the backend's entry in the config, which must define that backend; a backend's `keyMap` entries follow the config's, in the file's order.
A backend's `apiKey` and each `keyMap` entry live in one of the two files: one in both is a startup error, rather than one silently winning.
A key entry only adds a key, so a name can have keys in both files.
The config's own `apiKey`, `keyMap` and `apiKeys` work as before, so a secret can stay in the config, or come from the environment with `${NAME}`, which works in the secrets file too.

`vars` is ignored by the gateway.
It is a place to define YAML anchors (`&name`) that entries reference explicitly (`*name`), so every facade shows exactly what it uses.

### Errors and warnings

A config that is wrong is a startup error, reported with its line number: unknown keys, undefined environment variables, a backend or model name defined twice, a name with a character a [name](#names) can't contain, a reference to a backend that isn't defined.
Checks that depend on a backend being up and current only warn: a backend that can't be reached, or an exact candidate ID it doesn't list.
`serve` logs the warnings and starts, so one backend that is down, or not ready yet, doesn't take the other backends' facades with it; an unlisted candidate never shows as loaded until its backend lists it.
If a backend that a check needs can't be reached, `serve` asks it for its models again every `listRetrySeconds`, and once it answers, runs the checks that were waiting for it and logs what they find.
The retries themselves log nothing, since the startup warning already reported the backend as down.
`check` reports the same problems as errors and exits non-zero, so run it before deploying a config.
A few things in a config have a defined meaning but are likely a mistake, such as one key listed under two names; both `serve` and `check` warn about them and carry on.
Every backend is asked for its models once, all at the same time, so backends that don't answer delay startup by one `stateTimeoutSeconds` between them, not one each.

### `server`

| Key | Description |
|-----|-------------|
| `listen` | Address and port to listen on. `127.0.0.1` accepts local connections only; to accept them from other machines or containers, use `0.0.0.0` or a specific IP, and set `apiKeys`. Required. |
| `tls.listen` | The address and port HTTPS is served on. A change takes effect on restart. Default: `listen`, which then serves plain HTTP and HTTPS on one port. |
| `tls.cert`, `tls.key` | The certificate file, with any intermediate certificates after it, such as certbot's `fullchain.pem`, and its private key file, both PEM, for HTTPS on the client APIs, and on the admin endpoints and admin UI unless `adminApi.listen` moves them. The path is relative from the config file's folder. A reload reads both again. Give both or neither; without them, only plain HTTP is served. See [Serving HTTPS](#serving-https). |
| `tls.serve` | `both` (default): plain HTTP and HTTPS. `https`: HTTPS only, with a plain request redirected to it. `http`: plain HTTP only, even with `tls.cert` set. |
| `apiKeys` | A list of entries, each a `name` and either `hash`, the key's hash as `hash-key` prints it, or `key`, the key itself. When set, requests need one of these keys, and the key's name appears in the log. A name can have several entries, one per key, and `unknown` and `all` are reserved. See [Keys](#keys). Optional. |
| `unknownKeys` | `reject` (default): an unlisted key gets `401`. `allow`: accept it and log it as `unknown` with a fingerprint. See [Keys](#keys). |
| `groups` | Named groups of keys, each a list of names from `apiKeys`, for the access lists of facades and backends. `all` and `unknown` are built in. See [Access](#access). Optional. |
| `adminApi.read` | The keys and groups that may read the config, its status, its backups and the log, with `GET` on `/amf/config`, `/amf/config-status`, `/amf/config-backups` and `/amf/logs`: `allowedKeys` and `allowedGroups`, as on a facade. The keys in `adminApi.write` may too. If neither `adminApi.read` nor `adminApi.write` is set, the admin UI is off and these endpoints answer `404`. See [Access](#access). Optional. |
| `adminApi.write` | The keys and groups that may edit the draft, apply, revert, reload and save the config, and check a backend's address and key, through `PUT` and `DELETE` on `/amf/config`, `POST` on `/amf/config-apply`, `-load`, `-revert` and `-save`, `POST /amf/reload`, and `POST /amf/backend-test`. If `adminApi.write` is not set, no one may, and those endpoints answer `404`. See [Access](#access). Optional. |
| `adminApi.listen` | The address and port the admin endpoints and the [admin UI](#the-admin-ui) listen on, instead of `listen`, which then serves only the client APIs, `/health` and `/amf/models`. A client API can then face a wider network than the admin side, such as `listen` on `0.0.0.0` and this on `127.0.0.1`. It must differ from `listen`, and a change takes effect on restart; see [Reloading the config](#reloading-the-config). Default: the admin endpoints are served on `listen`. |
| `adminApi.tls` | HTTPS for the admin endpoints and the admin UI, with the same keys as `tls`: on `adminApi.listen`, or on `listen` if that is left out. Nothing in it falls back to `tls`; give a certificate both use through an anchor. See [Serving HTTPS](#serving-https). Optional. |
| `adminApi.uiBasePath` | The path the [admin UI](#the-admin-ui) is served under, such as `/admin`; the admin endpoints stay under `/amf`. `/` serves it at the root, and needs `adminApi.listen`, since `listen` serves the client APIs at its root; until a restart moves the admin side there, the UI stays at the path it was served at, or at the default if the config now gives that path to a client API, and [`restart`](#reloading-the-config) in `/amf/config-status` says so. It can't overlap `/v1`, `/health`, either client API's `basePath`, or `/amf` other than the default, since those are routes of their own. A change takes effect when applied. Default `/amf/ui`. |
| `adminApi.configBackups` | How many backups of the config files a save keeps, a folder each in `backups/` beside the config; see [Editing the config](#editing-the-config). With `0`, a save removes its own backup once it succeeds. Default `10`. |
| `targetHeader` | Name of the response header naming the chosen model. Default `X-Gateway-Target`. |
| `responses.maxBytes` | The most the Responses [conversations](#conversations) the gateway keeps may hold, in bytes; past it, the least recently used are evicted. Default `268435456` (256 MiB). |
| `responses.maxAgeMinutes` | How long a conversation is kept after its last turn. Default `1440` (24 hours). |
| `adminApi.logs.level` | The lowest level the gateway's copy of its log keeps, for [`/amf/logs`](#reading-the-log): `debug`, `info`, `warning` or `error`. It may be below `logging.level`, so the endpoint shows debug lines while stderr doesn't. Default: `logging.level`. |
| `adminApi.logs.maxBytes` | The most that copy holds, in bytes; past it, the oldest lines are dropped, but the newest is always kept, however large. `0` keeps no history, so the endpoint only streams. Default `1048576` (1 MiB). |

### `logging`

| Key | Description |
|-----|-------------|
| `level` | `debug`, `info` (default), `warning` or `error`. |
| `logSelection` | `true`: log one line per request: facade, candidates checked, winner and reason. Default `false`. Failed requests are always logged. |

### `api`

The `api` section configures what the gateway presents to the clients of each [client API](#client-apis).

| Key | Description |
|-----|-------------|
| `default` | The API served at the root, bare `/v1`: `openAi` (default) or `anthropic`. |
| `openAi.basePath`, `anthropic.basePath` | The path in front of the API's own paths, `/v1` included. Default `/openai` and `/anthropic`. |
| `openAi.addCurrent` | `true`: `/v1/models` and `/v1/models/{id}` include [`current`](#seeing-the-choice-before-a-request). Default `false`, so those endpoints answer from the config and read no backend's state. A gateway that is a connection of an Open WebUI which a gateway reads needs it on: see [Loaded state through Open WebUI](#loaded-state-through-open-webui). |
| `anthropic.addCurrent` | `true`: the Anthropic API's `/v1/models` and `/v1/models/{id}` include `current`. Default `false`, so that listing reads no backend's state. |
| `openAi.protocols`, `anthropic.protocols` | The API's protocols the gateway serves: `openAiChat`, `openAiCompletions` and `openAiResponses` for OpenAI, `anthropicMessages` for Anthropic. Default: all of them. A protocol left out has no endpoint, so a request in it gets `404`, and `[]` turns the API off, its model list included. A facade whose [`protocols`](#models) are all turned off is a startup error. |

### `backends`

Each entry is a named backend; `type` selects the adapter: `llamaSwap`, `llamaServer`, `lmStudio`, `localAi`, `ollama`, `openWebUi`, `openAi` or `anthropic`.
All take these keys:

| Key | Description |
|-----|-------------|
| `baseUrl` | The backend's address. Required. |
| `apiKey` | Sent to the backend as `Authorization: Bearer` on the gateway's own calls, and on a caller's requests unless a `keyMap` entry exists for the caller, or `passthroughAuth` is on. Optional. |
| `passthroughAuth` | `true`: completion requests carry the client's own key (or none). Default `false`. See [Keys](#keys). |
| `allowedKeys`, `allowedGroups` | Which callers this backend may serve; a candidate on it is skipped for anyone else. Default: every caller. See [Access](#access). |
| `keyMap` | The key to send instead, on a caller's behalf, by the caller's key name or group; it takes precedence over `passthroughAuth` and `apiKey`. Optional. See [Keys](#keys). |
| `stateCacheSeconds` | How long to cache the list of loaded models. Default `0`, which asks once per request: a request reads each backend's state once, even for several facades in a `/amf/models` listing, or when it loops back to the gateway through Open WebUI. Concurrent requests share one in-flight check either way. |
| `stateTimeoutSeconds` | Timeout for the state and model-list calls. Default `10`. |
| `loopsBack` | `true`: reading this backend's state can lead back to this gateway's `/v1/models`, as reading Open WebUI can when this gateway has `api.openAi.addCurrent` on and is one of its connections. `/v1/models` then doesn't wait for a read of this backend already in flight, and answers from the last state, or leaves `current` out if there is none. Default `false`: `/v1/models` waits, so `current` reflects that read. If the read does lead back to this gateway with this off, the read waits on itself until `stateTimeoutSeconds` and fails, so listings stall and chat requests that need that state fail with `502`. |
| `listRetrySeconds` | If the backend couldn't be listed at startup, how often to ask it for its models again, so the checks that need them run once it answers; see [Errors and warnings](#errors-and-warnings). Default `30`. |
| `connectTimeoutSeconds` | Connection timeout. Default `0`, no limit. |
| `requestTimeoutSeconds` | How long to wait for the backend to start responding. Allow for a cold load of a `loadIfNone` candidate; a stream isn't cut off once it has started. Default `0`, no limit. |
| `stallTimeoutSeconds` | How long a response that has started may go without the backend sending anything before the gateway ends it, so a backend that stops without closing the connection doesn't hold the request forever. A stream ends with the protocol's error event, a complete response fails with `502`, and the request to the backend is cancelled. Any bytes count, keepalive comments included, so a reply that keeps arriving is never cut off, however long it runs. On `openWebUi`, whose replies arrive by polling, it is the time since the reply last changed, and the chat's task is stopped. Allow for a backend that sends its headers before it reads a long prompt, and for Open WebUI tools that run long. Default `600`; `0` sets no limit. |

#### llama-swap

A `llamaSwap` backend is a llama-swap instance, which starts and stops llama-server processes on demand.
Model IDs are the IDs in llama-swap's config, and its presets are aliases, which can be candidates; see [Facades and candidates](#facades-and-candidates).
State comes from its `/running` endpoint, which reports each model as `ready`, `starting` or `stopping`.
It takes no keys beyond the shared ones.

llama-swap marks presets and their base models in that list from v241 on; with an earlier version, an alias candidate never counts as loaded.
llama-swap decides itself when a model is swapped, and two of its rules, as of v263, affect how long a request through the gateway can take:

- A request whose model needs a busy model unloaded waits until that model has no requests in flight; meanwhile, new requests for the busy model are still served, so a steady stream to it keeps the swap waiting.
- Each model accepts a limited number of requests in flight or waiting, set by `concurrencyLimit` in llama-swap's config (default 10). llama-swap refuses the rest with `429` and a `Retry-After` header, which the gateway passes on.

#### llama-server

A `llamaServer` backend is llama.cpp's own server, `llama-server`, in either of its modes.
The gateway asks the server which mode it is in each time it reads its state, so no key says which, and a server restarted in the other mode needs no change here.
It takes no keys beyond the shared ones.
This describes llama-server as of b11580.

- **Router mode**, started without a model, loads and unloads models on demand, up to `--models-max` at once. A model counts as loaded when the server reports it `loaded`, and as starting when it reports `loading`; a sleeping model, unloaded by `--sleep-idle-seconds`, counts as not loaded, since the next request loads it again. To load a model when `--models-max` are loaded, the server unloads the least recently used one that has no request in flight, and if every loaded model is busy, the request waits until one finishes.
- **Single-model mode** holds one model for as long as the server runs, and the model counts as loaded unless it is sleeping. While the server starts, it refuses every request, a chat included, so the model counts as not loaded until the server has finished starting.

Model IDs are the IDs the server lists: in router mode each preset's name, in single-model mode the `--alias`.
A preset's `alias` key gives its model more IDs; unlike a llama-swap preset, such an alias is only another name for the model, with no params of its own.
Single-model mode answers whatever `model` a request names, so a candidate with the wrong ID would still be served; the startup check warns about it, and the candidate never counts as loaded.

#### LM Studio

An `lmStudio` backend is LM Studio's server, the desktop app's or its headless daemon's, reached through its OpenAI-compatible endpoints.
Model IDs are the keys LM Studio lists, such as `qwen3-0.6b`; its embedding models are left out, since the gateway relays only chat and completions.
State comes from LM Studio's own model list, `/api/v1/models`: a model is loaded when LM Studio lists a loaded instance of it.
It takes no keys beyond the shared ones.
This describes the headless daemon as of llmster 0.0.25-1.

LM Studio answers a request for a model it doesn't have with whichever model is loaded, so a candidate with the wrong ID would still be served; the startup check warns about it, and the candidate never counts as loaded.
By default LM Studio holds one model loaded by a request at a time, and loading another unloads it.

#### LocalAI

A `localAi` backend is a LocalAI server, reached through its OpenAI-compatible endpoints.
Model IDs are the names of LocalAI's model configs.
A LocalAI alias, a config with only a `name` and an `alias`, is another name for its model, with no params of its own: it can be a candidate, and counts as loaded whenever its model is.
The model list holds every model LocalAI has, embedding and image models included, because LocalAI's list doesn't say what each model does.
It takes no keys beyond the shared ones, but the gateway reads LocalAI's state from its admin endpoints (`/system`, `/api/aliases` and `/api/settings`), so with LocalAI's API keys set, `apiKey` must be an admin key.
This describes LocalAI as of v4.11.0.

With a limit on loaded models (`LOCALAI_MAX_ACTIVE_BACKENDS`), a request for any model that isn't loaded, even the one loading, evicts a load under way, and the request that started that load fails with `500`.
So while `/api/settings` reports such a limit and the gateway has a load under way there, the backend is busy: none of its candidates is used, and a request that finds nothing else gets `503`.
Under a limit of one nothing else is loaded meanwhile anyway; under a higher limit, the models still loaded are skipped too.
With LocalAI's web UI off there is no `/api/settings`, and the gateway assumes a limit.
A load that another client starts isn't visible, so a request the gateway sends then can evict it, and the other way round.

#### Ollama

An `ollama` backend is an Ollama server, reached through its OpenAI-compatible endpoints.
Model IDs are the full `name:tag` form that `ollama list` shows, such as `llama3:latest`.
A candidate without a tag, such as `llama3`, isn't treated as `llama3:latest`; the startup check warns about it and suggests the tagged IDs Ollama lists.
State comes from `/api/ps`.
It takes no keys beyond the shared ones; Ollama itself ignores `apiKey`, but a proxy in front of it may need one.

Ollama honours only `max_tokens` and ignores `max_completion_tokens`, which would leave a reply unlimited, so the gateway sends a chat's token limit as `max_tokens`, with `max_completion_tokens`' value if a request has both.

#### OpenAI

An `openAi` backend is OpenAI's API, `https://api.openai.com`, or another hosted API that serves Chat Completions the same way, such as OpenRouter's, at its own `baseUrl`.
Model IDs are the ones its `/v1/models` lists, which includes the API's embedding, image and audio models, since that list doesn't say what each one does.
It takes no keys beyond the shared ones; `apiKey` is the API key.

Every model listed counts as loaded while the API answers, so the first such candidate a list reaches wins, and the candidates after it are never reached.
One placed after the local candidates is used when none of them is loaded, with no `loadIfNone` needed.

The gateway reads the list when it starts or reloads, and a request doesn't read it again, so a healthy API costs no state call per request.
It reads the list again in two cases, so an API that goes down stops counting as loaded:

- A request to the API gets no answer, or a `5xx`. That request still fails with `502`, since there is no failover, but the next request finds out whether the API answers.
- The list is older than `stateCacheSeconds`, if that is set, so an outage shows within that time even before a request fails. With the default of `0`, only a failed request makes it check.

While the list can't be read, the backend's candidates count as `state unavailable`, and selection passes over them; each request then tries the list again, so the backend is back as soon as the API answers.
A `429` rate limit doesn't count as down: it is passed on with its `Retry-After`.
A model the API adds becomes a candidate the next time the list is read.

OpenAI's newer models refuse `max_tokens`, so the gateway sends a chat's token limit as `max_completion_tokens`, with that name's value if a request has both.

A Responses request reaches the backend untranslated, so another hosted API used as an `openAi` backend has to serve `/v1/responses` for a Responses client to use it (not checked on any API but OpenAI's).
A model OpenAI serves only through Responses, such as its codex models, refuses Chat Completions, so its candidate needs [`useProtocol: openAiResponses`](#chat-completions-and-messages-through-responses) to serve Chat Completions and Messages clients.
OpenAI keeps the responses it serves, so a candidate on this backend can leave its [conversations](#conversations) to it with `responsesHistory: service`; the gateway reads one back through `GET /v1/responses/{id}` and its `input_items`.

#### Anthropic

An `anthropic` backend is Anthropic's Claude API, `https://api.anthropic.com`, reached through its Messages API.
Model IDs are the ones its `/v1/models` lists, and it counts them as loaded exactly as an `openAi` backend does: every listed model while the API answers, with the list read again after a failed request or once older than `stateCacheSeconds`.
It takes no keys beyond the shared ones; `apiKey` is a Claude API key.
A key that isn't scoped to one workspace needs Anthropic's `anthropic-workspace-id` header, which the gateway doesn't send, so use a workspace key.

A Messages client's request reaches it unchanged, apart from params and the model, and a Chat Completions client's is translated; see [Chat Completions on the Claude API](#chat-completions-on-the-claude-api).
Either way, params for a candidate on this backend patch the Messages body, so write them in Messages spelling: `thinking: {display: summarized}` to see a summary of Claude's thinking, `cache_control` to turn on prompt caching, or `output_config: {effort: low}`, whose keys win over a client's translated `reasoning_effort`.
The gateway warns at load about `reasoning_effort`, `response_format` or `stop` in params for such a candidate, because the Claude API refuses them; use `output_config` and `stop_sequences`.

Changing `system` or the tools between turns makes a Messages client's earlier thinking invalid, and the API answers `400`, so a reload, or two Claude candidates that patch them differently, can cause that for a client that did nothing wrong.
Claude 5 models think by default, which counts towards `max_tokens`.
The Claude API has no legacy `/v1/completions`, so a request for it skips this candidate, and fails with `502` if no other candidate can serve it.

#### Open WebUI

An `openWebUi` backend is an Open WebUI instance, which runs each request through its own chat flow; [Open WebUI](#open-webui) explains how, and what a request can use there.
Model IDs are the ones Open WebUI lists, prefixes included.
The API key needs these Open WebUI endpoints: `/api/models`, `/api/v1/chats/new`, `/api/chat/completions`, `/api/v1/chats/{id}` (`GET` and `DELETE`), `/api/tasks/chat/{id}` and `/api/tasks/chat/{id}/stop`, plus `/api/v1/chats/{id}/archive` with `chats: archive`.

The gateway sends a chat's token limit as `max_tokens`, with `max_completion_tokens`' value if a request has both, since Open WebUI takes that name for every connection and an Ollama model behind it ignores the other.
Open WebUI has no legacy `/v1/completions`, so a request for it skips this candidate, and fails with `502` if no other candidate can serve it.

Beyond the shared keys, it takes:

| Key | Description |
|-----|-------------|
| `chats` | What happens to the chat after each request: `delete` (default), `archive` or `keep`. |
| `pollIntervalSeconds` | How often to poll the chat while the answer is generated. Default `0.25`. |
| `links` | Optional: a list of `{backend: <name>, prefixId: <prefix>}`. Read the state of the Open WebUI models that one of the gateway's other backends serves directly from that backend; see [Loaded state through Open WebUI](#loaded-state-through-open-webui). |

### `models`

Each entry is a facade, and its name is what clients request.

| Key | Description |
|-----|-------------|
| `backend` | Name of a `backends` entry: the default for its candidates. Required unless every candidate names its own. |
| `candidates` | The models to choose from, in order of preference. Required. |
| `protocols` | The protocols this facade serves, from `openAiChat`, `openAiCompletions`, `openAiResponses` and `anthropicMessages`. Default: all of them. A request in another protocol gets `404`. Naming a protocol that a candidate's backend can't accept is a startup error. |
| `params` | Applied to every request for this facade. Optional. See [Params](#params). |
| `description` | Shown in the model lists and `/amf/models`. Optional. |
| `tags` | Tags for the model lists and `/amf/models`, such as `reasoning`. Each list's entry for the facade has them as `"tags": [{"name": "reasoning"}]`, the form Open WebUI reads, and Open WebUI shows them as a tag icon on the model. The gateway doesn't check them against what the candidates' backends report. Optional. |
| `allowedKeys`, `allowedGroups` | Which callers may ask for this facade; to anyone else it doesn't exist. Default: every caller. See [Access](#access). |
| `type` | Facade type. `candidates`, the default, is the only type today. |

Each candidate takes:

| Key | Description |
|-----|-------------|
| `model` | An exact backend model ID or alias, or a pattern using `*`, `?` or `[...]`. |
| `backend` | The backend this candidate is on. Default: the facade's `backend`. |
| `loadIfNone` | `true`: if no candidate is ready or starting, the first `loadIfNone` candidate is used and its backend loads it. Default `false`: only used when ready or starting. Must be an exact ID. |
| `params` | Applied after the facade's `params` when this candidate wins. Optional. |
| `responsesHistory` | Where to store the Responses API [conversations](#conversations) for this candidate: `gateway` (default) stores them in the gateway, and `service` stores them at OpenAI. `service` works only with an `openAi` backend. |
| `useProtocol` | The protocol this candidate's backend is sent, one it accepts, such as `openAiResponses` on an `openAi` backend. Default: the client's own, else the first the request can be translated to. See [Chat Completions and Messages through Responses](#chat-completions-and-messages-through-responses). |

## API reference

The gateway serves these endpoints, shown at their default paths.
Every endpoint but `/health` needs a key if `server.apiKeys` is set; see [Keys](#keys).

| Endpoint | Description |
|----------|-------------|
| `POST /v1/chat/completions` | Chat Completions, streamed or not. Also under `/openai`. |
| `POST /v1/responses` | OpenAI's Responses API, streamed or not, with `previous_response_id`; see [Conversations](#conversations). Also under `/openai`. |
| `POST /v1/completions` | Legacy text completions, streamed or not. Same selection and params as chat. Also under `/openai`. |
| `GET /v1/models` | Lists only the facades the caller may use, so clients that pick from a list see only those. Also under `/openai`. |
| `GET /v1/models/{id}` | One facade, or `404`. Also under `/openai`. |
| `POST /anthropic/v1/messages` | Anthropic's Messages API, streamed or not. |
| `POST /anthropic/v1/messages/count_tokens` | A request's input tokens on the model a chat would use now; see [Counting tokens](#counting-tokens). |
| `GET /anthropic/v1/models` | The facades in Anthropic's list format, on one page. A facade's `max_tokens` is the smallest output limit among the models it can select, as their backends list them, so a request that asks for it is refused by none; a facade on no backend that lists limits has none. |
| `GET /anthropic/v1/models/{id}` | One facade in Anthropic's format, or `404`. |
| `GET /amf/models` | The gateway's own listing: each facade with `current` and every candidate's state, and with `?follow`, the list again each time it changes; see [Seeing the choice before a request](#seeing-the-choice-before-a-request). |
| `GET /amf/models/{id}` | One entry of that list, or `404`. |
| `GET /amf/config` | The draft of the config, or with `?live` the running config, as JSON or, with `Accept: application/yaml`, YAML; `GET /amf/config/<key>/<key>...` reads one node. For `server.adminApi.read`; see [Editing the config](#editing-the-config). |
| `PUT /amf/config` | Replaces the draft, or with a path, the node at it, or adds a key to a map. For `server.adminApi.write`. |
| `DELETE /amf/config/<key>/<key>...` | Removes the node at the path from the draft. For `server.adminApi.write`. |
| `POST /amf/config-rename/<key>/<key>...?to=<name>` | Gives the key at the path a new name in the draft, in its place. For `server.adminApi.write`. |
| `POST /amf/config-apply` | Puts the draft into service. For `server.adminApi.write`. |
| `POST /amf/config-load` | Replaces the draft with the files as they are on disk now, or with `?backup=<id>` with a backup, `-1` being the newest. For `server.adminApi.write`. |
| `POST /amf/config-revert` | Replaces the draft with the running config. For `server.adminApi.write`. |
| `POST /amf/config-save` | Writes the running config to its files, after a backup. For `server.adminApi.write`. |
| `POST /amf/backend-test/<name>` | Asks the draft's backend `<name>` for its models, with the address and key the draft gives it, so they can be checked before they are applied: `ok`, with the IDs in `models` or the backend's error in `error`. For `server.adminApi.write`. |
| `POST /amf/reload` | Reloads the config from its files, as `SIGHUP` does, into the running config and the draft; see [Reloading the config](#reloading-the-config). For `server.adminApi.write`. |
| `GET /amf/config-status` | Where the draft and the running config came from, whether each was edited, how the three copies compare, each copy's `ETag`, whether each file can be saved, which addresses wait for a restart, and, in `caller`, the caller's key name and whether it may change the config; with `?follow`, the status again each time it changes. For `server.adminApi.read`. |
| `GET /amf/config-anchors` | Each anchor in the draft, or with `?live` in the running config, with where it is defined and the paths that read it, by alias or by merge. For `server.adminApi.read`; see [Editing the config](#editing-the-config). |
| `GET /amf/schema` | Every key the config takes, with its type, default, allowed values and description, for the config and for an entry of each backend type and facade type. For `server.adminApi.read`. |
| `GET /amf/config-backups` | The backups of the files, newest first. For `server.adminApi.read`. |
| `GET /amf/logs` | The gateway's recent log lines, as JSON lines or stderr's text, and with `?follow` each new one as it is logged. For `server.adminApi.read`; see [Reading the log](#reading-the-log). |
| `GET /amf/ui/` | The [admin UI](#the-admin-ui). Needs no key to load, and signs in to the endpoints above; served while `server.adminApi` lists a reader or a writer. |
| `GET /health` | `{"status":"ok"}` while the gateway is up. Needs no API key and doesn't contact any backend. |

Model objects on `/v1/models` have the standard OpenAI fields, and also `current` if you turn on [`api.openAi.addCurrent`](#api); `api.anthropic.addCurrent` does the same for Anthropic's list.
The `/amf` endpoints belong to the gateway rather than to a client API, so they report what a model object has no place for.

### Replies and headers

A response from a backend is passed on with its status, content type and body, and a stream is relayed event by event.
A translated response keeps its status, with its body or stream translated back to the client's API.
Of the backend's other headers, only `Retry-After` is passed on, so a client refused with `429` or `503` knows when to try again; the rest describe the backend or the connection to it.
Responses from Open WebUI are assembled by the gateway from the chat it ran; see [Open WebUI](#open-webui).

The gateway adds its own headers:

| Header | Meaning |
|--------|---------|
| `X-Gateway-Target` | The model that was chosen, on every response where one was. Renamed by `server.targetHeader`. |
| `X-Gateway-Dropped` | The client's fields a translation left out; see [Dropped fields](#dropped-fields). |
| `X-Gateway-Estimated` | `true` on a token count the gateway estimated; see [Counting tokens](#counting-tokens). |
| `X-Gateway-Logs` | `streaming-only` on `/amf/logs` when `server.adminApi.logs.maxBytes` is `0`, so an empty reply isn't read as a quiet gateway. |
| `X-Gateway-Config` | On `GET`, `PUT` and `DELETE` of `/amf/config`, which copy of the config the response is about, with what `/amf/config-status` says of it: `draft; source=files; edited=true; live=false; saved=false` for a draft edited and not applied, `live; source=files; edited=false; saved=true` for a running config as the files hold it. |
| `ETag` | On the same responses, the tag of the node read or written, for `If-Match` and `If-None-Match`; see [Editing the config](#editing-the-config). |

### Status codes

The gateway's own errors use these codes:

| Status | Meaning |
|--------|---------|
| `400` | The body isn't a JSON object, or it repeats a key. Duplicate keys are rejected because the gateway patches the first occurrence while backends read the last, which would let a request slip values past the gateway's params. A translated request also gets `400` when it asks for something the backend's API has no counterpart for, and `/amf/logs` when a query parameter is wrong. |
| `401` | `server.apiKeys` is set, `unknownKeys` is `reject`, and the request has no matching key. |
| `403` | The caller may use the facade, but none of the backends its candidates are on, or the caller isn't in the `server.adminApi` list of an admin endpoint; see [Access](#access). |
| `404` | The requested model isn't a facade, the caller may not use it, its `protocols` list leaves out the request's protocol, the path doesn't exist, it is an admin endpoint whose `server.adminApi` list is left out, or a path under `/amf/config` names no node. |
| `405` | The path doesn't take this method. |
| `409` | An edit of the draft would change a value shared through a YAML anchor by way of one of its users, or a save was refused before it wrote anything: a file changed on disk since the gateway read it, or a file can't be saved. See [Editing the config](#editing-the-config). |
| `412` | An `If-Match` or `If-None-Match` on an edit, or an `If-Match` on an apply, doesn't hold for the copy it names. |
| `413` | The body is over 100 MiB. |
| `415` | A `PUT` to `/amf/config` has a `Content-Type` other than JSON or YAML. |
| `422` | `POST /amf/reload` or `/amf/config-apply` found the config wrong, so the running config stays, or an edit of the draft is wrong by itself, such as an unknown key. |
| `500` | `POST /amf/reload` couldn't read a config file, so the running config stays, or a save failed while writing, and put the files back. |
| `502` | The backend couldn't be reached or failed the request, no backend's state could be read, or no candidate's backend can serve the request's protocol. |
| `503` | No candidate is eligible. |
| `508` | Routing loop: the request has already passed through this facade of this gateway, e.g. via Open WebUI back to itself. |

Each error is in the shape of the client's API.
Under the Anthropic API's paths, a wrong path or method gets a JSON error in Anthropic's shape and needs no key, as Anthropic's own API answers one; everywhere else it gets a plain-text answer.

Once a stream has started, its status can't change.
If the backend fails mid-stream, the gateway sends a final error event and closes, so clients show an error instead of a silently cut-off reply.
For Chat Completions and completions that is a `data: {"error": {...}}` event with no `[DONE]`; for Messages it is an `error` event; for Responses it is an `error` event numbered after the events already sent, since Responses numbers every event.
If the backend sent an error event of its own in the client's protocol, that event is relayed instead.

## Commands

```
ai-model-facade init <config>     write a starting config with a new admin key, to finish in the admin UI
ai-model-facade serve <config>    run the gateway
ai-model-facade check <config>    validate the config and print each candidate's resolved params
                                  init, serve and check take --secrets <file> after the config,
                                  a secrets file merged into it
ai-model-facade health <config>   exit 0 if the gateway answers /health, 1 if not
ai-model-facade hash-key          print a new key and its hash for server.apiKeys
ai-model-facade hash-key --stdin  print the hash of a key read from standard input
ai-model-facade version           print the version, which the starting log line also reports
```

`serve` and `check` make the same checks; `check` fails on what `serve` only warns about.
See [Errors and warnings](#errors-and-warnings).
`serve` logs to standard error.

`init` writes a config that serves only the [admin UI](#the-admin-ui), for setting up a gateway from nothing: `server.listen` on `0.0.0.0:8088`, and a key named `admin` that `server.adminApi.write` lists.
It makes the key and prints it, and it is the only time the key is shown, since the files hold its hash: the secrets file, if `--secrets` names one, which it creates readable by its owner alone, else the config.
It never replaces a file; if either already exists, it writes nothing.
A config with no facades is an error, since such a gateway serves nothing, except when `server.adminApi.write` lists an admin who can add them, as this one does.

`hash-key` prints a key that starts with `amf-`, so a secret scanner can recognize one that leaks, and the `hash:` line to put in its `server.apiKeys` entry; see [Keys](#keys).

`health` only reads `server.listen` and `server.tls` from the config and contacts no backend; a wildcard address such as `0.0.0.0:8088` is checked on `127.0.0.1`.
Where `server.tls` serves HTTPS only, it checks over HTTPS, on `server.tls.listen` if that is set, and doesn't check the certificate, which doesn't cover the loopback address it calls.

On Ctrl+C or `SIGTERM`, `serve` stops accepting requests and gives those in flight up to 10 seconds to finish, then exits; a stream still running then is cut off.

### Serving HTTPS

The gateway serves HTTPS itself, from a certificate and key the config names, so clients can reach it over TLS without a proxy in front, and a browser treats the admin UI as a secure origin.
It serves HTTPS with HTTP/2, and plain HTTP with HTTP/1.1.
The smallest setup serves everything, client APIs, admin endpoints and admin UI, on one port:

```yaml
server:
  listen: 0.0.0.0:8443
  tls:
    cert: tls/fullchain.pem # relative to the config file's folder
    key: tls/privkey.pem
```

That port answers plain HTTP and HTTPS alike: every TLS connection starts with a byte no HTTP request starts with, and the gateway hands each connection to the right server by it.
`serve: https` turns plain HTTP into a `308` redirect to the same URL under `https://`, which keeps a `POST` a `POST`.
`tls.listen` puts HTTPS on an address of its own, leaving `listen` to plain HTTP; that address redirects a plain request to itself.

The certificate can come from anywhere that writes the two files: certbot, acme.sh, mkcert or a private CA.
A reload reads them again, but a renewal tool doesn't reload the gateway by itself, so give it a deploy hook that does, `kill -HUP <pid>` or `POST /amf/reload`.
A file that can't be read, or a key that isn't the certificate's, is an error at startup and fails a reload, which keeps the running config.

The admin side has a `tls` block of its own, `server.adminApi.tls`, and nothing in it falls back to `server.tls`; a certificate both use goes in an anchor under `vars:`.
With `server.adminApi.listen`, it serves HTTPS on that address, or on its own `tls.listen`.
Without it, the admin side's HTTPS shares `server.listen`, serving the admin endpoints and the admin UI only, and with `serve: https`, a plain request to an admin path there is redirected to it while the client APIs stay on plain HTTP:

```yaml
server:
  listen: 0.0.0.0:8088 # client APIs over plain HTTP
  adminApi:
    tls:
      cert: tls/fullchain.pem
      key: tls/privkey.pem
      serve: https     # the admin side over HTTPS only, on the same port
```

Two `tls` blocks can't serve HTTPS on the same address, since a connection gets one certificate; that is a startup error.
`listening` in the log names each HTTPS address, as `https` and `adminHttps`.

### Reloading the config

`serve` reloads its config without a restart, from the same files it started with: the config and the [secrets file](#secrets-file), but not the environment, which is fixed when the gateway starts.
The new config is loaded and validated in full first, and replaces the running one only if it has no errors; otherwise the running config stays.
Requests already in flight, including streams, finish on the config that accepted them.
Everything can change on reload, but a changed `server.listen`, `server.adminApi.listen` or `tls.listen` takes effect only on a restart, since those addresses are already bound: the reload takes the rest, the gateway goes on listening where it started, and the log line `restart needed` names the address waiting.
A reload does read `tls.cert` and `tls.key` again, so a renewed certificate reaches new connections without a restart.
`GET /amf/config-status` lists each such address in `restart`, with where the gateway listens, what the running config says, and whether the files hold it yet, which is when a restart takes it:

```json
"restart": [{"key": "server.listen", "listening": "127.0.0.1:8088", "running": "0.0.0.0:8088", "saved": true}]
```

A `server.adminApi.uiBasePath` of `/` that waits for `server.adminApi.listen` is listed there too, with the path the UI is at in `listening`.

Once the files hold a new `server.listen`, `health`, and so a Docker health check, probes that address, and reports the gateway unhealthy until it restarts.
An apply takes a changed address the same way, and says so in its `notes`, as a reload does.
Run `check` first to see what a reload would load.

A `SIGHUP` reloads it and logs the outcome:

```bash
kill -HUP <pid>
```

The [Installation](#installation) section gives the same for each service manager and for Docker.

`POST /amf/reload` does the same over HTTP, for a key in [`server.adminApi.write`](#access), and answers with the outcome, including the warnings that a `SIGHUP` only logs:

```bash
curl -X POST -H "Authorization: Bearer $ADMIN_KEY" http://127.0.0.1:8088/amf/reload
```

```json
{"reloaded":true,"models":2,"warnings":[],"notes":[]}
```

`models` is the number of facades now running, `warnings` the [checks against the backends](#errors-and-warnings) that failed, and `notes` what the config has that is likely a mistake.
A config with errors gets `422` and a config file that can't be read `500`, each with the error, and the running config stays.
The reply comes from the config that received the request, since the reload replaces it only for the requests after.
Windows has no `SIGHUP`, so this endpoint is the only way to reload there without a restart.

One reload runs at a time.
A reload asked for while another runs waits for it, then runs once for every request that arrived in the meantime, and each gets that reload's outcome.
It doesn't share the reload under way, which may have read the files before an edit that the request was sent for.
Each request is logged as `reload requested`, with its caller in `client`, and each reload once, as `config reloaded` or `config reload failed`, so requests that share a reload each have a line and the reload has one:

```
level=INFO msg="reload requested" client=alice
level=INFO msg="reload requested" client=<SIGHUP>
level=INFO msg="config reloaded" models=2
```

A reload asked for by `SIGHUP` is logged with the caller `<SIGHUP>`, which can't be a key's name, since a [name](#names) starts with a letter.

A reload replaces the [draft](#editing-the-config) too, and what is running, so it discards draft edits not applied and running changes not saved.
That is how an edit made on the host takes effect, so it is allowed; the reply then has `"discardedDraft": true` or `"discardedUnsaved": true`, and the log line the same.

### Editing the config

The admin endpoints edit the config over HTTP in steps, so an edit can be read back before it runs and run before it is kept.
The gateway holds three copies of the config, and each step copies one over another:

| Step | Copies | Over |
|------|--------|------|
| `PUT` and `DELETE` on `/amf/config`, `POST /amf/config-rename` | the request's change | the draft |
| `POST /amf/config-apply` | the draft | the running config |
| `POST /amf/config-revert` | the running config | the draft |
| `POST /amf/config-load` | the files as they are on disk now, or a backup | the draft |
| `POST /amf/config-save` | the running config | the files |
| `POST /amf/reload`, `SIGHUP` | the files | the running config and the draft |

There is one draft, shared by every admin, since it is what the next apply puts into service.
The draft and the running config live in memory, so a restart, like a reload, starts again from the files.
A save writes the running config, not the draft, so what reaches the files has already built and served.
So `config-revert` throws away draft edits not applied; `config-load` brings the files, or an earlier save, into the draft to read, edit and apply; and a reload takes the files as they are, running config and draft alike, with nothing to review.

The endpoints show the config as one document: the [secrets file](#secrets-file) is merged in, and nothing says which file holds a value.
`GET /amf/config` returns the draft, and `?live` the running config; a path reads one node, a key per segment, with a `/` inside a key escaped as `%2F`:

```bash
curl -H "Authorization: Bearer $ADMIN_KEY" http://127.0.0.1:8088/amf/config/models/assistant
```

A reply is JSON unless `Accept` asks for `application/yaml`.
YAML keeps the comments, anchors and aliases as the file has them; JSON has neither, so it shows each alias as the value of its anchor.
A secret is never shown: a key in `server.apiKeys` given as `key` is shown as its `hash`, and every `apiKey` and `keyMap` value as `<redacted>`, while a `${NAME}` is shown as written.

`PUT` with a path replaces the node there, or adds a key to the map that holds it, answering `201` for a key added and `200` for a node replaced; `PUT /amf/config` replaces the entire draft.
The body is JSON, with `Content-Type: application/json` or none, or YAML with `Content-Type: application/yaml`, and a YAML body may use the config's anchors, as a YAML read shows them; any other type is `415`, so name the type with curl, whose `-d` sends a form's.
A list is edited by sending the list wanted, since its order can carry its meaning, as a facade's `candidates` does; its items have no paths of their own.
`DELETE` with a path removes the node there.
A `PUT` or `DELETE` checks only what the change can get wrong by itself, such as an unknown key or a wrong type, and answers `422` for that; whether the config holds together, such as a facade naming a backend that was deleted, is checked at apply, so a change that spans several nodes can be made one node at a time.

```bash
curl -X PUT -H "Authorization: Bearer $ADMIN_KEY" -H "Content-Type: application/json" http://127.0.0.1:8088/amf/config/models/assistant/description -d '"Answers questions"'
curl -X POST -H "Authorization: Bearer $ADMIN_KEY" http://127.0.0.1:8088/amf/config-apply
curl -X POST -H "Authorization: Bearer $ADMIN_KEY" http://127.0.0.1:8088/amf/config-save
```

A value sent as `<redacted>` keeps the value already there, and a `server.apiKeys` entry sent as `GET` shows it keeps its key, so a `GET` followed by a `PUT` keeps every secret.
A new key sent as `key` is stored as its `hash`, so the key itself is never held.
A secret is saved in the file it came from; a new one goes to the secrets file, or, if the gateway has none, to the config in plaintext, which the reply's `notes` say.

A value shared through an anchor, such as an `*noThinking` alias in a facade's params, can't be edited by way of one of its users, since that would change every other user too; the edit answers `409` with where the anchor is defined.
Edit it there, or replace the alias itself to give that user a value of its own.
An edit of the node that defines an anchor, such as all of `vars`, keeps the anchor for its users: on the node that defines it again, in a YAML body, or on the node in its place, in a JSON body, which can't hold an anchor; leaving out an anchor something uses is `409`.

JSON has no anchors or comments, so a JSON `PUT` keeps each part of its body that reads the same as what it replaces as the file holds it: an alias stays an alias, a merge stays a merge, and comments stay where they are.
A `GET`'s JSON sent back with one value changed changes only that value, and a list item that moved is matched where it was.
A key renamed in a `PUT`'s body is a new entry, written without the old one's aliases and comments, so rename a key with `config-rename`, below.
A key a merge brings can be given a value of its own beside the merge, but not left out, since the merge would still bring it; that is `409`.
`GET /amf/config-anchors` lists each anchor with the paths that read it, in the paths `GET` shows, so a client can tell which values it can only edit at their anchor:

```json
{"anchors":[{"name":"noThinking","path":["vars","noThinking"],"users":[{"path":["models","assistant","params","openAiChat"],"via":"alias"}]}]}
```

`POST /amf/config-rename/<path>?to=<name>` renames a key, such as a facade, a backend or a keyMap entry, in its place: the value keeps its comments, anchors and aliases, and a secret stays in the file that holds it.
It is also the way to rename a keyMap entry, whose key a `PUT` can't send back as `<redacted>` under a new name.
Nothing that refers to the old name changes, so facades that name a renamed backend need the new name before the draft can be applied.
It takes `If-Match` with the node's `ETag`, which a rename doesn't change, and answers `409` for a name the map already has, or for a key a merge brings, which is renamed where the merge comes from.

```bash
curl -X POST -H "Authorization: Bearer $ADMIN_KEY" "http://127.0.0.1:8088/amf/config-rename/models/assistant?to=helper"
```

Every `GET` answers with an `ETag` for the node it read, and `PUT` and `DELETE` take `If-Match`, to change a node only if no one else has since, and `If-None-Match: *`, to add one only if it doesn't exist yet; each answers `412` when it doesn't hold.
Neither is required.
`POST /amf/config-apply` takes `If-Match` with the `ETag` of `GET /amf/config`, so an admin applies the draft they read.
`GET /amf/config-status` reports the gateway's version in `version`, and, for the draft and for the running config, where its content came from, in `source`: `files` for one read from the files, at startup, on a reload or by `config-load`; `backup:<id>` for one loaded from a backup; `api` for one sent entire by a `PUT` of the config itself.
`edited` says whether a path `PUT` or `DELETE` has changed it since, even if undone, and `live` and `saved` whether it holds what is running and what the files held when the gateway last read or wrote them; whether a file changed on disk since is that file's `changedOnDisk`.
Each copy keeps these as it moves: a revert gives the draft the running config's, and an apply gives the running config the draft's.
A save makes the running config's `files`, not edited, since it then holds what the files do, as after a reload; the draft, which a save doesn't touch, keeps its own.
The `X-Gateway-Config` header of each reply says the same of the copy it is about.

An apply builds the draft as a reload builds the files, under the same rules: a config with errors is `422` and the running config stays.
It also refuses a draft that leaves no key in `server.apiKeys` that `server.adminApi.write` allows, since nothing over HTTP could then change the config again.

A save writes only the files that differ from the running config.
It refuses with `409`, before it writes anything, a file that changed on disk since the gateway last read or wrote it, so an edit made on the host isn't overwritten unseen; reload to take that edit, `config-load` it to review it first, or save with `?force` to overwrite it.
A file `config-load` read counts as seen once the draft it gave is applied, edited or not, if the file hasn't changed again since, so a save after that needs no `?force`; files only loaded to look at, or edited again after the load, still count as changed.
Each file is written to a new file beside it, with the mode of the file it replaces, and renamed into place, so no file is ever half-written.
Before that, the save copies both files, whichever it changes, into a backup: a folder in `backups/` in the config's folder, named for the time of the save, such as `backups/20261118-140313/`, holding `config.yaml` and `secrets.yaml` whatever the files are called.
Each backup is then a whole config by itself, and renaming the files keeps their backups.
If a rename fails, the save puts back every file it already replaced from the backup, and answers `500`.
`backups/` and each backup are mode 0700 and a backup of the secrets file 0600, and a save keeps the newest [`server.adminApi.configBackups`](#server) of them.
`GET /amf/config-backups` lists them, and `POST /amf/config-load?backup=<id>` loads one into the draft, to apply and save like any edit; a backup's ID is the time of the save that replaced what it holds.
A backup can also be named by its place from the newest, `-1` for the newest and `-2` for the one before, so going back one save needs no listing; the reply names the ID it loaded, and an index past the oldest backup is `404`.
A backup made while the gateway's files were laid out differently, with a secrets file or without, has its secrets put where the gateway keeps them now: into the secrets file if the gateway was started with `--secrets`, else into the config, in plaintext; the reply's `notes` name each one moved.

Saving needs the gateway to create files in each file's folder, so a read-only mount, a folder owned by another user, or a file mounted into a container by itself, which can't be renamed over, makes that file unsaveable; mount its folder, writable by the gateway's user.
A save backs both files up first, so a `backups/` the gateway can't write makes every file unsaveable too.
`GET /amf/config-status` says, for each file, whether its folder and the file itself can be written, whether it is mounted by itself, whether it changed on disk, and why a save would refuse it, and the same of `backups/`:

```json
{"draft":{"source":"backup:20261118-140313","edited":true,"live":false,"saved":false,"etag":"\"5d1f0c9a2be47e6038a1c4f2\""},"live":{"source":"files","edited":false,"saved":true,"etag":"\"a07e3b18c5d2946f1e0b7d33\""},"files":[{"role":"config","path":"/config/config.yaml","changedOnDisk":false,"folderWritable":true,"fileWritable":true,"mountedAlone":false,"saveable":true}],"backups":{"path":"/config/backups","writable":true,"keep":10}}
```

`etag` is each copy's `ETag`, as `GET /amf/config` and `GET /amf/config?live` give it, so a client can tell from the status alone whether a copy changed and needs reading again.
`?follow` streams the status as server-sent events, so a client watching for changes, such as the [admin UI](#the-admin-ui), needs no polling:

```bash
curl -N -H "Authorization: Bearer $ADMIN_KEY" "http://127.0.0.1:8088/amf/config-status?follow"
```

The first event is the status as `GET` gives it, `caller` included, and each later one the status again after a change.
A change made through the gateway is sent at once: an edit, a rename, an apply, a revert, a load, a save or a reload.
A change made around it, such as an edit to the files on the host, is found by a check of the files every 2 seconds, which the gateway makes once for all the streams open, and only while one is.
An event is sent only if it differs from the last one that stream sent, and keep-alives and `event: end` work as on the [log's stream](#reading-the-log), for a caller no longer allowed to read the config, or a gateway shutting down.

The log lines `draft edited`, `draft applied`, `draft reverted`, `draft loaded`, `config saved` and `backend tested` name the admin key in `client`, as a request's lines name its caller, and `draft edited` names what it changed in `key`, such as `models.task.description`.

### Reading the log

`GET /amf/logs` reads the gateway's log over HTTP, so it can be watched without a shell on the host, for a key in [`server.adminApi.read`](#access).
The gateway keeps a copy of its recent lines in memory, beside the stderr it always writes; stderr stays the log that lasts, and a restart starts the copy empty.
The copy keeps lines from [`server.adminApi.logs.level`](#server), which may be below `logging.level`, so debug lines can be read here while stderr doesn't show them, up to `server.adminApi.logs.maxBytes`.
Past that size the oldest lines are dropped, but the newest is always kept, so the last line logged can be read even if everything else has stopped.
With no admin list for `read` or `write`, the gateway keeps no copy at all.

Each line is a JSON object, the same fields stderr shows, unless `?format=text` or `Accept: text/plain` asks for stderr's own text lines:

```bash
curl -H "Authorization: Bearer $ADMIN_KEY" "http://127.0.0.1:8088/amf/logs?level=warning&since=10m"
```

```json
{"time":"2026-11-20T09:30:12.418-05:00","level":"WARN","msg":"request rejected","path":"/v1/chat/completions","status":401,"client":"unknown","fingerprint":"9f2c41d0","error":"invalid or missing API key"}
```

`?level=` keeps lines at that level or above, `?since=` those logged at or after a time, such as `2026-11-20T09:30:00Z`, or within a duration back from now, such as `10m`, and `?limit=` the newest that many.

`?follow` sends the lines selected, then each new one as it is logged, as server-sent events, one line per `data:` event, until the client leaves:

```bash
curl -N -H "Authorization: Bearer $ADMIN_KEY" "http://127.0.0.1:8088/amf/logs?follow&format=text&limit=20"
```

A stream that falls behind loses lines rather than holding up the gateway: it keeps 256 lines for a reader that hasn't taken them, and an `event: dropped` with `{"dropped": N}` comes before the next line it gets.
Every 30 seconds with nothing to send, a stream sends a comment, so a proxy keeps the connection open.
A stream ends with an `event: end` that gives the reason: when a reload or an apply leaves the caller no longer allowed to read the log, when no admin list remains, and when the gateway shuts down.

With `server.adminApi.logs.maxBytes: 0` the gateway keeps no history: a read answers empty, with `X-Gateway-Logs: streaming-only`, and `?follow` sends only new lines.
It then takes no line at all while no stream is open, so logging costs what it would without the endpoint.

### The admin UI

The gateway serves a page for editing its config and watching its log from a browser, at `/amf/ui/` on the address the admin endpoints listen on:

```
http://127.0.0.1:8088/amf/ui/
```

It is built into the binary, with nothing to install or build, and does everything through the admin endpoints above, so it can do what a key can do over HTTP and no more.
A gateway can be set up from nothing this way: [`init`](#commands) writes a config with an admin key and no backend or facade, which the UI then fills in.
Sign in with a key that [`server.adminApi`](#server) lists: a key in `write` edits, applies and saves; a key only in `read` sees everything with every control off.
The page itself holds no secret, so it loads without a key, and only while `server.adminApi` lists a reader or a writer; otherwise it is `404`, as the endpoints are.
The key stays in the browser tab, or with **Stay signed in** in the browser until **Sign out**, and is sent as a bearer key, never as a cookie, so no other site can make the browser use it.

The page shows the config as a tree on the left, Server, Backends and Models, with each facade's candidates under it, and the sheet of what is selected on the right:

- **The Server sheet** holds what applies to the gateway as a whole: its address, the client keys and groups, who may use the admin API, logging, the files and their backups, the client APIs and the Responses conversations. A client's name and key can be edited in place, and the button beside each key makes a new one; a key is hashed in the browser and only its hash is sent, so the gateway never holds it, and the page keeps it until the draft is applied, to be given to its client.
Every field that holds a key shows it as dots, with a button at its end that shows it.
A group's name is edited in place too, and a rename of either leaves the places that name the old name as they are, which the gateway refuses to apply: a note at the bottom of the card lists every name used that no key or group has, and, for one renamed on the page, offers to give every place the new name.
- **Backends** and **Models** list their entries, to add, delete, rename and reorder; the order of the facades is the order of the model lists clients read.
- **A backend, facade or candidate** has a sheet of its keys, built from [`GET /amf/schema`](#api-reference), each with its default and what it does. A facade's sheet lists its candidates in order, with where a request would go now, and a candidate's state on its backend; the tree marks the same with a dot.
A backend's **Test** checks its address and key before they are applied: it sends any field not sent yet, asks the backend for its models as the draft has it, and shows the backend's answer while the sheet is open, marked out of date while its `type`, `baseUrl` or `apiKey` differs from what was tested.

Each change goes into the draft as a `PUT` does, half a second after typing in a field stops, on Enter, or when the field is left, and the actions below first send anything not sent yet, and the bar at the top says how the draft, the running config and the files compare, as `/amf/config-status` does.
A **restart needed** pill means the running config names an address the gateway doesn't listen on yet; it, and **can't save**, show their details on hover or on a click.
The page follows `/amf/config-status?follow` and `/amf/models?follow`, and reads each on a timer instead only while it can't follow the stream.
While it can't read the status either way, the bar shows only **can't reach the gateway**, since the other pills would be out of date, and the page tries again after 1 second, then twice as long each time, up to 30 seconds; the pills come back once it reads the status again.
Once the gateway runs another build than the page was loaded from, such as after an upgrade, a **new version: reload** pill reloads the page, so it matches the gateway it talks to.
**Diff** shows what applying the draft would change, **Apply** puts it into service, **Revert** throws its edits away, and **Save** writes the running config to the files; the **...** menu loads the files on disk or a backup into the draft, or reloads the files as `SIGHUP` does.
See [Editing the config](#editing-the-config) for what each step does.

A value shared through an anchor is marked with the anchor's name, and stays read-only on its users' sheets until it is given a value of its own; a key a merge brings is marked too, and setting it overrides the merge for that entry alone.
**&vars**, beside each sheet's **YAML** view, edits `vars`, where the anchors are defined, beside a list of the values that read each one.
**YAML** edits the selected node as the files hold it, comments and anchors included.

**Log** opens the gateway's log, followed as it grows, as `GET /amf/logs?follow` reads it, filtered by level and text: below the sheet at a height it can be dragged to, or in place of it.

Each selection is in the page's address, so the browser's back and forward buttons step through what was shown, and a link or a reload opens it again.
On a phone, the tree slides in from the left with the button at the top left and closes once something is picked, and the log takes the entire screen.
The bar's buttons and the sheet's name row move out of the way as the sheet scrolls down, and back as soon as it scrolls up.

The page can be installed as an app, with its own window and its own icon in the dock, launcher or home screen: in Chrome or Edge, with **Install** in the address bar or the menu, and on an iPhone or iPad, with Safari's **Add to Home Screen**.
A browser offers that only on a secure origin, so serve the page over [HTTPS](#serving-https), or open it on `localhost`.
The app is the same page, with the same sign-in, and it reloads itself as the page does; nothing works offline, since everything it shows comes from the gateway.

To keep the admin side off a network the client APIs face, give it an address of its own with [`server.adminApi.listen`](#server): the admin endpoints and the page then answer there and nowhere else.
[`server.adminApi.uiBasePath`](#server) moves the page, such as to the root of that address with `/`.

## Upgrading

[CHANGELOG.md](CHANGELOG.md) lists every release's changes, and, under **Changed** and **Removed**, what a config written for the release before it has to change.

The admin Web UI, new in 0.4.0, saves drafts and backups to the config folder.
To enable configuration changes via the Web UI, older Docker installations should switch from mounting the file to mounting the folder and enable write access.
The [Installation](#installation) sections have the updated setup for [Docker](#docker), [Linux](#linux), [macOS](#macos) and [Windows](#windows).

Without a secrets file, keys added in the Web UI are saved to the config in plaintext.
Older installations should create a [secrets file](#secrets-file), move their keys into it by hand, and start the gateway with `--secrets`, as the Installation sections show.
