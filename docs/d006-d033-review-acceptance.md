# D006/D033 review acceptance boundary (not executed on this source)

Original PR #1 head 80b54237019827f20a7b228f194739a6920b8f0f is retained in
ancestry; main fbe386b23171c2245627912ac0b6bb7d9878a36f is merged without
rewriting or dropping prior evidence. PR #2 D044 is unrelated and excluded.
Current public signed 1.0.1 f0f5a779909a7f6e3ea5e6125416bf285737a1f4
official exact image CI52210729259 shows activation/health only; never claim
its actual provider TLS data chain or this candidate passed official stock.
PR #1 earlier region CI52195325438 is separate lab-only synthetic test-CA
evidence. RG41 local replay and current source unit tests are separate.

## Implemented local Linux stock harness, pending one reviewed run

Reuse the existing pinned genuine official v1.4.10 installer
a2c8b50b8caea78b704056494ee2a0445151c03b and its verified catalog/Agent.
Keep all seven baseline profiles unchanged. The local harness adds D006, D033
region and separate postcode as three exact initial-only profiles. Only after
review and actual successful workflow evidence can they be called stock accepted.

- D006 strict endpoint stays https://api.brightsky.dev/weather, port 443.
  Never weaken production allowlist or permit a generic test hostname.
  Add an isolated Docker network alias api.brightsky.dev to the disposable
  simulator (no host port, single allowed /32); generate private ephemeral
  test CA leaf SAN DNS api.brightsky.dev alongside the old fixture IP SAN.
  Use normal TLS verification inside the existing separate test-CA derivative.
  Add a nonroot listener on 443 (only disposable network; Docker unprivileged
  port support required, no added capabilities); if unsupported, record HOLD.
  Block all other upstream egress using existing CIDR guard and verify DNS
  resolves only the fixture before binding. Assert actual exact query values,
  inclusive date window and local timezone. Generate timestamps at start of
  current Berlin hour, separate actual/forecast source IDs, then negative
  / zero forecast and next value, null internal interval plus later interval
  (gap_count 1), unrelated actual/synop filtered. Include actual mismatched
  source ID/invalid offset/duplicate forecast negative cases in local tests.
  Snapshot source, attribution, license, data changes and source/market time
  zones, UTC periods, actual platform current/history and independent fixture
  values. Use real 3600s interval, no code or config shortcut: verify initial
  current/next, provenance and corresponding exact initial history sample.
  No new-profile second fetch/phase recovery assertion. Local independent
  negative/recovery tests are separate evidence. Forecast anchor generated at
  independent fixture request time, checked against observed UTC intervals.
- D033 region remains separate from postcode. Existing region fixture validates
  region=13; add native postcode RG41 path segment exact and JSON response
  guard /data/postcode = RG41, appropriate UTC half-hour rolling path and
  actual selected series values. Check wrong region/postcode denied in local
  regression. Use separate exact initial readback for independent device identities,
  current/next/initial history, source labels, online, then unbind.
- All three new profiles require real tenant API discovery, access create, device
  model+native configuration bind, actual telemetry current/history,
  initial observation and matching history, online and unbind. Seven old
  profiles retain their two-phase recovery gate. Add provenance fields to
  model only for new profiles. No DB rows or MQTT injection. Failures remain
  evidence, no data chain inferred from activation.
- New immutable production candidate dual arch and exact source/license/UID/
  index/archives after review. Test-CA derivative is not candidate image; it
  cannot establish normal public TLS. Only separately authorized low-frequency
  direct documented public read on exact immutable production image with
  standard certificate verification and precise approved CIDR can establish
  real provider data path. No TLS bypass, temporary CA in production, vendor
  data resale or real hardware claims. No remote writes or lab run at this stage.
