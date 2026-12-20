---
system: "celestia-app"
version: "11.0.1-mocha"
severity: "sev3"
window_from: "2026-12-20T17:07:03Z"
window_to: "2026-12-20T20:07:03Z"
captured_at: "2026-12-20T19:07:03Z"
tool: "cairn dev"
---

# Incident snapshot

## Symptom

consensus RPC on 26657 refused connections after the node stopped

## Resolution notes

restart celestia-appd and recheck /status

## Redaction

Masked 0 secrets or PII values. Secret text is not stored.

## Error signatures

| Count | First | Last | Signature |
|---|---|---|---|
| 1 | - | - | `2026/12/20 19:06:28 [job 1] wal file /tmp/cairn-celestia-w10/home/data/state.db/<n>.log with log number <n> stopped reading at offset: 7310; replayed 1 keys in 1 batches` |
| 1 | - | - | `7:06pm err canceled grpc subscription. retrying module=rpc` |
| 1 | - | - | `7:06pm err error serving server err="accept tcp [::]:<n>: use of closed network connection" module=server` |
| 1 | - | - | `7:06pm err stopped accept routine, as transport is closed module=p2p numpeers=0` |
| 1 | - | - | `7:06pm inf add our address to book addr={"id":"<hex>","ip":"<ip>","port":<n>} book=/tmp/cairn-celestia-w10/home/config/addrbook.json module=p2p` |
| 1 | - | - | `7:06pm inf adding persistent peers addrs=[] module=p2p` |
| 1 | - | - | `7:06pm inf adding unconditional peer ids ids=[] module=p2p` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=1 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=2 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=3 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=4 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=5 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=6 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf finalized block block_app_hash=<hex> height=7 module=state num_txs_res=0 num_val_updates=0` |
| 1 | - | - | `7:06pm inf p2p node id id=<hex> file=/tmp/cairn-celestia-w10/home/config/node_key.json module=p2p` |
| 1 | - | - | `7:06pm inf service start book=/tmp/cairn-celestia-w10/home/config/addrbook.json impl=addrbook module=p2p msg={}` |
| 1 | - | - | `7:06pm inf service start impl="p2p switch" module=p2p msg={}` |
| 1 | - | - | `7:06pm inf service stop book=/tmp/cairn-celestia-w10/home/config/addrbook.json impl={"logger":{"logger":{}}} module=p2p msg={}` |
| 1 | - | - | `7:06pm inf service stop impl={"logger":{"logger":{}}} module=p2p msg={}` |
| 1 | - | - | `curl http://<ip>:<n>/status` |
| 1 | - | - | `curl: (7) failed to connect to <ip> port <n> after 0 ms: could not connect to server` |

## Representative excerpts

- `2026/12/20 19:06:28 [JOB 1] WAL file /tmp/cairn-celestia-w10/home/data/state.db/000002.log with log number 000002 stopped reading at offset: 7310; replayed 1 keys in 1 batches`
- `7:06PM ERR canceled grpc subscription. retrying module=rpc`
- `7:06PM ERR Error serving server err="accept tcp [::]:26657: use of closed network connection" module=server`
- `7:06PM ERR Stopped accept routine, as transport is closed module=p2p numPeers=0`
- `7:06PM INF Add our address to book addr={"id":"022e2e70cf404b54ba2032a7491f16b77e285eda","ip":"0.0.0.0","port":26656} book=/tmp/cairn-celestia-w10/home/config/addrbook.json module=p2p`
- `7:06PM INF Adding persistent peers addrs=[] module=p2p`
- `7:06PM INF Adding unconditional peer ids ids=[] module=p2p`
- `7:06PM INF finalized block block_app_hash=8250D4370306E05DB77D9E019282ECD234B7396D01A6676211E2B883C648BB03 height=1 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=660B729717992A3CE960A3E26D039F33A7574B4AD19ACAEA77507D7857FB7652 height=2 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=65B61B41047325267417588A166687B2CAF0FB35BE1A9188350A54A3705B9DF1 height=3 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=443324AD0DEC7A7AA5CBC40E49193DCA6E589341B54D1F6393B1CF69F8385722 height=4 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=76BC252179F35199549C84CCEB4C6F82A7494A07C1A6A0607E69B83799E62A0C height=5 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=71098B3196E9EE897E42582D52322085F1D31AD469F170889EA7BDF6920EE604 height=6 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF finalized block block_app_hash=BE0689DAC3F9F01CD3494E64F8A1FA75FDE917CB4E93B12757D746F13110064A height=7 module=state num_txs_res=0 num_val_updates=0`
- `7:06PM INF P2P Node ID ID=022e2e70cf404b54ba2032a7491f16b77e285eda file=/tmp/cairn-celestia-w10/home/config/node_key.json module=p2p`
- `7:06PM INF service start book=/tmp/cairn-celestia-w10/home/config/addrbook.json impl=AddrBook module=p2p msg={}`
- `7:06PM INF service start impl="P2P Switch" module=p2p msg={}`
- `7:06PM INF service stop book=/tmp/cairn-celestia-w10/home/config/addrbook.json impl={"Logger":{"Logger":{}}} module=p2p msg={}`
- `7:06PM INF service stop impl={"Logger":{"Logger":{}}} module=p2p msg={}`
- `curl http://127.0.0.1:26657/status`
- `curl: (7) Failed to connect to 127.0.0.1 port 26657 after 0 ms: Could not connect to server`

