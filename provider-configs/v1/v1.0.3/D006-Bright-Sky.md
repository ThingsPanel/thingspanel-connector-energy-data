# D006 德国 DWD 温度预报 via Bright Sky / DWD temperature forecasts via Bright Sky

**使用范围 / Scope:** ThingsPanel energy-data 1.0.3；仅在官方签名目录实际提供该版本时部署。 Version 1.0.3; deploy only when available in the official signed catalog.

## 中文

面向德国园区、楼宇能源管理、光伏及充电设施等场景，展示柏林示例地点的逐小时室外温度预报（℃），为能源计划参考。不是实况天气、温度传感器测量或设备控制。

- 来源：Deutscher Wetterdienst（DWD）的开放气象预报数据，经 [Bright Sky 文档](https://brightsky.dev/docs/) 所述公开接口提供。开放 DWD 数据适用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)，依据 [DWD 法律声明](https://www.dwd.de/EN/service/legal_notice/legal_notice.html) 和 [DWD 署名指引](https://www.dwd.de/EN/service/legal_notice/templates_dwd_as_source.html)，保留文本来源 “Source: Deutscher Wetterdienst; via Bright Sky”、来源链接和变更说明。第三方图像、未开放的数据、商标或 DWD 标志不属于本配置的许可范围；不得暗示 DWD 或 Bright Sky 背书。软件 Apache-2.0 不替代数据权利。
- 使用 [柏林温度预报 API 凭证](api-examples/D006-Berlin.forecast.voucher.json)。该公开示例坐标 52.52, 13.4，不代表实际站点或真实设备。source_id 固定为 dwd-berlin-alex-public，保留 provider_id dwd-brightsky。示例 outer voucher 为 967 字节，energy_config 是 JSON 字符串；按[通用接入步骤](README.md)通过正式租户 API 保存，不附加不必要的空认证字段，不将额外字段硬塞、截断或修改身份。
- 隐私：配置的经纬度会随请求发送给 Bright Sky；根据其 [隐私政策](https://brightsky.dev/privacy/)（2026-12-29），含坐标的请求 URL 可能记入不含 IP 地址的普通日志（最长 14 天），发生错误时请求 URL 还可能进入 Sentry 分析记录（最长 90 天）。请选择经业主批准的公开参考地点，不要发送住址或敏感站点的精确坐标。
- 公开实例不需要 API key。采用 HTTPS GET /weather、lat/lon、max_dist=15000、tz=Europe/Berlin、units=dwd。组件按德国当地日历产生 date/last_date（今天至两日后边界），仅选择明确标识为 forecast 的来源，逐小时有效区间规范化到 UTC。终止或 null 记录省略，不把历史或当前类型的来源作为预报，不填造数值。改变地点或来源应先独立核对接口和许可；本例不宣称覆盖所有德国地点。
- 3600 秒刷新，同来源组 brightsky-dwd 请求间隔至少 60 秒。不得为获取更高频率而缩短；集中接入、缓存，统一管理共用 IP 配额，尊重供应商当前条款和退避。正常平台配置明确的批准网络 CIDR，不关闭 TLS 验证。
- 展示温度当前有效区间、下一区间、来源/许可、receipt 时间和缺口。series_type=forecast、metric=temperature、unit=C。fetched_at/observed_at 是接收时间，不是预报发布时间或测量时间；不能用于账单、实况气象保证或自动控制。

柏林示例基线已通过 ThingsPanel 1.4.10 合成 HTTPS 接入、发现、绑定、当前/历史、在线与解绑检查。未验证真实供应商结果或中断恢复；适用版本以官方签名目录实际提供的制品为准。

## English

Use the Berlin example's hourly outdoor temperature forecast (°C) for energy planning in campuses, buildings, solar installations and EV charging sites. It is a forecast, not a weather observation, temperature-sensor measurement or control signal.

- Source: open Deutscher Wetterdienst (DWD) forecast data through the public [Bright Sky API](https://brightsky.dev/docs/). The open DWD data uses [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) under the [DWD legal notice](https://www.dwd.de/EN/service/legal_notice/legal_notice.html) and [attribution guidance](https://www.dwd.de/EN/service/legal_notice/templates_dwd_as_source.html). Preserve the text credit “Source: Deutscher Wetterdienst; via Bright Sky”, a source link and change notice. No third-party imagery, non-open content, logos or trademarks are included; do not imply endorsement. The plugin's Apache-2.0 code license does not confer data rights.
- Use the [Berlin forecast API voucher](api-examples/D006-Berlin.forecast.voucher.json). Coordinates 52.52, 13.4 are a public example, not a real site or device. Retain source_id dwd-berlin-alex-public and provider_id dwd-brightsky. The exact outer voucher is 967 bytes, with energy_config encoded as a JSON string. Follow the [standard tenant API instructions](README.md); do not append unnecessary empty authentication fields, truncate the voucher or change its identity.
- Privacy: Configured coordinates are sent to Bright Sky; its [privacy policy](https://brightsky.dev/privacy/) (updated December 29, 2026) explains that request URLs containing coordinates may be logged without IP addresses (up to 14 days), and URLs associated with errors may be retained in Sentry diagnostics (up to 90 days). Choose an owner-approved public reference point, not the precise coordinates of a home or sensitive site.
- The documented public instance requires no API key. It uses HTTPS GET /weather with lat/lon, max_dist=15000, tz=Europe/Berlin and units=dwd. The connector generates local date/last_date (today to the boundary two days later), joins only explicitly forecast source records and normalizes their hourly validity periods to UTC. Ended or null records are omitted; observation records and fabricated values are not used. Confirm the source and rights separately before changing the site; this example does not assert coverage of every German location.
- Poll every 3600 seconds with a shared brightsky-dwd gap of at least 60 seconds; do not accelerate requests. Centralize ingestion, caching and egress-IP quota management; honor current provider terms and backoff. Use the administrator-approved target CIDRs and retain TLS verification.
- Show current/next validity periods, receipt time, gaps and provenance. series_type=forecast, metric=temperature and unit=C. fetched_at/observed_at are receipt times, not forecast issue or physical observation times. The output is not for invoices, actual weather guarantees or automatic control.

The Berlin baseline passed ThingsPanel 1.4.10 synthetic HTTPS connection, discovery, binding, current/history, online and unbind checks. Live-provider results and outage recovery have not been verified; availability is governed by the actual artifact in the official signed catalog.
