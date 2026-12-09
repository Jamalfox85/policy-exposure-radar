# 2. v1 scope: company universe and bill scope

## Status

Accepted (2026-12-08)

## Context

v1 has to be small enough to check by hand (tens of companies, not
hundreds), yet varied enough that one bill produces direct links, indirect
links and clear non-links. The gold set (Chunk 3.2) and every ranking metric
depend on that variety. The flagship example in the project overview is a chip
export-control bill: chipmakers as direct, cloud providers as indirect.

Both halves of the scope need a rule that can be re-run, not just a list,
because later outputs record the versions that produced them and the scope is
one of those versions.

### Company universe: options considered

1. **SIC codes only.** Rebuildable from EDGAR, but SIC codes are assigned once
   and go stale. Amazon is 5961 (catalog retail), Netflix is 7841 (video tape
   rental), Qualcomm is 3663 (broadcasting equipment), and ASML is 3559
   (industrial machinery).
2. **An index's tech sector (e.g. S&P 500 Information Technology).** GICS data
   is licensed, and GICS puts Alphabet and Meta in Communication Services and
   Amazon in Consumer Discretionary. Scraped constituent lists aren't
   reproducible.
3. **Hand-picked.** Easy to check, hard to defend without a written rule.
4. **SIC allow-list plus named exceptions (chosen).** Mostly mechanical, with a
   short, explicit list of judgment calls, each with a reason.

### Bill scope: options considered

Measured against govinfo's BILLSTATUS bulk data for the 119th Congress
(20,371 bills and resolutions, snapshot 2026-12-09 UTC):

| Rule | In scope | Enacted | Notes |
| --- | --- | --- | --- |
| Policy area "Science, Technology, Communications" only | 621 | few (4 on 2026-12-03) | Misses export-control, antitrust and kids'-safety bills filed under other policy areas |
| Policy area **or** 10 core subject terms (chosen) | 1,299 | 31 | Count grows as subject terms are added |
| Policy area or 16 broad subject terms | ~1,375 (2026-12-03) | n/a | Adds intellectual property, supply chain, satellites: more noise |

Two facts shape the choice:

- **Subject terms arrive late.** Congressional Research Service (CRS) staff
  add legislative subject terms weeks or months after a bill is introduced.
  On 2026-12-09, 15,167 of 20,371 bills (74%) had none, while 99% had a policy
  area.
- **The 119th Congress ends on 2027-01-03.** Bills that haven't been enacted
  expire, and the 120th Congress starts with none.

Also considered: an LLM classifier for "is this bill tech-related". Rejected
for v1: it would need its own eval set, and a metadata rule is reproducible and
explainable.

## Decision

### Company universe v1: 30 companies

Defined in [`scope/companies.json`](../../scope/companies.json), which is the
source of truth for the list. The rule:

- Files **10-K** (not 20-F), with at least **two 10-Ks** on EDGAR (Chunk 1.2
  needs the latest two).
- SEC SIC code in the allow-list: 3570–3579 (computer equipment), 3661–3669
  (communications equipment), 3674 (semiconductors), 4812–4813 (telephone),
  4841 (cable), 7370–7374 (software and data processing).
- Hand-picked to about 30 well-known large caps, spread across four groups so
  that one bill can produce direct, indirect and non-links:

| Group | Count | Companies |
| --- | --- | --- |
| Semiconductors | 6 | NVDA, AMD, INTC, MU, AMAT, QCOM |
| Software and cloud | 7 | MSFT, ORCL, CRM, ADBE, PLTR, CRWD, NOW |
| Internet platforms | 7 | GOOGL, META, SNAP, PINS, RDDT, AMZN\*, NFLX\* |
| Hardware and telecom | 10 | AAPL, DELL, HPE, CSCO, ANET, T, VZ, TMUS, CMCSA, CHTR |

\* Named exceptions: their SIC codes (5961, 7841) describe businesses they've
left behind.

- **Keyed by CIK, not ticker.** Tickers change (FB became META), and one CIK
  can carry several tickers (GOOGL and GOOG; T has preferred-share tickers).
- **Excluded, with reasons recorded in the file:** TSLA (autos), UBER
  (business services; gig-work bills are labor policy), TSM and ASML (file
  20-Fs, not 10-Ks).

### Bill scope v1: 1,299 bills (snapshot 2026-12-09)

Defined in [`scope/bills-rule.json`](../../scope/bills-rule.json). The
generated list is [`scope/bills-119.json`](../../scope/bills-119.json).

- **Congress:** the 119th only, as a corpus that stops changing once the
  Congress ends. The 120th is added later through incremental sync, for the
  live demo and alerts (Phase 7), under a new rule version.
- **Bill types:** all eight: HR, S, HJRES, SJRES, HRES, SRES, HCONRES,
  SCONRES. Joint resolutions include Congressional Review Act resolutions that
  overturn agency rules. Simple and concurrent resolutions are non-binding,
  but they're kept so the corpus is complete; expect them to be mostly hard
  negatives.
- **Tech-related means:** policy area is "Science, Technology, Communications",
  **or** the bill has any of these 10 subject terms:
  - Advanced technology and technological innovations
  - Broadcasting, cable, digital technologies
  - Competition and antitrust
  - Computer security and identity theft
  - Computers and information technology
  - Data collection, sharing, protection
  - Internet, web applications, social media
  - Radio spectrum allocation
  - Right of privacy
  - Telephone and wireless communication

Snapshot counts on 2026-12-09:

| Measure | Count |
| --- | --- |
| In scope | 1,299 |
| Matched by policy area | 621 |
| Added by subject terms only | 678 |
| Can become law (HR, S, HJRES, SJRES) | 1,215 |
| Simple and concurrent resolutions | 84 |
| Text versions | 2,092 |
| Enacted | 31 |

### Sources

- **Bills:** govinfo's BILLSTATUS bulk files for the backfill (8 downloads,
  about 56 MB for the whole Congress). The Congress.gov API is used for daily
  incremental sync (Chunk 1.3). Fetching the same metadata through the API
  would take about 6,500 requests, more than the 5,000/hour limit. This adds
  govinfo as a second source; both are read by Go ingestion, as ADR 0001
  requires.
- **Companies:** EDGAR's submissions API, within 10 requests/second and with
  the declared User-Agent.

### How each list is rebuilt

| Command | What it does |
| --- | --- |
| `task scope:bills` | Downloads the bulk files into `.cache/scope/` (git-ignored; `-- -refresh` forces a fresh download), applies the rule, and writes `scope/bills-119.json` with counts, the SHA-256 and UTC download date of each source file, and a snapshot date taken from the oldest download (not the run date, since cached files can be old). Same inputs give a byte-identical file. |
| `task scope:companies` | Checks every company against live EDGAR data (name, SIC, ticker, 10-K count) and exits non-zero on any drift. It doesn't rewrite the file: membership is a reviewed decision, not a generated one. |

### Versioning

Each file carries a version (`v1`). Changing the rule (a new subject term, a
new SIC range, adding or removing a company) means a new version and an update
to this ADR. Re-running the same rule on newer data only changes the snapshot.
Outputs built on the scope (gold set, links) record the scope version they
used.

## Consequences

**Easier**

- "30 companies, 1,299 bills" is reproducible with two commands, and each
  inclusion has a written reason an interviewer can check.
- The 119th Congress corpus stops changing after 2027-01-03, so the gold set
  and evals are built on a fixed set of bills.
- The govinfo backfill keeps Chunk 1.3's full sync well within the
  Congress.gov limit.

**Harder**

- **The bill count drifts until subject terms catch up.** The rule is
  deterministic, but its input isn't: bills enter scope as CRS adds subject
  terms, sometimes months after introduction. Example: H.R. 1215, the
  Semiconductor Supply Chain Security and Diversification Act (policy area
  International Affairs), has no subject terms yet and is out of scope. On
  2026-12-03, 352 out-of-scope bills had tech-sounding titles but no subject
  terms. A new-bill alert based on this rule will fire late.
- **Two bill sources** (govinfo and Congress.gov) must agree on IDs and
  fields.
- **Resolutions add 84 mostly non-binding items** to process and label.

**Giving up**

- **Foreign issuers.** TSMC and ASML are central to export-control bills but
  file 20-Fs. Their indirect exposure is invisible in v1.
- **Mid caps and other sectors.** Tesla, Uber and smaller companies often have
  more specific risk factors; revisit once the pipeline is proven.

## Open questions

- Re-take the bill snapshot after 2027-01-03, when the 119th Congress has
  ended, and record that as the frozen v1 corpus.
- Should bills that match only by title keywords (the known misses) be added
  by hand, or wait for subject terms? Decide with the Chunk 0.5 worked examples.
- When a 119th bill is reintroduced in the 120th, are they the same bill for
  linking and alerts? To be settled in the Chunk 0.4 data model.
