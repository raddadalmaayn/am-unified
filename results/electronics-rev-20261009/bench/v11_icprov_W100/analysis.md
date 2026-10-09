# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| G | 3 | 6000 | 6000 | 0 | 340.5 | 325.3 | 455.4 | 515.3 | 123.0 | 195.3 | 282.39 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| G | 324.8 | 344.7 | 19.9 | 277.45 | 298.16 | 20.71 | OK |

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
| G | 1 | 2000 | 2000 | 328.9 | 324.8 | 444.6 | 506.0 | 121.7 | 638.5 | 298.16 |
| G | 2 | 2000 | 2000 | 349.6 | 344.7 | 455.4 | 515.3 | 134.0 | 611.8 | 277.45 |
| G | 3 | 2000 | 2000 | 340.5 | 325.3 | 501.2 | 564.3 | 111.4 | 719.9 | 282.39 |