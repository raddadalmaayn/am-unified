# Electronics revision runs (electronics-4567973), single-host testbed

Run outputs behind every number the revised manuscript adds. The manuscript
build (`Paper/revision/results.py`, not in this repository) and
`analysis/rev_tables.py` read these files directly.

| Directory | Experiment | Producer |
|---|---|---|
| `bench/` | interleaved latency/throughput, v1.0 vs v1.1 vs InvokeChaincode | `scripts/rev_bench_session.sh` |
| `fault_injection/` | calibrated crash injection, v1.1 unified and InvokeChaincode | `atomicity_comparison/harness/run11_rev.js` |
| `lca/` | lifecycle-assertion test (v1.0, v1.1, bypass) and August link re-walk | `client-tests/lifecycle_assertion_test.js`, `rev_reverify_lifecycle_links.js` |
| `gate/` | reputation-gate acceptance and refusal | `client-tests/rev_gate_test.js` (see `gate/NOTES.md`) |
| `security/` | identity and mapping-policy cases S1-S11 | `client-tests/rev_security_tests.js` |
| `lifecycle/` | lifecycle scenario with refusal, recovery and disputes | `client-tests/rev_lifecycle_scenario.js` (see `lifecycle/NOTES.md`) |
| `burst/` | hot-key burst with and without client retry | `client-tests/rev_hotkey_burst.js` |
| `storage/` | per-record state sizes | `client-tests/measure_storage.js` |
| `simulation/` | offline model simulation | `simulation/reputation_sim.py` |
| `deploy/` | deployment logs and binary digests per namespace | `scripts/deploy_ccaas_singlehost.sh` |

Redaction: the operator's home-directory prefix was stripped from paths in
these files; no measured value, timestamp, count or identifier was altered.

The 27 per-transaction records (`bench/**/txs.jsonl`) are excluded from the
repository by `.gitignore`, as for v1.0, and are published as the release asset
`electronics-rev-20261009-raw.tar.gz` (SHA-256
`2572158797e9e1956ec162ab04d4fc89fb9e17157f3e912655bf026ee6784ecd`).
The `bench_tables.*` aggregates, computed from those records by
`analysis/rev_tables.py`, and the per-run manifests are tracked.
