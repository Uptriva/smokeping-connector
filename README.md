# smokeping-connector

Bridge your existing [SmokePing](https://oss.oetiker.ch/smokeping/) installation into [Uptriva](https://uptriva.com) — or pipe its measurements anywhere else.

A small, single-binary adapter that reads what SmokePing measures (latency, packet loss, jitter, full ping distributions), normalizes it into one clean format, and pushes it out in batches — to Uptriva's network-monitoring ingest, to any HTTP webhook, or to a Prometheus `/metrics` endpoint.

## Why

SmokePing and uptime monitoring answer different questions:

- **SmokePing** — how is the *path*? Latency trends, loss, jitter over months and years
- **Uptriva** — is the *service* up? Availability, incidents, alerting, status pages

Keeping both in one place unlocks the correlation nobody else offers: when a monitor times out and the SmokePing series for the same target is clean, it's an application fault — when loss or jitter spiked, it's the network path.

## Design principles

- **Read-only** — never writes to SmokePing, its config or its RRD files. Your installation and history stay untouched
- **Outbound only** — runs next to SmokePing (same host, home network, behind NAT/CGNAT) and pushes data out. No inbound ports, no firewall holes, nothing public-facing
- **Batched** — hundreds of targets produce a handful of bulk requests, not a flood of per-target calls
- **Pluggable** — sources and outputs are enabled independently. Use it as a pure SmokePing→JSON exporter without ever touching Uptriva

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

## Docker Compose test stack

`deploy/docker-compose.yaml` runs a throwaway SmokePing container (linuxserver image) next to the connector — the fastest way to try the whole pipeline on one machine:

```bash
cd deploy
docker compose up -d
```

On first boot SmokePing generates its config under `deploy/smokeping/config/`. Append the `*** InfluxDB ***` block from Option A below to `deploy/smokeping/config/Database` — pointing at `host = connector`, `port = 8086` — then `docker compose restart smokeping`. SmokePing UI on `http://localhost:8080`, connector metrics on `http://localhost:9100/metrics`.

`deploy/config.compose.yaml` is the pre-wired connector config for the stack: InfluxDB listener on `:8086`, Prometheus endpoint on `:9100`, Uptriva/webhook outputs off.

## Connecting SmokePing

### Option A — InfluxDB 1.x emulation (recommended)

The connector pretends to be an InfluxDB 1.x server. SmokePing's built-in `*** InfluxDB ***` export writes straight into it — richest live data, including the full per-ping distribution:

```
*** InfluxDB ***
host = localhost
port = 8086
database = smokeping
```

Restart SmokePing and samples flow immediately.

Set `sources.influxdb.token` to require authentication — every `/write` request must then carry `&p=<token>` (InfluxDB 1.x password param) or an `Authorization: Bearer <token>` header. SmokePing has no native auth for its InfluxDB export, so token auth is for setups where something else writes to the listener — otherwise bind `listen` to `127.0.0.1` or firewall the port to hosts that may write.

### Option B — rawlog

Set `rawlog = /var/lib/smokeping/rawlog.log` in your SmokePing config and enable the `rawlog` source. Simplest possible setup, near-real-time.

### Option C — RRD backfill *(planned)*

Reads SmokePing's `.rrd` files directly to import months or years of measurement history — the only path that also preserves per-slave separation.

## Outputs

Enable any combination — every batch fans out to all enabled outputs.

| Output | What it does |
|---|---|
| `uptriva` | Bulk-ingests samples into Uptriva as network telemetry. Auth via a scoped `sk_` API token — one token, ingest-only, revocable |
| `webhook` | POSTs `{"source":"smokeping","samples":[...]}` to any HTTP endpoint with custom headers |
| `prometheus` | Serves `/metrics` with `smokeping_median_ms`, `smokeping_loss_pct`, `smokeping_min_ms`, `smokeping_max_ms`, `smokeping_jitter_ms` per `{probe,source,target}` |

## Configuration

See `config.example.yaml` for a full starting point.

| Key | Default | Purpose |
|---|---|---|
| `sources.influxdb.listen` | `:8086` | Address for the InfluxDB emulation listener — prefer `127.0.0.1:8086` when SmokePing runs on the same host |
| `sources.influxdb.database` | `smokeping` | Accept writes only for this `db` param |
| `sources.influxdb.token` | — | Shared secret required on `/write` via `p` param or `Authorization: Bearer`. Empty = open (startup warning) |
| `sources.*.source` | — | Label stamped on samples (site/slave name, e.g. `home` or `frankfurt-01`) |
| `outputs.uptriva.endpoint` | — | Uptriva base URL, e.g. `https://api.uptriva.com`. Must be `https://` — `http://` is refused except for localhost |
| `outputs.uptriva.token` | — | Scoped `sk_` ingest token |
| `outputs.uptriva.location` | — | Fallback location label when a sample carries none |
| `outputs.webhook.url` / `.headers` | — | Target URL and extra request headers |
| `batch.size` | `200` | Samples per flush |
| `batch.flush_seconds` | `10` | Max time a batch is held |

All secret fields (`sources.influxdb.token`, `outputs.uptriva.token`, `outputs.webhook.headers` values) support `$ENV_VAR` expansion — keep credentials in the environment, not in the file.

## The normalized sample

Everything internally — and everything the webhook output emits — is one format:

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

- **Not a SmokePing replacement or fork** — it does no measuring of its own
- **Not an availability source** — elevated latency maps to *degraded*, never *down*; ICMP is evidence, not ground truth
- **Not required to be public** — the whole point is that your monitoring host stays private

## Status

Early stage. Working: InfluxDB listener, rawlog tailer, webhook/Prometheus/Uptriva outputs, batching. Planned: RRD history backfill, auto target discovery, MQTT output.

## License

MIT — see `LICENSE`.
