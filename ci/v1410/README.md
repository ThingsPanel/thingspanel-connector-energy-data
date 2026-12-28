# P014 independent Linux / ThingsPanel v1.4.10 acceptance

Prepared against the official release, **not yet executed**. A manually dispatched, ephemeral GitHub-hosted Ubuntu x86_64 runner is the only allowed execution environment; no user computer's Docker, no production stack, no registry authentication, no image push and no marketplace submission. The workflow has read-only repository permissions. Source is an independent P014 repo; new P014 material license designation and release remain separate owner-controlled gates. Do not publish a lab image or ephemeral trust root.

Setup derives from P001 first-party CI commit `52aa13546897acd528160031407b09bba4eeceae`, which completed official Linux startup and enabled Agent; P001 end-to-end readback remained incomplete. This P014 test uses that proven setup only:
- Official installer tag **v1.4.10** pinned Git commit `a2c8b50b8caea78b704056494ee2a0445151c03b`; frontend 1.4.10, backend/Encore/broker 1.4.9, exact official image indexes. Root-mode native preparation fixes official Linux private file ownership without loosening permissions.
- Official signed release catalog verified against pinned installer trust; original Agent amd64 asset `plugin-connectors-v1.0.2/tp-agent-linux-amd64` verified SHA256 `baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656`.
- Real production Dockerfile built locally; a second **lab-only** derivative adds the ephemeral test CA public certificate to the standard system trust store. A generated short-lived IP SAN HTTPS fixture and its private key exist only inside disposable runner's private directory; no private key in image context. The nonroot fixture container runs with read-only mounts, no host ports, no capabilities. P014 restricts target addresses to the exact fixture /32. Connector image has no OCI Labels/Volumes/OnBuild. Fresh per-run catalog signed using a separate lab signing key. No production trust root or identity bypass.
- Actual API reports installed state `enabled`, health `ok`, official Agent ledger and same Docker container state checked separately.
- A fresh isolated tenant discovers four virtual sources; bind script requires plugin-produced protocol_config.device_number exactly equals discovery DeviceNumber alongside remote_id (passes it unchanged to API); backend-assigned svc-* identifier is distinct. Creates real service access, read-only device model/config, and device. Official scope sync establishes runtime route. No fabricated MQTT or DB rows.
- Actual tenant telemetry API must read the exact normalized baseline and updated values for tariff (zero then negative price), carbon kg→g, solar kW→W, and past actual carbon (latest completed only). Strict interval boundaries in UTC, unit/source/type, no-gap counts, booleans, fresh observation time, and source/market tz. History must contain both exact values in temporal order; online status must be true. The backend service implementation observed converts epoch seconds to storage milliseconds, so history is queried with seconds. Each device is then deleted by its exact trial-owned ID and rediscovered as unbound.
- Fixture anchor is reset before binding; poll interval remains 60 seconds. No real hardware, real provider connectivity or terms verification. Provider rights guards are covered by local tests, not exercised against any upstream in CI.
- Only fixed stage statements and allowlisted non-secret install identifiers/status in sanitized acceptance.txt are uploaded; no raw logs or credentials/keys/vouchers. Full success requires every actual API gate, not just image health. On failure do not infer success from earlier gates; record evidence. Teardown deletes uniquely named disposable runner project/fixture/Agent, with no access to production.

D025/D033/D035 additive draft branch extends the same isolated actual-product harness from four to seven synthetic profiles. New results exercise timestamp-keyed solar JSON at 1-hour cadence; region-guarded minute-ISO NESO data with dynamic UTC path; VAT-included pence / kWh normalized to GBP / kWh with complete single-page null guards and bounded ISO query window. Existing four profiles retained. Fixtures never contact real providers.

D006/D033 follow-up extends the seven existing fixtures with **three exact
operator configuration, initial-only** profiles. Their real host names resolve
only to private disposable Docker aliases, with a DNS/IP SAN certificate in
the lab-only CA derivative; no real provider connection or custom verifier.
The simulator listens on isolated port 443 as UID 65534 without capabilities,
with private network namespace unprivileged port configuration; both host
aliases must resolve to the fixture /32 before plugin installation.
No production interval reduction: D006 3600s; both NESO 600s with shared 60s
gap. Bounded discovery retries obey the runtime limiter. D006 real source
join excludes the synthetic actual record; zero, negative, missing/null gap,
canonical start/end, source/market timezone and provenance are independently
verified in real current and initial history. NESO region 13 and outward RG41
are independent exact IDs, real rolling UTC path and response guard, actual
field decoys, distinct forecasts and provenance. Each new profile has real
bind/current/next/history/online/unbind, **no second fetch or phase recovery
claim**. Seven original fixture profiles retain baseline/recovery and history
comparison. Negative and recovery normalization for new profiles remain
independent local regression evidence. No formal image/public TLS data-chain
claim from this lab run.

Combined local review additionally adds **D012 DK1, D012 DK2 and D014 DE-LU**
representative stock compact form cases. The normal existing textarea value
is JSON string `{"profile":"D012/DK1"}`, `{"profile":"D012/DK2"}` or
`{"profile":"D014/DE-LU"}`; outer service-access voucher bytes 46,46,48,
respectively (well below the stock 999-byte limit). Do not fake a stock
pass by silently shortening expanded full configuration or deleting provenance.

Both Energi Data Service and Energy-Charts official hostnames are also private
fixture aliases; DNS/IP SAN and normal lab-only CA TLS, exact /32 egress,
no public calls. D012 real 900s polling/300s shared gap; DK1 binds first so
other legacy bindings can occupy the real gap, then DK2 discovery may
wait up to 360s without lowering rate; initial D012 receipt age bounded by
its legitimate 900s interval, 5-minute UTC successive records retain the
actual stored observation and selected values. D014 DE-LU uses exact
3600s/60s and 15-minute EUR/MWh source, explicit licensed provenance;
canonical quote unit EUR/kWh. No live data, no public TLS image claim.
Three representative cases do not mean all 17 zones have stock accepted.

For each of the six exact initial-only profiles, genuine official isolated
broker scope synchronization is performed immediately after native binding
so there is no avoidable 300s delay before the actual credentials/ACL are
ready. Final official scope refresh retained for all profiles. This is
the same documented stock scope_sync once operation, no custom ACL injection.
Initial receipt failures emit only a fixed reason category (no data/credentials),
preserving the actual failure evidence from the original e669378 run.
