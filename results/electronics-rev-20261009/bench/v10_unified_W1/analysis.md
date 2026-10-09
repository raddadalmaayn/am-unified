# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| C | 3 | 1500 | 1500 | 0 | 71.7 | 72.0 | 84.0 | 86.6 | 30.3 | 41.8 | 13.91 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| C | 70.3 | 72.3 | 2.1 | 13.72 | 14.35 | 0.63 | OK |

## Failure breakdown by class

No failures recorded in any condition.

## Zero-event upper bounds (95%)

| Cond | n | Class | Rule-of-three upper | Wilson upper |
|---|---|---|---|---|
| C | 1500 | MVCC_READ_CONFLICT | 0.2000% | 0.2555% |
| C | 1500 | PHANTOM_READ_CONFLICT | 0.2000% | 0.2555% |
| C | 1500 | ENDORSEMENT_POLICY_FAILURE | 0.2000% | 0.2555% |
| C | 1500 | CHAINCODE_REJECT | 0.2000% | 0.2555% |
| C | 1500 | ENDORSE_MISMATCH | 0.2000% | 0.2555% |
| C | 1500 | GATEWAY_DEADLINE | 0.2000% | 0.2555% |
| C | 1500 | GATEWAY_UNAVAILABLE | 0.2000% | 0.2555% |
| C | 1500 | ORDERER_UNAVAILABLE | 0.2000% | 0.2555% |
| C | 1500 | COMMIT_TIMEOUT | 0.2000% | 0.2555% |
| C | 1500 | OTHER | 0.2000% | 0.2555% |

## Per-run detail

| Cond | Run | Submitted | Committed | Mean | P50 | P95 | P99 | Min | Max | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|
| C | 1 | 500 | 500 | 72.7 | 72.3 | 84.0 | 86.6 | 42.3 | 89.5 | 13.72 |
| C | 2 | 500 | 500 | 71.7 | 72.0 | 84.3 | 87.4 | 42.3 | 89.7 | 13.91 |
| C | 3 | 500 | 500 | 69.5 | 70.3 | 82.9 | 85.6 | 41.0 | 86.8 | 14.35 |