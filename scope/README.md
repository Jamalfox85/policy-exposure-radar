# scope

The v1 scope: which companies and which bills Policy Exposure Radar covers.
The decision and its reasoning are in
[ADR 0002](../docs/adr/0002-v1-scope.md).

| File | Edited by | Contents |
| --- | --- | --- |
| `companies.json` | Hand (reviewed) | Company universe: rule, 30 companies keyed by CIK, exclusions with reasons |
| `bills-rule.json` | Hand (reviewed) | Bill rule: Congress, bill types, policy areas, subject terms |
| `bills-119.json` | Generated | In-scope bills for the 119th Congress, with counts and source checksums |

Rebuild and check:

```sh
task scope:bills       # regenerate bills-119.json from govinfo bulk data
task scope:companies   # check companies.json against live EDGAR (needs SEC_USER_AGENT in .env)
```

Changing a rule or the company list is a new scope version: bump `version`
and update ADR 0002.
