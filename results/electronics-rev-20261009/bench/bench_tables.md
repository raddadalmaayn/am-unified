| Arm | W | Cond | Runs | Committed | Mean | P50 (range) | P95 | Endorse P50 | Ord+commit P50 | Steady TPS (range) |
|---|---|---|---|---|---|---|---|---|---|---|
| v1.0 unified (submitted binary) | 1 | C | 3 | 1500/1500 | 71.7 | 72.0 (70.3–72.3) | 84.0 | 30.3 | 41.8 | 13.91 (13.72–14.35) |
| v1.1 unified | 1 | C | 3 | 1500/1500 | 75.5 | 75.9 (75.6–77.7) | 94.8 | 28.1 | 43.9 | 13.21 (12.86–13.31) |
| v1.1 unified, mapping policy enforced | 1 | K | 3 | 1500/1500 | 75.3 | 74.2 (70.0–75.7) | 88.4 | 32.3 | 42.1 | 13.23 (13.15–13.99) |
| v1.1 InvokeChaincode (icprov->icrep) | 1 | C | 3 | 1500/1500 | 75.3 | 75.1 (65.8–78.2) | 90.1 | 32.6 | 42.6 | 13.24 (12.75–14.75) |
| v1.0 unified (submitted binary) | 100 | G | 3 | 6000/6000 | 308.2 | 302.1 (272.7–309.2) | 414.8 | 114.7 | 179.6 | 315.20 (299.51–340.36) |
| v1.1 unified | 100 | G | 3 | 6000/6000 | 303.3 | 284.0 (272.4–308.4) | 405.8 | 108.3 | 173.1 | 319.85 (312.23–351.40) |
| v1.1 InvokeChaincode (icprov->icrep) | 100 | G | 3 | 6000/6000 | 340.5 | 325.3 (324.8–344.7) | 455.4 | 123.0 | 195.3 | 282.39 (277.45–298.16) |
| v1.1 unified | 20 | G | 3 | 6000/6000 | 84.2 | 82.4 (81.8–85.0) | 114.4 | 37.5 | 42.9 | 234.59 (219.13–236.20) |
| v1.1 InvokeChaincode (icprov->icrep) | 20 | G | 3 | 6000/6000 | 91.8 | 88.9 (78.8–94.3) | 126.7 | 41.5 | 45.7 | 215.53 (191.71–246.04) |

- invariance_W1_p50_ratio_v11_over_v10: 1.0538
- invariance_W100_tps_ratio_v11_over_v10: 1.0148
- ic_over_unified_W1_p50: 0.9898
- ic_minus_unified_W1_p50_ms: -0.7712
- ic_minus_unified_W1_endorse_ms: 4.5081
- ic_minus_unified_W1_order_commit_ms: -1.3373
- ic_over_unified_W20_tps: 0.9188
- ic_over_unified_W100_tps: 0.8829
- enforced_minus_unenforced_W1_p50_ms: -1.6343
- enforced_minus_unenforced_W1_endorse_ms: 4.2344
