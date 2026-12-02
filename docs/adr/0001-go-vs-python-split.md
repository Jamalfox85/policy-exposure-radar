# 1. Go/Python split and how the two sides communicate

## Status

Accepted (2026-12-01)

## Context

Policy Exposure Radar has two kinds of work:

- **I/O-heavy, long-running services.** Rate-limited sync jobs against EDGAR
  (max 10 requests/second, declared User-Agent) and Congress.gov (5,000
  requests/hour), a public read API, an MCP server, and alert delivery. These
  need concurrency, predictable memory use, small deployable binaries and
  careful rate limiting.
- **ML and LLM work.** 10-K and bill XML parsing, topic tagging with
  structured outputs, embeddings, the LangGraph linking pipeline and chat
  agent, evals with LangSmith, and LoRA fine-tuning. The libraries for all of
  this (LangGraph, LangSmith, Pydantic, the Anthropic and OpenAI SDKs,
  Hugging Face/PEFT) are Python-first.

One language can't do both well. Go's LLM and ML ecosystem is thin, and
Python's concurrency and deployment story is weaker for rate-limited
long-running I/O.

Splitting by language creates a boundary, and the boundary is the real
decision. Data has to cross it in both directions:

- Go ingestion produces raw documents that the Python pipeline consumes.
- The Python pipeline produces links and evidence that the Go API serves.
- The Python chat agent needs to call the radar's read tools.

The options we considered for how the two sides communicate:

1. **Direct service calls (HTTP/gRPC) between Go and Python for everything.**
   Familiar, but it couples deploys and availability. If the Python service
   is down, ingestion stalls. Every interface needs a client, a server and
   versioning.
2. **Storage and queues only, with no shared database.** Strong isolation, but
   the Go API would then need its own copy of the links and evidence that
   Python produces. That adds a sync job and a second source of truth.
3. **Shared storage (S3 + MySQL) with single-writer ownership, plus queues
   between pipeline stages.** Each side reads what the other wrote, but every
   table and object prefix has exactly one writer. Stages hand off through
   queue messages that carry IDs, not content.

## Decision

We split by language as follows, and use **option 3** for communication.

### Ownership

| Area | Language | Repo folder |
| --- | --- | --- |
| EDGAR and Congress.gov ingestion, sync state, scheduling | Go | `ingest/` |
| Public API, MCP server, alert delivery | Go | `api/` |
| Parsing, chunking, tagging, embeddings, LangGraph linking pipeline and chat agent | Python | `pipeline/` |
| Eval harness and gold set | Python | `evals/` |
| Fine-tuning | Python | `finetune/` |
| Web app | TypeScript (React) | `web/` |
| Infrastructure | Terraform | `infra/` |

### Communication rules

1. **The batch pipeline never calls across the boundary directly.** Go
   ingestion and the Python pipeline communicate only through S3, MySQL and
   queue messages.
2. **Raw documents live in S3, written only by Go ingestion.** Object keys are
   deterministic and immutable (for example, by CIK and accession number, or
   by bill ID and version code), so a re-run never overwrites or duplicates.
3. **Every MySQL table has exactly one writer.**
   - Go ingestion writes source metadata and sync state (companies, filings,
     bills, bill versions, sync checkpoints).
   - The Python pipeline writes derived data (sections, chunks, topics, links,
     evidence, and the versions that produced them).
   - The Go API writes user-owned data (watchlists, alert state).
   - Anyone may read any table.
4. **Pinecone is owned by Python.** Only the Python pipeline writes vectors
   and runs embedding queries. If the Go API needs semantic search, it goes
   through Python rather than embedding queries itself, so there's one
   embedding model in one place.
5. **The schema is the contract.** Schema changes are plain SQL migrations in
   one migrations folder, applied by one tool. Neither language's ORM generates
   or alters the schema. The migration tool and folder are chosen in Chunk 0.4.
6. **Queue messages carry references, not content.** A message says "filing
   X is ready" or "bill Y has a new version", with IDs and S3 keys. Message
   schemas are versioned, and consumers ignore unknown fields.
7. **The only synchronous cross-language calls are on the user-facing path.**
   The Python chat agent calls the Go API over HTTP to use the radar's read
   tools (the same tools the MCP server exposes). How the React app reaches
   the chat agent (directly, or proxied through the Go API) is decided in its
   own ADR in Chunk 6.3.

## Consequences

**Easier**

- Each language does what it's best at, and each side deploys and scales on
  its own. A Python outage stops processing but not ingestion or the API.
- Re-runs are safe by construction. Immutable S3 keys, single-writer tables
  and ID-only messages make idempotency (a project ground rule) the default.
- Debugging a stage means looking at stored data and a message, not
  reconstructing a chain of live service calls.
- Single-writer ownership makes "which code produced this row?" answerable,
  which supports recording the bill version, filing, taxonomy, prompt and
  model behind every link.

**Harder**

- **Schema changes need agreement from both sides.** A column Python adds to
  `links` can break the Go API's queries. Both sides need tests against the
  real schema, and the migration folder becomes a shared hotspot.
- **Two toolchains.** Two dependency systems, two linters and two test
  runners. `task check` hides this locally, but CI and Docker builds pay for it.
- **Types are defined twice.** A link is a Go struct and a Pydantic model.
  They can drift apart without either side noticing. Contract tests or
  generated types may be needed later.
- **End-to-end tracing has to cross the boundary.** Trace context must travel
  in queue messages and HTTP headers (Chunk 8.1) or traces break at every
  handoff.

**Giving up**

- Strict service isolation (option 2). Sharing a database couples Go and
  Python at the schema level. We accept that in exchange for one source of
  truth for links and evidence.
- Sharing code across the boundary. Rate-limit logic, ID formats and
  validation rules may need to exist in both languages.

## Open questions

- **Queue technology.** The project overview lists both "Redis (cache, job
  queue)" and "SQS between stages". This ADR only requires a queue; pick SQS
  or Redis, and the local-development equivalent, in Phase 5.
