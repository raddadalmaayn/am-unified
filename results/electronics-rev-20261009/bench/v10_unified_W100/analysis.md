# Benchmark analysis

Derived solely from `txs.jsonl`. No summary file was read.

## Per-condition summary (median across runs)

| Cond | Runs | n | Committed | Errors | Mean ms | P50 ms | P95 ms | P99 ms | Endorse ms | Order+Commit ms | Steady TPS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| G | 3 | 6000 | 6000 | 0 | 308.2 | 302.1 | 414.8 | 469.0 | 114.7 | 179.6 | 315.20 |

## Per-run spread

| Cond | P50 min | P50 max | P50 spread | TPS min | TPS max | TPS spread | Invariant all runs |
|---|---|---|---|---|---|---|---|
| G | 272.7 | 309.2 | 36.5 | 299.51 | 340.36 | 40.86 | OK |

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
| G | 1 | 2000 | 2000 | 308.2 | 302.1 | 414.8 | 469.0 | 138.3 | 551.4 | 315.20 |
| G | 2 | 2000 | 2000 | 324.5 | 309.2 | 455.9 | 496.4 | 119.1 | 576.9 | 299.51 |
| G | 3 | 2000 | 2000 | 281.0 | 272.7 | 404.6 | 453.8 | 95.1 | 530.4 | 340.36 |