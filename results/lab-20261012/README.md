# Four-desktop lab runs, 12-13 October 2026 (Electronics revision, R1.4)

Revised chaincode (tag `v1.1-electronics`, binary SHA-256 `616d351c...`, see
`lab/build_image.sh`) deployed as namespace `unified11` on the April network
(`amchannel`, Org1-Org4 on D1-D4, three Raft consenters). Drivers are in `lab/`
(runbook `lab/README.md`); every number in the manuscript's Section "Open-Loop
Load, Wide-Area Latency, Scale and Soak" is computed from these files by
`analysis/lab_tables.py` into `lab_tables.json` and `figures/`.

| Path | Content | Producer |
|---|---|---|
| `E0_control/` | submitted (v1.0) vs revised (v1.1) chaincode, closed loop, twice | `lab/d1/queue.sh` |
| `E1_openloop/` | three ascending open-loop sweeps, Poisson arrivals | `lab/d1/queue.sh`, `lab/d1/step.sh` |
| `E2_netem/` | emulated wide-area delay 0-100 ms (two passes, see below) | `lab/e2_netem_sweep.sh`, `lab/e2b_netem.sh` |
| `E4_scale/` | amchannel, scale8, scale12 (closed and open loop) | `lab/d1/queue.sh`, `lab/scale/` |
| `E3_soak/` | 12 one-hour segments at 6 tx/s | `lab/d1/queue.sh` |
| `ledger/amchannel.tsv` | each peer's height and hash, once a minute, during the soak | `lab/d1/ledger_sampler.sh` |
| `verify_*.json` | client records checked against the ledger | `lab/client/verify.js` |
| `heights_*.txt` | peer heights at queue start, queue end and after Org2 caught up | `lab/d1/queue.sh`, manual check |
| `samples/D1..D4/` | per-minute host load, container CPU/memory, disk | `lab/hosts/host_sampler.sh` |
| `april/` | v1.0 packages installed on the peers; `active_v10_connection.txt` shows each org's active package addresses its own chaincode server | `lab/deploy_v11.sh`, manual check |

E2: the first pass (0, 10, 25 ms) also ran a 15 tx/s open-loop step, above capacity;
at 10 ms that step reused asset identifiers (a harness labelling error, fixed in
`step.sh`) and every transaction was rejected, so it is not reported. The second
pass ran a 6 tx/s open-loop step at every delay and the closed-loop points at 50 and
100 ms. `v10_probe/` is a three-transaction check of the v1.0 namespace made during E2.

Redaction: lab IP addresses are replaced by D1-D4 and the lab account's home path is
stripped; no measured value, timestamp, count or identifier was altered. The
per-transaction records (`**/txs.jsonl`) are excluded by `.gitignore` and published
as the release asset `lab-20261012-raw.tar.gz` (SHA-256
`fce4d3f2653a87015be7b5fe4cf0b37ae88b5edeb7fc74afb68d3e9d65a38140`).
