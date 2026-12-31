# D014 Energy-Charts / SMARD 日前市场电价 / Day-ahead market prices

**使用范围 / Scope:** ThingsPanel energy-data 1.0.3；仅在官方签名安装目录实际提供该版本时部署。 Version 1.0.3; deploy only when actually available in the official signed catalog.

## 中文

为欧洲园区 EMS、充电设施和家庭能源管理提供日前批发市场价格参考。仅覆盖下表明确列出的 SMARD 来源市场和数据字段；不是零售合同电价、含税费率、结算依据或设备控制服务。

- 来源：Fraunhofer ISE Energy-Charts 的 [公开 API](https://api.energy-charts.info/)，SMARD / Bundesnetzagentur 市场价格数据。许可明确为 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。保留 “Bundesnetzagentur | SMARD.de, provided via Fraunhofer ISE Energy-Charts”、来源链接及数据变换说明。只接入接口返回的确切许可文本：CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de。许可缺失、矛盾或不认识的文本、非获准市场、标记废弃的接口或单位异常均不得接入；不把该许可扩展到 Energy-Charts 其他数据源、原始数据转售或其他市场。
- 使用下表的对应紧凑配置。只填写精确 profile 选择器，例如 {"profile":"D014/DE-LU"}；外层 voucher 示例已含原表单公共认证字段，DE-LU 为 143 字节。按[正常租户 API](README.md)保存，不需要 API key，不修改来源、单位、市场时区、许可、归因和身份。可选 interval_seconds ≥ 3600、min_request_gap_seconds ≥ 60（仅减慢）、timeout_seconds 1–30；不要使用区域拼接或提高请求频率。
- HTTPS GET /price 的 bzn 固定为所选区域，按该市场当地日历计算 start/end（当天与次日，日期含尾日）。价格的输入单位 EUR/MWh，转换为 EUR/kWh；不是税价、汇率换算或零售账单。15 分钟 UTC 有效区间，允许合法负价格；春秋夏令时按本地日历匹配，不补造缺失区间、不插值。
- 数据刷新间隔 3600 秒，energy-charts 来源组至少共享 60 秒间隔；同 IP 每端点目前文档额度为 2 次/分钟且可能更低，遵守 Retry-After 和供应商最新限制。不同区域共用节流，429 且无有效 Retry-After 时采用保守退避。部署多实例/同出口 IP 时必须统一获准额度与缓存；进程内限制不等于跨实例承诺，不让每个终端单独轮询。
- 选择当前有效区间并显示 current/next、时区、接收时间、数据来源、归因、许可及变更说明。fetched_at 是接收时间，不是市场发布时间，缺失或过期不显示为当前值。

## English

Provides day-ahead wholesale market price references for European campus EMS, charging sites and home energy planning. Only the SMARD-derived market zones and fields listed below are covered. This is not retail contractual pricing, tax-inclusive rates, settlement or actuation.

- Source: [Fraunhofer ISE Energy-Charts public API](https://api.energy-charts.info/) with wholesale market data from SMARD / Bundesnetzagentur. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) applies to the specified data. Preserve “Bundesnetzagentur | SMARD.de, provided via Fraunhofer ISE Energy-Charts”, a source link and change notice. The exact accepted upstream license text is CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de. Reject missing, contradictory or unrecognized license text, unsupported markets, deprecated responses and units that do not match. This license is not extended to other Energy-Charts sources, raw-data resale or unlisted markets.
- Select the exact compact profile voucher below, e.g. {"profile":"D014/DE-LU"}. The outer DE-LU example is 143 bytes and retains the public form fields. Use the [normal tenant API](README.md); no API key is required. Do not override source, unit, market timezone, license, attribution or identity. Optional interval_seconds ≥ 3600 and min_request_gap_seconds ≥ 60 may only slow polling; timeout_seconds 1–30. Do not combine zones or accelerate requests.
- HTTPS GET /price uses the exact selected bzn and that market's local start/end dates (today and tomorrow, inclusive dates). Convert EUR/MWh to EUR/kWh; no tax, FX or retail-billing conversion. Represent 15-minute UTC validity periods, valid negative price values and daylight-saving boundaries. Never fill a missing interval or interpolate.
- Poll every 3600 seconds and keep a shared minimum 60-second energy-charts gap. API documentation describes 2 requests/minute per client IP per endpoint, which may be lower; obey the current provider limits and Retry-After. Distinct zones share this budget and conservative backoff applies to 429 without usable Retry-After. Use one authorized deployment-wide quota and cache when instances share an IP; in-process throttling is not a distributed guarantee. Do not poll from every terminal.
- Display values only for valid periods (current/next), alongside timezone, receipt time, attribution, license and change notice. fetched_at is receipt time, not the market's publication time. Never display missing or expired values as current.

## 获准市场清单 / Approved market-zone list

| bzn | 市场时区 / Local market zone | 紧凑凭证 / Compact voucher | 验证范围 / Verification |
|---|---|---|---|
| AT | Europe/Vienna | [D014/AT](api-examples/D014-AT.compact.voucher.json) | 配置与解析 / configuration and parser |
| BE | Europe/Brussels | [D014/BE](api-examples/D014-BE.compact.voucher.json) | 配置与解析 / configuration and parser |
| CH | Europe/Zurich | [D014/CH](api-examples/D014-CH.compact.voucher.json) | 配置与解析 / configuration and parser |
| CZ | Europe/Prague | [D014/CZ](api-examples/D014-CZ.compact.voucher.json) | 配置与解析 / configuration and parser |
| DE-LU | Europe/Berlin | [D014/DE-LU](api-examples/D014-DE-LU.compact.voucher.json) | 1.4.10 合成接入 / synthetic platform |
| DK1 | Europe/Copenhagen | [D014/DK1](api-examples/D014-DK1.compact.voucher.json) | 配置与解析 / configuration and parser |
| DK2 | Europe/Copenhagen | [D014/DK2](api-examples/D014-DK2.compact.voucher.json) | 配置与解析 / configuration and parser |
| FR | Europe/Paris | [D014/FR](api-examples/D014-FR.compact.voucher.json) | 配置与解析 / configuration and parser |
| HU | Europe/Budapest | [D014/HU](api-examples/D014-HU.compact.voucher.json) | 配置与解析 / configuration and parser |
| IT-North | Europe/Rome | [D014/IT-North](api-examples/D014-IT-North.compact.voucher.json) | 配置与解析 / configuration and parser |
| NL | Europe/Amsterdam | [D014/NL](api-examples/D014-NL.compact.voucher.json) | 配置与解析 / configuration and parser |
| NO2 | Europe/Oslo | [D014/NO2](api-examples/D014-NO2.compact.voucher.json) | 配置与解析 / configuration and parser |
| PL | Europe/Warsaw | [D014/PL](api-examples/D014-PL.compact.voucher.json) | 配置与解析 / configuration and parser |
| SE4 | Europe/Stockholm | [D014/SE4](api-examples/D014-SE4.compact.voucher.json) | 配置与解析 / configuration and parser |
| SI | Europe/Ljubljana | [D014/SI](api-examples/D014-SI.compact.voucher.json) | 配置与解析 / configuration and parser |

上述 15 个市场之外的区域（包括历史 DE-AT-LU）不纳入。DE-LU 的明确正/负许可情况及接入、发现、绑定、当前/历史、在线和解绑在 ThingsPanel 1.4.10 合成 HTTPS 环境中独立验证；其余 14 区为配置和解析回归，不代表各区域实际供应商测试。适用版本以官方签名目录实际提供的制品为准。

Zones outside these 15, including the historical DE-AT-LU, are excluded. DE-LU was independently verified in ThingsPanel 1.4.10 using a synthetic HTTPS source for the positive/negative license cases and connection, discovery, binding, current/history, online and unbind. The other 14 zones have configuration and parser regression coverage, not live-provider acceptance. Installation depends on availability of the actual artifact in the official signed catalog.
