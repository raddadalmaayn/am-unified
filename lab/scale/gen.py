#!/usr/bin/env python3
"""
gen.py — write the configuration for the organization-scaling channels.

Organizations 5-12 are new, one peer each, placed round-robin on the four
desktops (org5 and org9 on D1, org6 and org10 on D2, ...), so the 8-organization
channel has two peers per desktop and the 12-organization channel three.
New peers are addressed by IP:port (their TLS certificates carry the IP as a
SAN), so no host-name entries have to be added on the desktops. Organizations
1-4 and the orderer are the April ones, referenced through their MSP
directories fetched from D1.

Channels: scale8 (Org1-Org8) and scale12 (Org1-Org12), with the orderer
parameters of the live amchannel (passed in params.json), MAJORITY endorsement
and lifecycle policies as on amchannel, and anchor peers for every
organization.

Usage: gen.py OUTDIR D1_IP D2_IP D3_IP D4_IP params.json
Writes OUTDIR/crypto-config-scale.yaml, OUTDIR/configtx.yaml, OUTDIR/peers.tsv
"""
import json, sys, os

out, ips, params = sys.argv[1], sys.argv[2:6], json.load(open(sys.argv[6]))
os.makedirs(out, exist_ok=True)
NEW = range(5, 13)


def host_of(n):            # org5..org12 -> desktop index 0..3
    return (n - 5) % 4


def port_of(n):            # org5..8 -> 9051, org9..12 -> 10051
    return 9051 if n <= 8 else 10051


def ops_of(n):
    return 9546 if n <= 8 else 9547   # 9446 is the orderers' operations port on D2 and D3


OLD_ANCHOR = {1: ("peer0.org1.example.com", 7051), 2: ("peer0.org2.example.com", 7051),
              3: ("peer0.org3.example.com", 7051), 4: ("peer0.org4.example.com", 8051)}

# crypto-config for the new organizations only
cc = ["PeerOrgs:"]
for n in NEW:
    cc += [f"  - Name: Org{n}", f"    Domain: org{n}.example.com", "    EnableNodeOUs: true",
           "    Template:", "      Count: 1", "      SANS:", "        - localhost",
           f"        - peer0.org{n}.example.com", f"        - {ips[host_of(n)]}",
           "    Users:", "      Count: 1"]
open(os.path.join(out, "crypto-config-scale.yaml"), "w").write("\n".join(cc) + "\n")

with open(os.path.join(out, "peers.tsv"), "w") as f:
    for n in NEW:
        f.write(f"{n}\tD{host_of(n) + 1}\t{ips[host_of(n)]}\t{port_of(n)}\t{port_of(n) + 1}\t{ops_of(n)}\n")


def org_block(n):
    msp = f"existing/peerOrganizations/org{n}.example.com/msp" if n <= 4 else f"crypto-config/peerOrganizations/org{n}.example.com/msp"
    host, port = OLD_ANCHOR[n] if n <= 4 else (ips[host_of(n)], port_of(n))
    m = f"Org{n}MSP"
    return f"""  - &Org{n}
    Name: {m}
    ID: {m}
    MSPDir: {msp}
    Policies:
      Readers: {{Type: Signature, Rule: "OR('{m}.admin', '{m}.peer', '{m}.client')"}}
      Writers: {{Type: Signature, Rule: "OR('{m}.admin', '{m}.client')"}}
      Admins: {{Type: Signature, Rule: "OR('{m}.admin')"}}
      Endorsement: {{Type: Signature, Rule: "OR('{m}.peer')"}}
    AnchorPeers:
      - Host: {host}
        Port: {port}
"""


p = params
# Three Raft consenters and the orderer endpoints exactly as on the live amchannel:
# OrdererOrg endpoint orderer.example.com only, channel-level addresses all three.
ORDS = ["orderer.example.com", "orderer2.example.com", "orderer3.example.com"]
cons = "".join(f"""      - Host: {o}
        Port: 7050
        ClientTLSCert: existing/ordererOrganizations/example.com/orderers/{o}/tls/server.crt
        ServerTLSCert: existing/ordererOrganizations/example.com/orderers/{o}/tls/server.crt
""" for o in ORDS)
addrs = "".join(f"    - {o}:7050\n" for o in ORDS)
cfg = f"""---
Organizations:
  - &OrdererOrg
    Name: OrdererOrg
    ID: OrdererMSP
    MSPDir: existing/ordererOrganizations/example.com/msp
    Policies:
      Readers: {{Type: Signature, Rule: "OR('OrdererMSP.member')"}}
      Writers: {{Type: Signature, Rule: "OR('OrdererMSP.member')"}}
      Admins: {{Type: Signature, Rule: "OR('OrdererMSP.admin')"}}
    OrdererEndpoints:
      - orderer.example.com:7050
{''.join(org_block(n) for n in range(1, 13))}
Capabilities:
  Channel: &ChannelCapabilities
    V2_0: true
  Orderer: &OrdererCapabilities
    V2_0: true
  Application: &ApplicationCapabilities
    V2_5: true

Application: &ApplicationDefaults
  Organizations:
  Policies:
    Readers: {{Type: ImplicitMeta, Rule: "ANY Readers"}}
    Writers: {{Type: ImplicitMeta, Rule: "ANY Writers"}}
    Admins: {{Type: ImplicitMeta, Rule: "MAJORITY Admins"}}
    LifecycleEndorsement: {{Type: ImplicitMeta, Rule: "MAJORITY Endorsement"}}
    Endorsement: {{Type: ImplicitMeta, Rule: "MAJORITY Endorsement"}}
  Capabilities:
    <<: *ApplicationCapabilities

Orderer: &OrdererDefaults
  OrdererType: etcdraft
  Addresses:
{addrs}  EtcdRaft:
    Consenters:
{cons}    Options:
      TickInterval: {p['tick_interval']}
      ElectionTick: {p['election_tick']}
      HeartbeatTick: {p['heartbeat_tick']}
      MaxInflightBlocks: {p['max_inflight_blocks']}
      SnapshotIntervalSize: {p['snapshot_interval_size']}
  BatchTimeout: {p['batch_timeout']}
  BatchSize:
    MaxMessageCount: {p['max_message_count']}
    AbsoluteMaxBytes: {p['absolute_max_bytes']}
    PreferredMaxBytes: {p['preferred_max_bytes']}
  Organizations:
  Policies:
    Readers: {{Type: ImplicitMeta, Rule: "ANY Readers"}}
    Writers: {{Type: ImplicitMeta, Rule: "ANY Writers"}}
    Admins: {{Type: ImplicitMeta, Rule: "MAJORITY Admins"}}
    BlockValidation: {{Type: ImplicitMeta, Rule: "ANY Writers"}}
  Capabilities:
    <<: *OrdererCapabilities

Channel: &ChannelDefaults
  Policies:
    Readers: {{Type: ImplicitMeta, Rule: "ANY Readers"}}
    Writers: {{Type: ImplicitMeta, Rule: "ANY Writers"}}
    Admins: {{Type: ImplicitMeta, Rule: "MAJORITY Admins"}}
  Capabilities:
    <<: *ChannelCapabilities

Profiles:
"""
for name, k in (("Scale8", 8), ("Scale12", 12)):
    cfg += f"""  {name}:
    <<: *ChannelDefaults
    Orderer:
      <<: *OrdererDefaults
      Organizations:
        - *OrdererOrg
      Capabilities: *OrdererCapabilities
    Application:
      <<: *ApplicationDefaults
      Organizations:
{''.join(f'        - *Org{n}' + chr(10) for n in range(1, k + 1))}      Capabilities: *ApplicationCapabilities
"""
open(os.path.join(out, "configtx.yaml"), "w").write(cfg)
print("wrote", out)
