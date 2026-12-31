# Octopus Agile public import electricity rate (GB-C) integration guide

This guide applies to energy-data 1.0.4 when that version is actually available in the official signed ThingsPanel catalog. If unavailable, continue using the [1.0.3 guide](../v1.0.3/README.md).

[中文](D035-Octopus-Agile-GB-C.zh-CN.md)

Use ThingsPanel Energy Data in an independently authorized user environment to display published current and next time-of-use import unit rates and the available today/tomorrow schedule. Negative and low-price periods can inform electricity-use planning. Only the exact single product and region below are supported; this does not provide equipment control, enrollment, account consumption, billing, or third-party data resale.

## Supported scope

- Public product code: `AGILE-FLEX-22-11-25`.
- Single-register import tariff: `E-1R-AGILE-FLEX-22-11-25-C`, Great Britain DNO region C.
- The [current official REST API guide](https://docs.oegb-kraken.energy/rest/guides/endpoints/) documents this historic example product and its `standard-unit-rates` endpoint. The source is `value_inc_vat`, in pence including VAT per kWh; the connector multiplies by 0.01 for GBP/kWh, preserving negative and genuine zero rates. It does not infer VAT from the exclusive value.

The public example does not indicate that the historic product is still offered or applicable to the user's actual contract, nor that its rates equal the amount payable. Users must confirm the product and region in their own contract or supplier site. If it differs, do not use this profile or guess a replacement URL, region or tariff. No account name, API key, address, MPAN or meter data is needed. The supplier's [public API introduction](https://octopus.energy/blog/agile-smart-home-diy/) and [tariff workshop](https://octopus.energy/blog/supergroup-smart-home-tariff-masterclass/) describe direct public-price integrations, not a blanket license to redistribute data, resell API access, represent official endorsement or act as a commercial intermediary.

## Setup

1. Install energy-data 1.0.4 only when it is listed in the official signed ThingsPanel catalog, using the matching architecture. Administrators must restrict `ENERGY_DATA_ALLOWED_CIDRS` to the actual owner-approved official service destination addresses, use tenant-dedicated network/instance and egress limits, and verify DNS and normal TLS. Never use a test CA, redirecting proxy, arbitrary destination network or shared anonymous public-facing proxy.
2. Create an Energy Data access point using the [standard tenant service API guide](../v1.0.3/README.md#安装和接入--installation-and-connection). Keep auth_type:none and all credential fields empty; do not allow the generic 1.4.10 GUI to overwrite anonymous auth with manual/auto. The energy_config JSON string contains:

   ```json
   {"profile":"D035/GB-C"}
   ```

   Reuse the [original full API voucher](../next-review/D035-GB-C.compact.voucher.json) unchanged (142 UTF-8 bytes after stripping the trailing newline) as a string field in the request, not a nested object. Keep the complete voucher ≤999 bytes and the same body operation_key and Idempotency-Key header; read back the original operation if the outcome is unclear. This compact selector needs no full supplier URL, credential or additional field. Only this exact product/region is supported; do not override source, currency, VAT mapping or authentication. Default refresh is 1800 seconds with a 60-second minimum shared public API gap within the process. The gap is not a supplier quota; the operator must enforce appropriate aggregate limits across tenants/instances, respect rejection and rate-limit responses, and not circumvent restrictions by switching identities or addresses.
3. Discover and bind the Energy Data device normally, mapping the tariff telemetry to your tenant ThingModel. Main fields include `current_value`, `next_value`, their `*_valid_from` / `*_valid_to`, `has_current`, `has_next`, `series_json`, `interval_count`, `gap_count`, `provider_id`, `source_id`, `region`, `unit`, `fetched_at` and `observed_at`. Values are GBP/kWh and series type `scheduled` (published unit-rate schedule), not measured energy or bill totals. Leave unpublished periods missing, rather than inserting zeros or interpolating.

## Time and integrity rules

Each request computes the two local calendar days from today midnight to the day after tomorrow midnight in Europe/London and sends `period_from` and `period_to` in UTC RFC3339 format, including DST transitions. Records must be explicit UTC half-hour price intervals; sorting is allowed but duplicate, overlapping or out-of-window periods are rejected. `page_size=200`; the root `next` and each `payment_method` must be present and exactly JSON `null`, `count` must match record count, with no more than 98 records (49 hours over the autumn DST transition). Pagination and payment variants are not followed. Missing/invalid/multi-page/mismatched responses are not accepted as new data. Real zero and negative rates are retained. Current rates refer only to published intervals covering the current time; unannounced prices, tariff changes, standing charges and actual contract differences are not filled or inferred.

## Verification and boundaries

[Actual CI 52906124649](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906124649) passed on stock ThingsPanel 1.4.10 (backend 1.4.9), using isolated source candidate `15c72c4` and private TLS synthetic data: current negative and next zero prices, UTC half-hours, VAT conversion, provenance, authenticated tenant and exact persisted voucher, binding, current/history/online, unbinding, and exactly one accepted source GET. Offline regressions cover wrong region/auth, pagination and null/missing behavior, DST and duplicate JSON keys. This CI verifies the independent source build and synthetic stock flow, not a live Octopus service, customer account, current actual tariff or contract, or 503/recovery. Availability of the final artifact depends on the official signed catalog.
