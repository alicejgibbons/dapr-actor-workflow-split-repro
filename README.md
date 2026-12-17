# Actor and workflow on different state stores, one app ID

Reproduces dapr/dapr#10168: bind a user actor type and the workflow actors of
the same app ID to different state stores, on Diagrid Catalyst.

- `spec.actors.stateStores` (dapr/dapr#11104) binds `LedgerActor` to `wallet-transactions`.
- `spec.workflow.stateStore` (dapr/dapr#11180) binds workflow actors to `wallet-workflows`.

`main.go` hosts `LedgerActor`, writes and reads actor state, then runs a one-activity workflow.

## Run
    ./setup.sh              # once: project, components, config, app ID
    ./run.sh split          # expect: actor write/read OK, workflow completes
    ./run.sh bad-actors     # LedgerActor bound to a missing store: ERR_ACTOR_STATE_STORE_NOT_FOUND, workflow still OK
    ./run.sh bad-workflow   # workflow bound to a missing store: workflow fails to start, actor still OK
    ./run.sh split          # restore

Variant: workflows on the Diagrid-managed workflow store, actors on a custom store
(`workflows-state` is the managed store, and the default actor state store):

    ./run.sh managed-workflow              # only spec.actors.stateStores; workflows use the default (managed) store
    ./run.sh managed-workflow-explicit     # same, with spec.workflow.stateStore: workflows-state named explicitly
    ./run.sh managed-workflow-bad-actors   # actor bound to a missing store: actor fails, workflow still completes

## Results (2026-12-17, region diagrid-aws-eu-west, Dapr 1.20.0)
All three behaved as above. A binding never falls back to the default store.

Managed-workflow variant (same date): `managed-workflow` and `managed-workflow-explicit` both passed
(actor write/read OK, workflow completes); `managed-workflow-bad-actors` failed only the actor calls
with ERR_ACTOR_STATE_STORE_NOT_FOUND while the workflow completed.

## Caveats
- Both extra components share one managed KV (limit of 1 per project), so storage is not physically
  separated. Use an external Postgres or similar for real separation.
- Catalyst's `/v1.0/metadata` returns `actorRuntime: null`, and the state API rejects `||` keys, so
  rows cannot be inspected directly; the repro proves binding via the failure cases.
