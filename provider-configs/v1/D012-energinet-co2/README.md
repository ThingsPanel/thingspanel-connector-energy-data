# Energinet 丹麦电网碳强度预测（DK1 / DK2）｜ThingsPanel energy-data 1.0.2

适合园区 EMS、充电站及家庭能源管理系统查看按五分钟粒度的碳强度预测区间，辅助运营者选择低碳用电时段。本接入提供能源数据参考，不直接控制设备，不用于碳排清单、碳结算或计费。

## 数据来源和许可

- [Energinet CO2 Emission Prognosis](https://www.energidataservice.dk/tso-electricity/CO2EmisProg)（`CO2EmisProg`），仅 DK1/DK2，5 分钟预测，UTC，`gCO2/kWh`（非实测、非 `gCO2e/kWh`）。
- [Energi Data Service 条款](https://www.energidataservice.dk/terms-and-conditions)允许 CC BY 4.0 数据的复制、修改、分发及商业使用，须保留 Energinet / Energi Data Service 归因、来源链接和数据变换说明，不可暗示官方背书。丹麦 Day-Ahead/Elspot/Imbalance 等电价数据不在此许可范围，也不属于本配置。
- 本接口无需 API key。15 分钟刷新，两个区域共享同一来源组至少 300 秒请求间隔；运营者统一管理多实例及出口 IP 资源，建议集中接入和缓存，而非每个终端轮询。按实际授权及供应商使用条件核对源可用性。

## 安装与接入

1. 管理员从 ThingsPanel 正式签名目录安装 `energy-data 1.0.2`，配置批准的目标网络 `ENERGY_DATA_ALLOWED_CIDRS`。不得使用 `/0`、管理网或不可信地址；保持正常 HTTPS 证书验证。
2. 选择区域完整 API 凭证：[DK1](../api-examples/D012-DK1.voucher.json) 或 [DK2](../api-examples/D012-DK2.voucher.json)。两者可独立使用，均为 978 字节以内的完整 JSON 凭证字符串，不要把 JSON 对象当成字符串字段嵌套，不要改变区域或归因。ThingsPanel 1.4.10 的通用图形接入表单可能覆盖匿名认证字段；使用[正常租户 API 保存完整凭证](../api-examples/README.md)，通过 `GET /api/v1/service/plugin/info?service_identifier=energy-data` 获取插件 ID。
3. POST `/api/v1/service/access`，请求的 `voucher` 为上述文件内容的原样字符串。可选幂等 `operation_key` 与请求头 `Idempotency-Key` 同时使用时必须完全相同；每区一个稳定键。若响应不确定，先查询 `GET /api/v1/service/access/operations/<原键>`，不得擅改键或盲目重试。正常租户凭据由操作者安全提供；不将其写入配置文件、URL 或日志。
4. 使用服务接入的发现和绑定流程保存稳定 `source_id`、`remote_id` 与插件提供的外部 `device_number`，分别绑定 DK1、DK2。平台自身分配的设备编号保留为独立标识。
5. 在设备遥测中展示 `current_value`、`next_value`（单位均为 `gCO2/kWh`）、对应有效起止时间、`has_current`/`has_next`、`series_json`、`fetched_at`/`observed_at`、`region`、`metric`、`series_type`、`attribution`、`data_license`、`data_source_url`、`data_changes`。只有 `has_current=true` 且时段仍有效才能显示当前预测值；不补造缺失区间，不把旧值当作当前值，历史记录为接收时间，非物理碳排测量值。

## 验证范围

实际 stock ThingsPanel 1.4.10 平台 CI [52879576930](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52879576930)（2026-12-31）验证正式 1.0.2 AMD64 应用与测试专用 CA 衍生镜像内应用字节相同，DK1/DK2 均通过真实租户服务接入、发现、绑定、两阶段当前值、历史、在线和解绑。合成私有 TLS 接口使用原字段与查询映射，不调用真实 Energinet，不代表供应商在线数据或真机实测；生产凭证和用量限制未修改。

## English

D012 connects Energinet DK1/DK2 five-minute grid carbon-intensity **forecasts** (`gCO2/kWh`, UTC), not measured emissions or carbon-equivalent intensity. It is intended for energy planning and visualization, not billing or direct device control. The [official CC BY 4.0 terms](https://www.energidataservice.dk/terms-and-conditions) permit commercial reuse with attribution, source and change notices, without endorsement. Danish electricity-price datasets excluded by those terms are not included here. Use the full [DK1](../api-examples/D012-DK1.voucher.json) or [DK2](../api-examples/D012-DK2.voucher.json) keyless API voucher through the [normal tenant API](../api-examples/README.md); keep a stable source ID and an identical body/header idempotency key if both are supplied. Configure only the authorized egress CIDRs, preserve TLS verification and 15-minute polling plus the shared 300-second gap. Display valid current/next intervals, timestamps, freshness flags and provenance, not expired or invented values. The linked stock 1.4.10 acceptance used the exact released application and synthetic private TLS, not live Energinet or hardware.
