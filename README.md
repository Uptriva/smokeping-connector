# smokeping-connector

Bridge your existing [SmokePing](https://oss.oetiker.ch/smokeping/) installation into [Uptriva](https://uptriva.com), or pipe its measurements anywhere else.

A small, single-binary adapter that reads what SmokePing measures (latency, packet loss, jitter, full ping distributions), normalizes it into one clean format, and pushes it out in batches: to Uptriva's network-monitoring ingest, to any HTTP webhook, or to a Prometheus `/metrics` endpoint.

## Why

SmokePing and uptime monitoring answer different questions. SmokePing tells you how the *path* is doing: latency trends, loss, jitter over months and years. Uptriva tells you whether the *service* is up: availability, incidents, alerting, status pages.

Keeping both in one place unlocks the correlation nobody else offers: when a monitor times out and the SmokePing series for the same target is clean, it's an application fault. When loss or jitter spiked, it's the network path.

## Design principles

- **Read-only**: never writes to SmokePing, its config or its RRD files. Your installation and history stay untouched
- **Outbound only**: runs next to SmokePing (same host, home network, behind NAT/CGNAT) and pushes data out. No inbound ports, no firewall holes, nothing public-facing
- **Batched**: hundreds of targets produce a handful of bulk requests, not a flood of per-target calls
- **Pluggable**: sources and outputs are enabled independently. Use it as a pure SmokePing-to-JSON exporter without ever touching Uptriva

## Architecture

```
                    smokeping-connector
 ┌──────────┐   ┌───────────────────────────────┐   ┌─────────────────────┐
 │ SmokePing │──│ sources         normalize      │──▶ outputs            │
 │           │  │ ┌ influxdb 1.x listener ┐      │   │ ┌ uptriva (bulk)   │
 │ master +  │  │ ├ rawlog tailer        ├──────▶│   │ ├ webhook (JSON)   │
 │ slaves    │  │ └ rrd reader (planned) ┘      │   │ └ prometheus /metrics│
 └──────────┘   └───────────────────────────────┘   └─────────────────────┘
        ▲                                                 │
        └─────────────── pushes outbound only ────────────┘
              works behind NAT, nothing to expose
```

## Quick start

```bash
cp config.example.yaml config.yaml
./smokeping-connector -config config.yaml
```

Then point SmokePing at the connector (below) and you're streaming.

## Run it

### Docker Compose

`deploy/docker-compose.yaml` runs just the connector; bring your own SmokePing, wherever it already lives:

```bash
cd deploy
cp config.yaml.example config.yaml
docker compose up -d
```

Point your SmokePing's InfluxDB export at the host (Option A below). Updating is a pull:

```bash
docker compose pull && docker compose up -d
```

The compose file ships hardened: read-only root filesystem, all capabilities dropped, no-new-privileges, bound to localhost by default. If SmokePing runs on a different host, publish the listener on the network interface it can reach instead of `127.0.0.1`, and set `sources.influxdb.token`, because anyone who can reach the port can write.

### systemd

Prebuilt binaries for linux/amd64 and linux/arm64 are attached to every [release](https://github.com/uptriva/smokeping-connector/releases). `deploy/smokeping-connector.service` is a hardened unit (no-new-privileges, strict filesystem protection):

```bash
curl -LO https://github.com/uptriva/smokeping-connector/releases/latest/download/smokeping-connector-linux-amd64
sudo install -m 0755 smokeping-connector-linux-amd64 /usr/local/bin/smokeping-connector
sudo useradd --system --no-create-home smokeping-connector
sudo mkdir -p /etc/smokeping-connector
sudo cp config.example.yaml /etc/smokeping-connector/config.yaml
sudo cp deploy/smokeping-connector.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now smokeping-connector
```


## Connecting SmokePing

### Option A: InfluxDB 1.x emulation (recommended)

The connector pretends to be an InfluxDB 1.x server. SmokePing's built-in `*** InfluxDB ***` export writes straight into it, which gives the richest live data including the full per-ping distribution:

```
*** InfluxDB ***
host = localhost
port = 8086
database = smokeping
```

Restart SmokePing and samples flow immediately.

Set `sources.influxdb.token` to require authentication: every `/write` request must then carry `&p=<token>` (InfluxDB 1.x password param) or an `Authorization: Bearer <token>` header. SmokePing has no native auth for its InfluxDB export, so token auth is for setups where something else writes to the listener. Otherwise bind `listen` to `127.0.0.1` or firewall the port to hosts that may write.

### Option B: rawlog

Set `rawlog = /var/lib/smokeping/rawlog.log` in your SmokePing config and enable the `rawlog` source. Simplest possible setup, near-real-time.

### Option C: RRD backfill *(planned)*

Reads SmokePing's `.rrd` files directly to import months or years of measurement history, the only path that also preserves per-slave separation.

## Outputs

Enable any combination; every batch fans out to all enabled outputs.

| Output | What it does |
|---|---|
| `uptriva` | Bulk-ingests samples into Uptriva as network telemetry. Auth via a scoped `sk_` API token: ingest-only, revocable |
| `webhook` | POSTs `{"source":"smokeping","samples":[...]}` to any HTTP endpoint with custom headers |
| `prometheus` | Serves `/metrics` with `smokeping_median_ms`, `smokeping_loss_pct`, `smokeping_min_ms`, `smokeping_max_ms`, `smokeping_jitter_ms` per `{probe,source,target}` |

## Configuration

See `config.example.yaml` for a full starting point.

| Key | Default | Purpose |
|---|---|---|
| `sources.influxdb.listen` | `:8086` | Address for the InfluxDB emulation listener; prefer `127.0.0.1:8086` when SmokePing runs on the same host |
| `sources.influxdb.database` | `smokeping` | Accept writes only for this `db` param |
| `sources.influxdb.token` | *(none)* | Shared secret required on `/write` via `p` param or `Authorization: Bearer`. Empty = open (startup warning) |
| `sources.*.source` | *(none)* | Label stamped on samples (site/slave name, e.g. `home` or `frankfurt-01`) |
| `outputs.uptriva.endpoint` | *(none)* | Uptriva base URL, e.g. `https://api.uptriva.com`. Must be `https://`; `http://` is refused except for localhost |
| `outputs.uptriva.token` | *(none)* | Scoped `sk_` ingest token |
| `outputs.uptriva.location` | *(none)* | Fallback location label when a sample carries none |
| `outputs.webhook.url` / `.headers` | *(none)* | Target URL and extra request headers |
| `batch.size` | `200` | Samples per flush |
| `batch.flush_seconds` | `10` | Max time a batch is held |

All secret fields (`sources.influxdb.token`, `outputs.uptriva.token`, `outputs.webhook.headers` values) support `$ENV_VAR` expansion, so credentials can live in the environment instead of the file.

## The normalized sample

Everything internally, and everything the webhook output emits, is one format:

```json
{
  "timestamp": "2026-11-23T00:54:00Z",
  "probe": "FPing",
  "source": "frankfurt-01",
  "target": "example.com",
  "metrics": {
    "loss_pct": 0.0,
    "median_ms": 14.2,
    "min_ms": 13.8,
    "max_ms": 28.4,
    "pings_ms": [13.8, 14.0, 14.2, 14.5, 28.4]
  }
}
```

## Docker

```bash
docker build -t smokeping-connector .
docker run -d \
  -v $(pwd)/config.yaml:/etc/smokeping-connector/config.yaml:ro \
  -p 8086:8086 -p 9100:9100 \
  smokeping-connector
```

## Verify it's working

Without touching SmokePing, simulate a write exactly as it would send one:

```bash
curl -XPOST 'http://localhost:8086/write?db=smokeping&precision=ms' \
  -d 'FPing,host=example.com median=14.2,loss=0,ping1=13.8,ping2=14.5 1732400000000'
```

Then check `:9100/metrics` for `smokeping_median_ms{probe="FPing",target="example.com"} 14.2`, or watch the webhook receiver get the batch.

## What it's not

- Not a SmokePing replacement or fork; it does no measuring of its own
- Not an availability source: elevated latency maps to *degraded*, never *down*. ICMP is evidence, not ground truth
- Not required to be public; the whole point is that your monitoring host stays private

## Status

Early stage. Working: InfluxDB listener, rawlog tailer, webhook/Prometheus/Uptriva outputs, batching. Planned: RRD history backfill, auto target discovery, MQTT output.

## License

MIT, see `LICENSE`.
