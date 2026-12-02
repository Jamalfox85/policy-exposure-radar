# evals

**Language:** Python

The gold set of hand-labeled bill–company links and the eval harness that
scores the linking pipeline against it: retrieval recall, ranking precision,
label accuracy and citation faithfulness. A fast subset runs on every pull
request and the full suite runs nightly.

Gold-set examples must never appear in prompts or training data.

See [ADR 0001](../docs/adr/0001-go-vs-python-split.md) for ownership rules.
