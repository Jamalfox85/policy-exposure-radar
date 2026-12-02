# infra

**Language:** Terraform

AWS infrastructure for the project: storage, database, cache, queues,
container services, scheduled jobs, secrets and least-privilege IAM roles.
Terraform state is kept remote and set up separately. Secrets never go into
Terraform state, images or git.

See [ADR 0001](../docs/adr/0001-go-vs-python-split.md) for ownership rules.
