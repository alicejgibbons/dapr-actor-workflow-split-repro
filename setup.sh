#!/usr/bin/env bash
# One-time Catalyst setup (needs `diagrid login`).
set -euo pipefail
P=${PROJECT:-actor-wf-split}
diagrid project create "$P" --disable-managed-workflow --wait  # bring-your-own is only needed for the extra stores; managed store is enabled below
diagrid kv create default-actor-store -p "$P" --wait
# Extra stores. Both point at the one managed KV (the per-project limit is 1),
# so they are separate components but NOT physically separate storage.
diagrid component create wallet-workflows    -p "$P" --type state.diagrid --metadata state=default-actor-store
diagrid component create wallet-transactions -p "$P" --type state.diagrid --metadata state=default-actor-store
# Managed workflow store acts as the default actor state store.
diagrid project update "$P" --enable-managed-workflow
diagrid apply --project "$P" -f configs/managed-workflow.yaml
diagrid appid create wallet -p "$P" --app-config split --wait
