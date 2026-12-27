# P014 ThingsPanel v1.4.10 isolated acceptance

**Platform test not executed until the shared lab maintainer announces P001 completion.** This harness exercises the actual connector code from 070760f plus acceptance tooling, using a synthetic upstream only. It does not activate any third-party energy provider, obtain keys, or expose blocked tariffs. No Docker, live tenant or shared stack changes are made by the local smoke test.

## Local lightweight test (no platform)

```sh
python3 lab/test_local.py
go test ./...
```

This builds the real connector and standalone Go provider fixture in a temporary directory, creates an ephemeral TLS CA and verifies the production HTTP client/decoder rejects an untrusted certificate and reads all four fixture URLs with the explicit CA trust. On Linux this runs the CLI probe; macOS uses the same production client/decoder in a Go test with an explicit test-only CA pool because Go on Darwin uses system Keychain trust. No host trust changes. The lab image uses its normal Linux OS trust. No Docker is touched. The test preserves all original production authentication, HTTPS and CIDR checks.

## Stage only after shared lab maintainer confirmation

Use a unique run ID:
```sh
python3 lab/stage.py --run-id p014-20261227a --confirm-isolated-lab-ready
```

Only Compose project `tp819-lab-v1410`, exact network `tp819-lab-v1410_thingspanel_network` and subnet `172.31.219.0/24` are accepted; all API traffic is fixed to isolated frontend loopback `http://127.0.0.1:58140`, validated as a published port of that Compose project. Staging builds the committed local connector and fixture; the lab-only derivative adds only the ephemeral CA public certificate to trust store, preserving normal TLS validation and nonroot user. Fixture has no host ports, only its assigned private address on 18443, read-only FS, no extra capabilities, and run-scoped labels. CA and fixture private keys are temporary, stored outside the repo under the private run directory. Catalog restricts source network to the fixture exact IP/32 (external domains and blocked loopback URLs are forbidden). No external API connects. Never ship this lab-only image or CA to customers.

The staged catalog entry is **unsigned** and uses the actual local image ID. The shared lab catalog maintainer must merge it with all previously required entries and sign/verify with the isolated lab key; do not edit shared catalog concurrently. Paths:
```
/Volumes/KIOXIA/code/tp819-lab-v1410/p014-runs/<run-id>/entry.json
/Volumes/KIOXIA/code/tp819-lab-v1410/p014-runs/<run-id>/stage.json
```
See root lab catalog signing procedure; never place root private signing materials in this repo. Real install uses admin `POST /api/v1/plugin/installs` with idempotency, validates exact signed staged version then waits for enabled/healthy and tenant SDK service registration. A different already-installed version is a blocker, not silently replaced.

## Real acceptance (after catalog maintainer confirms)

Use private run credentials provided by lab maintainer, via **paths**, never secrets in arguments/history/repo.
```sh
export TP819_LAB_ADMIN_CREDENTIALS_FILE=<private-lab-admin-json-path>
export TP819_LAB_TENANT_CREDENTIALS_FILE=<private-lab-tenant-json-path>
python3 lab/verify.py --run-id p014-20261227a --confirm-isolated-lab-ready
```
Credential files must be mode 0600 under isolated lab; lab-only environment tokens also supported. The verifier checks connector access form, creates run-specific access/device config, discovers via actual SDK callback, binds service device via actual platform API, verifies platform binding flag and reads current/history via platform. No direct DB or MQTT injection. Separate IDs and values for each virtual source.

### Exact synthetic normalized assertions

Fixture anchor is run start -60s; current from anchor to +20 min, next from +20 to +40 min, third from +40 to +60 min. Input is Europe/Berlin local offset RFC3339, normalized series start/end must be UTC Z and equivalent epoch; both source and market tz names Europe/Berlin. Exact units, series_type, no gaps, interval count, all series JSON values, fresh timestamps/online status required.

| Source | Metric, unit | Baseline values | Updated values | Current/next behavior |
| --- | --- | --- | --- | --- |
| tariff | scheduled EUR/kWh | 0, -0.05, 0.12 | -0.125, 0.08, 0.12 | true/true, zero preserved, negative prices preserved, no interpolation |
| carbon | forecast gCO2e/kWh | 200, 150, 210 | 210, 160, 220 | true/true; kgCO2e converted correctly |
| solar | forecast W | 500, 1500, 2100 | 750, 1600, 2200 | true/true; kW converted correctly |
| actual | actual gCO2/kWh | 180, 200 | 181, 201 | periods anchor−60 min to anchor−20 min, no current/next fields, latest_completed 200→201 and its valid interval |

Recovery fixture updates only values while retaining interval starts. Production poll interval is 60s; verifier waits for actual fresh observations, never alters runtime interval semantics. Each platform history queries the specific device ID and current_value or latest_completed_value and must contain both exact baseline/recovery values in increasing timestamp order. Forecast timestamp is valid-period metadata, not the telemetry collection timestamp. All paths, not too-similar data, distinguish devices.

Guard test creates four **unbound** per-run access records for shipped D024 missing API key, D024 locked auth overridden to none, D013 DK1 license-blocked and D003 DE authorization-blocked loopback endpoint. Discovery must reach the real plugin and fail as explicit platform plugin error 105001. An empty result or DB auth/access error is not a pass. Pinned configs use no live provider credentials. Source allowlist restricts network to the fixture, regardless of staged guard endpoint metadata. Does not assert that changing the config manually enforces contract law; provider permissions remain separate.

## Cleanup and evidence

All creates are named and tracked in private owned.json. Delete only exact owned device/access/config records. It proves tariff deletion stops its fixture polling while the solar peer continues. Shared installed connector and signed catalog retained for maintainer; no unrelated access records, networks/volumes or stack are changed. On failure preserve evidence and scoped objects for diagnosis; cleanup can be run explicitly:
```sh
python3 lab/verify.py --run-id p014-20261227a --confirm-isolated-lab-ready --cleanup-only
```
For an ambiguous create with no returned ID, inspect exact run-specific names before deleting; never broad prefix delete. After API cleanup, maintainer may remove exact fixture container after `docker inspect` confirms labels tp819.lab=tp819-lab-v1410, tp819.plugin=energy-data, tp819.run=<run-id>. Remove lab-only TLS materials only after fixture stops, preserve test evidence. Do not delete shared catalog/key/image/tenant.
Private evidence.json records image ID/version, installation, service form, discovery, baseline/update, readback history, guard errors, unbind and cleanup; credentials not written. Failed or partial assertions leave passed=false. Success means real platform acceptance with synthetic provider, not supplier connectivity/terms, production tenant, physical hardware, or public release.
