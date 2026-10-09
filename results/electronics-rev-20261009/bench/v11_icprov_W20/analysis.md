# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| G | 3 | 6000 | 6000 | 0 | 91.8 | 88.9 | 126.7 | 153.9 | 41.5 | 45.7 | 215.53 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| G | 78.8 | 94.3 | 15.5 | 191.71 | 246.04 | 54.33 | OK |

## Failure breakdown by class

No failures recorded in any condition.

## Zero-event upper bounds (95%)

| Cond | n | Class | Rule-of-three upper | Wilson upper |
|---|---|---|---|---|
| G | 6000 | MVCC_READ_CONFLICT | 0.0500% | 0.0640% |
| G | 6000 | PHANTOM_READ_CONFLICT | 0.0500% | 0.0640% |
| G | 6000 | ENDORSEMENT_POLICY_FAILURE | 0.0500% | 0.0640% |
| G | 6000 | CHAINCODE_REJECT | 0.0500% | 0.0640% |
| G | 6000 | ENDORSE_MISMATCH | 0.0500% | 0.0640% |
| G | 6000 | GATEWAY_DEADLINE | 0.0500% | 0.0640% |
| G | 6000 | GATEWAY_UNAVAILABLE | 0.0500% | 0.0640% |
| G | 6000 | ORDERER_UNAVAILABLE | 0.0500% | 0.0640% |
| G | 6000 | COMMIT_TIMEOUT | 0.0500% | 0.0640% |
| G | 6000 | OTHER | 0.0500% | 0.0640% |

## Per-run detail

| Cond | Run | Submitted | Committed | Mean | P50 | P95 | P99 | Min | Max | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|
| G | 1 | 2000 | 2000 | 103.6 | 94.3 | 156.0 | 347.7 | 49.1 | 369.8 | 191.71 |
| G | 2 | 2000 | 2000 | 91.8 | 88.9 | 126.7 | 153.9 | 48.9 | 180.0 | 215.53 |
| G | 3 | 2000 | 2000 | 80.4 | 78.8 | 106.4 | 118.4 | 40.9 | 137.2 | 246.04 |