# finetune

**Language:** Python

Fine-tuning experiments: a small open model trained with LoRA to classify
risk-factor paragraphs into the topic taxonomy, compared against a frontier
model on accuracy, cost per 1,000 paragraphs and latency. Train/test splits are
made by company to prevent leakage.

See [ADR 0001](../docs/adr/0001-go-vs-python-split.md) for ownership rules.
