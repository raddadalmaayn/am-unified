# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| C | 3 | 1500 | 1500 | 0 | 75.3 | 75.1 | 90.1 | 92.4 | 32.6 | 42.6 | 13.24 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| C | 65.8 | 78.2 | 12.4 | 12.75 | 14.75 | 2.00 | OK |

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
| C | 1 | 500 | 500 | 78.2 | 78.2 | 95.4 | 108.8 | 42.6 | 117.2 | 12.75 |
| C | 2 | 500 | 500 | 75.3 | 75.1 | 90.1 | 92.4 | 42.8 | 99.3 | 13.24 |
| C | 3 | 500 | 500 | 67.6 | 65.8 | 82.9 | 87.2 | 43.0 | 89.1 | 14.75 |