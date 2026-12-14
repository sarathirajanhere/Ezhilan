# Ezhilan

An agent harness built to fix what Claude Code, Codex CLI, and friends get wrong — the harness layer between the model and your terminal.

## The problem with current tools

| Issue | Claude Code | Codex CLI | Ezhilan (target) |
|-------|-------------|-----------|------------------|
| Context thrashing above ~200–300k | Yes | Partial | Explicit context budget + selective summarization |
| Subagent loops / black boxes | Yes | Yes | Subagent context inspector + checkpoint notes before respawn |
| No tool-execution inspection | Limited | No | Expandable tool-call/output viewer |
| No native edit tool | Yes | No | Read/write/multi-edit with read-before-write enforcement |
| No persistent shell / fullscreen | Partial | No | Persistent PTY shell + fullscreen toggle |
| Approval bugs / mid-run stops | Some | Yes | Granular approval policies, lossless resume |
| Opaque model behavior | Some | Partial | Togglable thinking traces + per-turn cost meter |

## Design principles

- **Go native**: single binary, CLI + TUI, cross-platform.
- **Model-agnostic**: Anthropic, OpenAI, Gemini, OpenRouter, local Ollama/vLLM — no vendor lock-in.
- **Durable by design**: every chat, turn, and tool call logged as JSONL as it happens; crash-safe; never re-runs a command or edit on its own.
- **Isolated worktrees**: one task = one branch, own ports/DB, main checkout untouched until verified.
- **Extensible**: MCP servers (stdio/HTTP/SSE), custom agents, slash commands, lifecycle hooks.

## Status: Phase 4 (complete & verified)

- **CLI**: `ezhilan --cmd version | init | run | resume --session <id>`
- **LLM providers**: OpenAI-compatible (OpenAI, OpenRouter, Ollama, vLLM) + Anthropic, stdlib HTTP, tool-calling on both
- **Tools**: `read_file`, `write_file`, `multi_edit` (atomic), `shell` (persistent pipe-based session)
- **MCP client**: stdio JSON-RPC client + HTTP/SSE client, initialize handshake, `tools/list`, `tools/call` (30s timeout)
- **MCP bridge**: namespaced MCP tools (e.g. `filesystem/read_file`) exposed to the provider as native tools; auto-detect servers from `.ezhilan/config/servers.json`; supports both stdio and HTTP/SSE transports
- **Subagents**: spawn with `/subagent <name>`, each with its own 30k token context budget; list with `/agents`, inspect context with `/subcontext <id>`, terminate with `/subkill <id>`. Subagents cannot spawn their own subagents (fan-out cap = 1), preventing runaway subagent loops.
- **Token/cost meter**: cumulative input/output tokens and estimated USD cost shown in the TUI header (updated every provider response)
- **Tool-calling loop**: provider requests tool calls → TUI executes (native or MCP) → results fed back → repeats (max 10 iterations)
- **TUI**: bubbletea chat interface with message history, tool-result rendering, session id display, header shows provider, token usage, active subagent count
- **Session persistence**: JSONL transcript under `.ezhilan/sessions/<id>.jsonl`, append-only (no duplication), loadable via `session.Load`
- **Checkpoints / undo**: auto-checkpoint before every file write/edit; `/undo` restores the most recent checkpoint
- **Isolated worktrees**: `git worktree` per task, verify command in isolation, merge-or-discard workflow
- **Provider selection**: `OPENAI_API_KEY` or `ANTHROPIC_API_KEY` auto-detected
- **Context management**: sliding window with auto-summarization, selective context retrieval by keyword relevance
- **Self-healing**: retry with exponential backoff + jitter, circuit breaker (closed/open/half-open), provider failover (OpenAI↔Anthropic), rate limiting per provider
- **Research**: web documentation fetching (`/research <topic>`), GitHub repository analysis (`/research-github <url>`), key findings extraction
- **Subagent negotiation**: `/negotiate <topic>`, `/negotiations`, `/negotiate-msg <id> <msg>` — provider-independent agent discussion protocol
- **Parallel execution**: `/parallel <cmd1> || <cmd2> || ...` — dependency-aware concurrent command execution
- **Agent Skill Factory**: extract reusable workflows from sessions (`/skills`, `/skills-search`, `/skills-suggest`, `/skills-use`, `/skills-validate`)
- **Benchmark Laboratory**: standard coding benchmarks (`/benchmarks`, `/benchmark-run <id>`, `/benchmark-results`, `/benchmark-compare <a> <b>`)

## Subagent commands (TUI)

```
/subagent <name>   spawn a new subagent with a 30k token context budget
/agents            list all subagents with status, tokens, tool calls
/subcontext <id>   inspect a subagent's context window
/subkill <id>      terminate a subagent
/undo              restore the most recent file-write checkpoint
/research <topic>  research a topic via web documentation
/research-github <url>  research a GitHub repository
/skills            list all skills with status
/skills-search <q>   search skills by name/description/tags
/skills-suggest <obj>  suggest skills for an objective
/skills-use <id> <s/f>   record skill usage
/skills-validate <id>  validate a skill
/benchmarks        list all benchmarks
/benchmark-run <id>   run a benchmark
/benchmark-results   list all benchmark results
/benchmark-compare <a> <b>   compare two models
/debug <output>    analyze errors with root cause + fix suggestions
/sec-scan          scan for secrets, dangerous commands, permissions
/sec-findings        list security findings by severity
/negotiate <topic>   create a negotiation session
/negotiations        list open negotiation sessions
/negotiate-msg <id> <msg>  post to a negotiation session
/parallel <c1> || <c2> || ...   run commands in parallel
/plan <objective>    spawn a new subagent with a 30k token context budget
/tasks               list plan tasks with status
/revise <id> <reason>  revise a failed task
/repo-index          re-index repository
/repo-search <q>     search symbols
/remember <type> <title> <content>   add to project memory
/memory <q>            search project memory
/permissions           list permission rules
/verify, /test, /build, /lint   run verification
/undo              restore the most recent file-write checkpoint
/retry               test retry with backoff
/circuit             show circuit breaker state
/failover            show provider failover status
/ratelimit           show rate limit token status
```

Subagents get checkpoint notes before respawn and are blocked when their context budget is exceeded — addressing the subagent loop / context thrashing problem that affects Claude Code and Codex CLI.

## MCP server configuration

Create `.ezhilan/config/servers.json`:

```json
{
  "servers": [
    {
      "name": "filesystem",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/home/sarathirajan"]
    },
    {
      "name": "remote-server",
      "url": "http://localhost:8080/sse"
    }
  ]
}
```

Ezhilan namespaces MCP tools with the server name (e.g. `filesystem/read_file`) and makes them available to the model alongside native tools. Both stdio (`command` + `args`) and HTTP+SSE (`url`) transports are supported.

## Commands

### One-command install

```bash
# After creating your GitHub repo and pushing Ezhilan there:
curl -fsSL https://raw.githubusercontent.com/sarathirajanhere/Ezhilan/main/install.sh | sh

# Or build manually
cd /home/sarathirajan/Ezhilan
go build -o /usr/local/bin/ezhilan ./cmd/ezhilan
```

### Interactive setup (first run)

```bash
ezhilan setup
```

Ezhilan will ask for:
1. **LLM provider** — openai, anthropic, openrouter, or ollama
2. **Model name** — e.g. `gpt-4o`, `claude-3-5-sonnet`, `llama3.1`
3. **API base URL** — for OpenRouter or Ollama (optional for OpenAI/Anthropic)
4. **API key** — stored in `~/.ezhilan/config/.env` (chmod 600, never shared)
5. **Approval policy** — `auto`, `read` (default), or `all`
6. **Cost budget** — max USD per session
7. **Context budget** — per-agent token limit

Then source the secrets and run:

```bash
source ~/.ezhilan/config/.env
cd /path/to/your/project
ezhilan run
```

### Core commands

```bash
go run ./cmd/ezhilan --cmd version
go run ./cmd/ezhilan --cmd init
go run ./cmd/ezhilan --cmd run
go run ./cmd/ezhilan --cmd resume --session <id>
go run ./cmd/ezhilan --cmd dashboard
go run ./cmd/ezhilan --cmd setup
```

Set an API key before running:
```bash
export OPENAI_API_KEY=sk-...
go run ./cmd/ezhilan --cmd run
```

## License

MIT
