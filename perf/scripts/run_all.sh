#!/usr/bin/env bash
set -euo pipefail

# Requirements:
#   go 1.22+
#   ghz (for gRPC):  go install github.com/bojand/ghz/cmd/ghz@latest
#   vegeta (for REST): go install github.com/tsenart/vegeta/v12@latest
#
# Start servers in separate terminals:
#   make run-grpc
#   make run-rest
#
# Then run:
#   ./perf/scripts/run_all.sh

echo "== REST native: create_order =="
cat perf/vegeta/create_order.txt | sed "s/{{ID}}/1/g" | vegeta attack -duration=10s -rate=500 | vegeta report

echo
echo "== gRPC: CreateOrder =="
ghz --config perf/ghz/create_unary.json 127.0.0.1:50051

echo
echo "Tip: capture CPU profiles:"
echo "  curl -o grpc_cpu.pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30"
echo "  curl -o rest_cpu.pprof http://127.0.0.1:6061/debug/pprof/profile?seconds=30"
