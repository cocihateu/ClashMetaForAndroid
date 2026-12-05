# Mihomo fallback policy

ClashMetaForAndroid (CMA) owns the canonical Go implementation under
`core/src/foss/golang/clash`. FlClash carries the same fallback group and provider
health-check integration under `core/Clash.Meta`.
Maintain both ports together; preserve FlClash's upstream-specific `UsePosition`
constructor argument and `HealthCheck` versioned single-flight fields while adapting
hunk offsets to its pinned source.
SimpleXray implements the equivalent policy through its existing
Kotlin `FallbackRelayServer`, `GroupRuntimeController`, `RelayConnections`, and `FallbackPolicy`.

The [build instructions](../../README.md#build) apply both patches in full to the pinned core:
first `enhance-fallback.patch` for the group policy and provider health-check
integration, then `fallback-udp.patch` for destination-specific UDP routing.
CMA's debug, pre-release, and release workflows compile the group package with `go build ./adapter/outboundgroup/...`.

## Shared contract

- **Zero routine probing while primary is healthy**:
  - Idle connections never trigger health probes (`idleDue` / `FallbackWait.IDLE` probing removed).
  - In mihomo (`adapter/outboundgroup/parser.go`), `fallback` groups disable routine periodic interval health checks (`interval = 0`) on their private `CompatibleProvider` and do not register periodic tasks onto external `use:` providers, while retaining `testUrl` and `expectedStatus` for manual UI speed tests.
  - Total local outages (`DialContext` / `ListenPacketContext` failing across all members) never fire bulk `URLTest` storms across the group.
- **Liveness guard (`5s`) & passive GFW-block detection (`30s` failure window)**:
  - Each member tracks `lastDataSuccess` updated whenever real upstream response bytes arrive.
  - While `now - lastDataSuccess < 5s`, the tunnel is provably alive: single-destination errors/timeouts route around the affected target without incrementing group failure counters or triggering probes.
  - Normal dials try candidates sequentially (bounded by per-attempt `dialTimeout` clamped to `4–6s`, without 1.5s racing). Only actual dial failure or timeout fails over that connection and reports a strong failure when a backup succeeds.
  - Outside the 5s liveness guard, within a 30s sliding window with no intervening data success, immediate passive demotion (0 `URLTest`s) triggers when either:
    1. `>= 3` consecutive strong failures occur (TCP dial failure/timeout, blocked write timeout, TCP request stall, strong I/O error, or hard UDP transport failure); or
    2. `>= 2` distinct destination hosts experience strong failure (including UDP/QUIC payload silence timeouts, deduplicated once per host per 30s so one dead UDP/STUN endpoint cannot demote the group alone).
  - If a single active TCP stream stalls on response (`4–10s` RTT-based window) with no other failures yet, at most one rate-limited (30s minimum gap) comparative `URLTest` pair (`self` vs healthy `peer`) runs; demotion happens only if `self` fails while `peer` succeeds.
- **Gentle cooldown & verified switchback (`COOLDOWN -> VERIFYING -> HEALTHY`)**:
  - Demotion applies gentle backoff steps (`45s -> 60s -> 90s -> 120s`), resetting to step 0 only after `180s` of stable healthy recovery with real traffic. Stalled connections on the demoted proxy are closed after a 2-second unchanged-progress sample.
  - Expiring cooldown transitions the member to `VERIFYING` without blind switchback; routing stays on the active backup until 2 recovery confirmations arrive within 30s (at least 4s apart).
  - **Strategy A (Canary real traffic)**: When a higher-priority member is `VERIFYING` (and the group is not manually pinned), new TCP dials to eligible standard web targets (non-numeric domain name, port `443` or `80`, not currently excluded in per-host failure tracking) allocate at most one canary slot (`2.5s` stagger protection to race backup if dial hangs) with a tighter `3.5s` first-byte wait timeout and a lightweight `32 KiB` pre-reply transparent replay buffer onto backup (dialing backup and replaying ClientHello / initial HTTP request seamlessly on pre-reply timeout, EOF, or I/O error). Dial/write failures immediately re-enter cooldown at the next backoff step, whereas a single-domain post-dial EOF/first-byte timeout excludes only that domain and waits for a second distinct domain before extending cooldown (guarding against destination-side CDN exit blocks). Recovery confirmation counts only when real upstream response bytes arrive; after 1 canary response, if no second new dial arrives within `6s` and backup traffic is still active, a single lightweight probe completes confirmation #2. Runtime logs emit plain, jargon-free Chinese descriptions at `warning` level (including failure host and stage) so the full failover, verification, and switchback lifecycle stays visible under default log settings.
  - **Strategy B (Long-connection fallback probe)**: Armed at `cooldownUntil + 30s` (with `0–30s` jitter on repeat cooldowns). When the device is idle (no backup connection active within `60s`), zero probes fire and the group stays quietly in `VERIFYING` until new traffic arrives or a backup stream wakes up. When long-lived backup streams are active with no recent canary dials, a single primary probe runs and confirms twice before promotion.
  - **Stale `Alive=false` override**: Real-data / canary / recovery confirmation timestamps (`confirmedAliveAt`) override older failed health-check history so groups cannot deadlock on backup when routine interval checks are disabled.
- **Force-close all active backup connections on switchback**:
  - Promoting a recovered higher-priority proxy immediately closes all active TCP and UDP/QUIC sessions currently routed through the group on non-recovered (backup) members—marking each observer closed before socket teardown so forced closes never misattribute failure to backup—while preserving connections already serving on the recovered primary.
