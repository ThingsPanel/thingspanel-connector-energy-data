# D033 — Great Britain grid carbon-intensity forecasts

For energy-data 1.0.5. Monitor rolling 48-hour grid carbon-intensity forecasts in half-hour intervals, expressed in gCO2/kWh, to support energy monitoring and lower-carbon electricity-use planning at your own site. Great Britain (GB) excludes Northern Ireland; this is not UK-wide coverage. Forecasts are not actual emissions measurements, electricity bills or settlement data. This integration does not control equipment.

## Choose a configuration

| Scope | Full voucher (JSON string) | Default polling interval |
|---|---|---|
| Great Britain national | [D033-national.voucher.json](D033-national.voucher.json) | 3600 seconds |
| Region ID 13 | [D033-region13.voucher.json](D033-region13.voucher.json) | 600 seconds |
| Outward postcode RG41 | [D033-postcode-RG41.voucher.json](D033-postcode-RG41.voucher.json) | 600 seconds |

Only these three exact configurations are supported. Do not extend the scope by editing the URL, source ID, region or authentication. Select a configuration suited to your own use and avoid duplicate access points for the same source. The three sources share a minimum 60-second request gap in one connector process. This conservative local throttle is not an official quota. Coordinate all instances sharing egress and respect the provider’s current rate limits and backoff requirements.

## Terms, attribution and installation

1. Before enabling, the operator must read and accept the then-current [NESO Carbon Intensity API Terms of Use](https://github.com/carbon-intensity/terms) and [CC BY 4.0 data license](https://creativecommons.org/licenses/by/4.0/) and confirm authorized use. Use the official anonymous API directly from your own self-hosted deployment; no upstream key is needed. Do not sell, lease, resell or sublicense the API or access, operate a paid or shared API proxy, replace the operator’s core product, redistribute raw supplier data, suggest endorsement or use the operator’s branding. The connector’s own Apache-2.0 software license grants no additional upstream rights.
2. Install energy-data 1.0.5 for your architecture from the official signed catalog. The administrator must set `ENERGY_DATA_ALLOWED_CIDRS` to operator-approved official target addresses and retain HTTPS certificate and hostname validation. Do not use /0, platform management networks, third-party mirror endpoints or untrusted addresses.
3. Use [the standard tenant service API](../v1.0.3/README.md#安装和接入--installation-and-connection) to obtain the real service plugin ID. Select a full voucher above, read and strip the trailing newline, then send the unchanged JSON text as the voucher **string**, not a nested object. Preserve `auth_type=none`; do not let the generic ThingsPanel 1.4.10 UI override it with manual/auto or add upstream keys or other parameters. Each voucher fits within 999 UTF-8 bytes.
4. Save the access point with the standard API, using the same stable body operation_key and Idempotency-Key header. Confirm the saved result, then discover and bind the device using the external device number returned by the service. Handle the tenant token through secure client configuration, not files, URLs or logs.
5. Display carbon_intensity, forecast, gCO2/kWh, region, current_value/next_value, each UTC validity interval, has_current/has_next, series_json, gap_count and provenance. Display in Europe/London if useful while preserving UTC intervals. Zero is a valid forecast; do not treat gaps or expired values as current, fill missing intervals or substitute actual values for forecasts.

Retain attribution wherever the data is displayed or used: **National Energy System Operator Carbon Intensity API** ([carbonintensity.org.uk](https://carbonintensity.org.uk/); [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) and [API terms](https://github.com/carbon-intensity/terms)). Describe the connector’s normalization of source forecasts to UTC validity intervals and gCO2/kWh. Preserve attribution, data_source_url, data_license and data_changes telemetry fields; do not suggest official endorsement.

## Verification

All three exact representative configurations passed [source-based platform acceptance](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/53073530363) on ThingsPanel 1.4.10 with isolated synthetic HTTPS sources: discovery, binding, forecast and provenance, current and historical data, online status, unbinding and cleanup. These checks are not a live-provider SLA or actual contract/site assurance. Installation depends on the official signed catalog and actual release artifact.
