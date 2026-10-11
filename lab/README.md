# Lab experiments on the four desktops (Electronics revision, R1.4)

Open-loop load, throughput saturation, emulated wide-area latency,
organization scaling and an overnight soak, on the April four-organization
network (`amchannel`, Org1–Org4 on D1–D4, orderer on D4). The v1.1 chaincode
(tag `v1.1-electronics`) is deployed as a new namespace, `unified11`; the
April v1.0 namespace `unified` is left untouched.

The laptop is on the lab network only while the experiments are being set up.
Everything after that runs on D1 by itself (`d1/queue.sh`), because the
desktops cannot be reached remotely and D1 has no SSH access to D2–D4.

## Workload

Every transaction is the bridge write of benchmark condition K: a fresh asset,
`MATERIAL_CERTIFICATION` submitted by Org1 (manufacturer role), rating a
registered Org2 supplier in `compliance` under the enforced mapping policy.
Suppliers come from a pool of 3,000, used round-robin; with several client
processes, process k of N uses suppliers k, k+N, … so no two processes rate
the same supplier. The client runs on D1 against the gateway peer0.org1,
as in April.

- **Open loop** (`client/load.js --mode open`): Poisson arrivals at a fixed
  rate from a seeded generator, independent of completions; an arrival that
  finds 3,000 transactions outstanding is recorded as shed. A step offers
  rate R for 150 s and measures the last 120 s. Rates above 40 tx/s are
  split over several client processes.
- **Closed loop** (`--mode closed`): W workers, each submitting the next
  transaction when the previous one completes.

Saturation and capacity criteria are fixed in `client/sweepcheck.py` before
the runs.

## Order on the lab day (laptop wired to the lab network)

| Step | Command | Time |
|---|---|---|
| 0 | `cp lab.env.example lab.env`, fill in the four addresses (D1's `/etc/hosts`) | 5 min |
| 1 | `./build_image.sh` (already built) and `./deploy_v11.sh` | 15 min |
| 2 | `./e2_netem_sweep.sh` (E2: added delay 0, 10, 25, 50, 100 ms per desktop) | 25 min |
| 3 | `scale/gen.sh && scale/up.sh` (Org5–Org12, channels scale8 and scale12) | 20–30 min |
| 4 | `./start_unattended.sh SOAK_H=<hours>` | 5 min |

Then the laptop can leave. `queue.sh` runs E1 (three open-loop sweeps on
amchannel), E4 (closed loop W=1, W=20 and an open-loop sweep on amchannel,
scale8 and scale12), E3 (soak at 60% of the E1 capacity, one-hour segments),
and the final ledger checks. Host samplers on all four desktops record CPU,
memory, container and disk state every minute.

Afterwards: `./collect.sh` copies everything to `lab/collected-<time>/`;
`scale/down.sh` removes the scaling peers and channels.

## What each result answers

| Experiment | Reviewer request (R1.4) |
|---|---|
| E1 open-loop sweeps to saturation | open-loop load tests; throughput plateau |
| E2 netem delay sweep | WAN conditions (emulated: uniform added delay, stated as such) |
| E4 4 / 8 / 12 organizations | larger organizational networks (several organizations share a desktop, stated as such) |
| E3 soak with ledger sampler and verification | longer soak tests |
