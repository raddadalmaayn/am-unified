# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| C | 3 | 1500 | 1500 | 0 | 75.5 | 75.9 | 94.8 | 107.2 | 28.1 | 43.9 | 13.21 |
| K | 3 | 1500 | 1500 | 0 | 75.3 | 74.2 | 88.4 | 90.7 | 32.3 | 42.1 | 13.23 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| C | 75.6 | 77.7 | 2.1 | 12.86 | 13.31 | 0.44 | OK |
| K | 70.0 | 75.7 | 5.7 | 13.15 | 13.99 | 0.84 | OK |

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
| K | 1500 | MVCC_READ_CONFLICT | 0.2000% | 0.2555% |
| K | 1500 | PHANTOM_READ_CONFLICT | 0.2000% | 0.2555% |
| K | 1500 | ENDORSEMENT_POLICY_FAILURE | 0.2000% | 0.2555% |
| K | 1500 | CHAINCODE_REJECT | 0.2000% | 0.2555% |
| K | 1500 | ENDORSE_MISMATCH | 0.2000% | 0.2555% |
| K | 1500 | GATEWAY_DEADLINE | 0.2000% | 0.2555% |
| K | 1500 | GATEWAY_UNAVAILABLE | 0.2000% | 0.2555% |
| K | 1500 | ORDERER_UNAVAILABLE | 0.2000% | 0.2555% |
| K | 1500 | COMMIT_TIMEOUT | 0.2000% | 0.2555% |
| K | 1500 | OTHER | 0.2000% | 0.2555% |

## Per-run detail

| Cond | Run | Submitted | Committed | Mean | P50 | P95 | P99 | Min | Max | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|
| C | 1 | 500 | 500 | 77.5 | 77.7 | 100.2 | 110.5 | 43.3 | 116.4 | 12.86 |
| C | 2 | 500 | 500 | 75.5 | 75.9 | 94.8 | 103.6 | 42.8 | 111.0 | 13.21 |
| C | 3 | 500 | 500 | 74.9 | 75.6 | 91.6 | 107.2 | 42.5 | 114.5 | 13.31 |
| K | 1 | 500 | 500 | 75.3 | 74.2 | 87.3 | 90.5 | 48.6 | 95.1 | 13.23 |
| K | 2 | 500 | 500 | 75.8 | 75.7 | 88.4 | 90.7 | 43.9 | 93.0 | 13.15 |
| K | 3 | 500 | 500 | 71.3 | 70.0 | 90.1 | 105.2 | 50.4 | 110.9 | 13.99 |