# P014 D012/D014 compact canonical and cached transport integrated review

Preserve existing PR #1 e669378 and reviewed bounded retry 54029ab ancestry;
apply unchanged independent SDK patch fbf04e9737adc4221b89873e60385bb544eb2120
(SHA256 150f306ab4ec07ab5e1a54a81f11a3cc490dd7e0612ace5f3132f8eb9e1da070)
and exact final D014 overlay 73ea78e911c632d0614ff675fbd82c49730a56a3
(SHA256 7dfda00066e15a2fe160a42c01ba985461f632b7cea1392b5610448c6963ef85).
No intermediate overlay, source rewrites, new repo or new PR. Both patch
checks applied cleanly; config.go and series.go additive scoped functions
preserve PR1 dynamic query handling and D006 guard. service.go only adds
textarea documentation aside from already reviewed cached transport retry;
http.go longer Retry-After behavior scoped to exact D014 profile. All
new SDK source/test files and two D012 fixture metadata files byte-match
the independent reviewed final source.

## Configuration and rights

Use existing energy_config text field, paste for example
`{"profile":"D012/DK1"}` (46-byte outer wrapper),
`{"profile":"D012/DK2"}` (46), or `{"profile":"D014/DE-LU"}` (48).
Other approved D014 zones: AT, BE, CH, CZ, DK1, DK2, FR, HU, IT-North,
NL, NO2, PL, SE4, SI. Select exactly one; unknown or conflicting source
identity, altered auth/guards/timezone/attribution, and faster intervals
are rejected. Optional valid slower interval/gap or timeout 1..30 preserved.
No raw vendor observation embedded; approved canonical configs only.
D012 DK1/DK2 Energinet CO2 forecasting, not metered actual or CO2e:
5-minute UTC, 900s refresh, shared 300s gap. Source total must match
complete returned records, strict UTC timestamp/area, DST ambiguity fails
closed. https://www.energidataservice.dk/terms-and-conditions
and https://www.energidataservice.dk/guides/api-guides apply; maintain
central authorized supplier deployment/cache, not many end terminals
independently polling. CC BY4.0, factual Energinet / Energi Data Service
attribution and changes adjacent to value. D013 explicitly excluded.
D014 exact approved SMARD CC BY4.0 license string, quarter-hour UTC,
local today+tomorrow range, EUR/MWh transformed to EUR/kWh not retail
price. Official https://api.energy-charts.info/openapi.json states 2/min/IP
subject to dynamic reduction; process shared 60s gap across all 15
zones, once any missing/invalid 429 Retry-After is observed gap grows
120s then 240s etc capped 24h (restart resets process state), no per-zone
early reset; valid explicit longer Retry-After honored. Cross-process/IP
global rate still operator responsibility, not guaranteed by process code.
Do not transfer external data rights, resell raw data, imply official
endorsement, or silently allow changed license.
  
## Acceptance boundary

Existing CI52308259216 failure preserved, RG41 actual cause unproven.
Bounded retry local reproduction is independent; same immutable observed_at,
generation, max attempts/deadline, no extra provider GET, possible QoS1
duplicate after uncertain ACK. See docs/d006-d033-attempt1-cached-delivery.md.
New representative 13-profile harness retains old seven recovery and three
D006/D033 initial cases; adds compact D012 DK1/DK2, D014 DE-LU initial.
Long D012 shared minimum gap observed with sequential binding, per-new
binding official scope refresh prevents late ACL setup, final refresh retained.
Only genuine stock tenant access/discovery/bind/current+next/provenance/
intervals/history/online/unbind passing can establish platform scope.
Six initial profiles do not claim second fetch/recovery; previous seven
continue two-phase gates. Every 17 canonical and original 22 source
fixture separately covered locally, including aggregate D014 request budget,
all prior source guards and distinct BrightSky/NESO fixtures.

Local exact compact actual synthetic TLS fixture loopback test and source
payload validated against stock readback expectations:
integrated-canonical-local-tls.txt SHA256
53b3b9c052e0d71fe958da1ebac10e7523d80257166d8d3224da87f1851c5e0b;
integrated-canonical-readback.txt SHA256
1e8d0d02ee25a10aeb69a78744ef0b7b9cc892593ed5d4efa31dbc58a12d17e5.
Synthetic private DNS aliases only in disposable network and normal certificate
verification against lab CA derivative; not same as public immutable production
image or real provider HTTPS data chain. No new public vendor calls in this
review. Real authorized stock data read only separately approved, limited
operator-authorized normal HTTPS source and precise outbound target CIDRs.
New formal image signing/publication, market and true data access remain gates.
