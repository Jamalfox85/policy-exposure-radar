# Policy Exposure Radar

Policy Exposure Radar links bills moving through the U.S. Congress to the
public companies they could affect. Every link comes with evidence: a citation
to the relevant bill section and to the passage in the company's own SEC
filing (10-K) that discusses the same subject.

> **Not investment advice.** This project describes how legislation relates to
> what companies disclose in their public filings. It does not predict stock
> prices or recommend any trade.

**Status:** early development (Phase 0: foundations). Scope for v1 is 30
large-cap technology companies and 1,299 technology-related bills from the
119th Congress. See [ADR 0002](docs/adr/0002-v1-scope.md) and
[`scope/`](scope/).

## How it works

1. **Ingest (Go).** Sync bills and their text versions from the
   [Congress.gov API](https://api.congress.gov/) and 10-K filings from
   [SEC EDGAR](https://www.sec.gov/search-filings/edgar-application-programming-interfaces),
   within each source's rate limits.
2. **Process (Python).** Split bills and 10-Ks into sections, tag them with a
   topic taxonomy, and embed them for retrieval.
3. **Link (Python, LangGraph).** For each bill, retrieve candidate companies,
   label each link as direct, indirect or speculative with a one-line reason,
   and drop any link whose citations fail a deterministic check.
4. **Serve (Go and React).** A public API, an MCP server and a web app show
   each link with its evidence.

How the Go and Python sides divide the work and communicate is described in
[ADR 0001](docs/adr/0001-go-vs-python-split.md).

## Repository layout

| Folder | Language | Contents |
| --- | --- | --- |
| `ingest/` | Go | EDGAR and Congress.gov sync jobs |
| `api/` | Go | Public API and MCP server |
| `pipeline/` | Python | Parsing, tagging, embeddings, LangGraph pipeline and agent |
| `evals/` | Python | Gold set and eval harness |
| `finetune/` | Python | Fine-tuning experiments |
| `web/` | TypeScript | React app |
| `infra/` | Terraform | AWS infrastructure |
| `scope/` | JSON | v1 company universe and bill scope |
| `docs/adr/` | Markdown | Architecture decision records |

## Development

### Prerequisites

| Tool | Version | Install |
| --- | --- | --- |
| Go | 1.26 | `brew install go` |
| uv | 0.12+ | `brew install uv` |
| Node.js | 22.12+ | `nvm install 22` |
| Task | 3.x | `brew install go-task` |
| golangci-lint | 2.15.0 | `brew install golangci-lint` |

Python 3.13, Ruff, mypy and pytest are installed by uv from
`pipeline/uv.lock`. Prettier, oxlint, TypeScript and Vitest are installed by
npm from `web/package-lock.json`.

### Setup

```sh
task setup
```

### Common commands

| Command | What it does |
| --- | --- |
| `task check` | Lint, format-check, type-check and test every part of the repo. CI runs the same command. |
| `task fmt` | Format all code (rewrites files) |
| `task lint` | Format checks, linters and type checks only |
| `task test` | All test suites only |
| `task --list` | Every task, including per-language ones such as `go:test` or `py:lint` |

## Architecture decisions

Significant design choices are recorded as ADRs in [`docs/adr/`](docs/adr/).
