# Actors and workflows on different state stores, one app ID (Diagrid Catalyst)

Reproduces [dapr/dapr#10168](https://github.com/dapr/dapr/issues/10168): keep workflow state
and actor state in different stores without splitting the app into several app IDs.

**Primary scenario:** workflows run on the Diagrid-managed workflow store, and a user actor type
(`LedgerActor`) runs on a custom state store.

```yaml
# configs/managed-workflow.yaml
spec:
  actors:
    stateStores:
      - name: wallet-transactions
        actorTypes: [LedgerActor]
```

Workflows need no setting. The managed store (`workflows-state`) is the project's default actor
state store, so they land there unless bound elsewhere. Relevant dapr/dapr PRs:
[#11104](https://github.com/dapr/dapr/pull/11104) (`spec.actors.stateStores`) and
[#11180](https://github.com/dapr/dapr/pull/11180) (`spec.workflow.stateStore`).

`main.go` hosts `LedgerActor`, writes and reads its state, then runs a one-activity workflow.

## Run

    ./setup.sh                          # once: project, components, config, app ID (needs `diagrid login`)
    ./run.sh managed-workflow           # expect: actor write/read OK, workflow completes
    ./run.sh managed-workflow-explicit  # same, naming the managed store: spec.workflow.stateStore: workflows-state
    ./run.sh managed-workflow-bad-actors  # actor bound to a missing store: actor fails with
                                          # ERR_ACTOR_STATE_STORE_NOT_FOUND, workflow still completes

## Other variant: both sides on custom stores

    ./run.sh split          # LedgerActor -> wallet-transactions, workflows -> wallet-workflows
    ./run.sh bad-actors     # actor bound to a missing store: actor fails, workflow OK
    ./run.sh bad-workflow   # workflow bound to a missing store: workflow fails to start, actor OK

## Results (2026-12-17, region diagrid-aws-eu-west, Dapr 1.20.0)

All configs behaved as described above. A binding never falls back to the default store: a missing
store breaks only the side bound to it.

## Caveats

- Bound stores must support ETag, transactions and the actor capability.
- The custom components here are `state.diagrid` and share one managed KV (limit of 1 per project),
  so storage is not physically separated. Use an external Postgres or similar for real separation.
- Catalyst's `/v1.0/metadata` returns `actorRuntime: null` and the state API rejects `||` keys, so rows
  cannot be inspected directly. Binding is proven through the failure cases.
- Changing a binding does not migrate state; only change it when nothing is in flight.
