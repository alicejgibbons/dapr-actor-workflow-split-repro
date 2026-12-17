#!/usr/bin/env bash
# Usage: ./run.sh [managed-workflow|managed-workflow-explicit|managed-workflow-bad-actors|split|bad-actors|bad-workflow]
# Applies the chosen Configuration to the Catalyst project, then runs the app.
set -euo pipefail
cd "$(dirname "$0")"
P=${PROJECT:-actor-wf-split}
CFG=${1:-managed-workflow}
diagrid apply --project "$P" -f "configs/$CFG.yaml"
sleep 20   # let the new config reach the app ID
go build -o wallet .
diagrid dev run --project "$P" --id wallet --app-port 8080 --approve \
  --skip-managed-kv --skip-managed-pubsub --skip-default-resiliency -- ./wallet
