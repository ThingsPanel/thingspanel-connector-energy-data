# ThingsPanel 能源时序服务 1.0.4 数据源指南
# ThingsPanel Energy Series 1.0.4 provider guide

本指南适用于 energy-data 1.0.4。只在 ThingsPanel 正式签名安装目录实际提供 1.0.4 时安装；如未提供，请继续使用 [1.0.3 数据源指南](../v1.0.3/README.md)、[1.0.2 指南](../D012-energinet-co2/README.md) 和 [原13份完整配置](../api-examples/README.md)。

This guide applies to energy-data 1.0.4. Install it only when it is actually available in the official signed ThingsPanel catalog; otherwise continue using the [1.0.3 provider guide](../v1.0.3/README.md), [1.0.2 guide](../D012-energinet-co2/README.md) and [original 13 full vouchers](../api-examples/README.md).

| 数据源 / Source | 使用范围 / Scope | 指南 / Guide |
|---|---|---|
| D025 Forecast.Solar Public | 获准自用单面 PV 今天/明天，完整相邻 1 小时平均 W 预测；authorized single-plane today/tomorrow hourly average power forecasts | [双语 / Bilingual](D025-Forecast-Solar.md) |
| D035 Octopus Agile public import tariff | 仅历史产品示例 AGILE-FLEX-22-11-25、GB 区域 C，含 VAT GBP/kWh 计划电价，实际合同须用户核对；exact historical example product and region C scheduled import price, owner must verify applicability | [中文](D035-Octopus-Agile-GB-C.zh-CN.md) / [English](D035-Octopus-Agile-GB-C.en.md) |
| 既有 1.0.3 数据源 / Existing 1.0.3 sources | D006 Bright Sky / DWD、D014 Energy-Charts / SMARD、D012 Energinet、D008 Tempo、D003 aWATTar、D020 EPEX Predictor 与原完整 vouchers；existing sources and full vouchers unchanged | [既有 1.0.3 指南 / Existing guide](../v1.0.3/README.md) |

以上为同一个 energy-data 服务插件的配置，不新增插件或设备模板。既有源保持原已公开范围、原配置及身份；供应商的授权、数据归因、免费使用与频率限制仍分别适用。仅在运营者获准的网络/站址/合同用途内自用直连，不转售或共享原始供应商数据；不把预测或公开价格当现场实测、零售账单、实际结算或设备控制命令。

These are configurations of the same energy-data service, not separate plugins or device templates. Existing source scopes, vouchers and source identities remain unchanged; provider-specific permissions, attribution, usage conditions and rate limits still apply. Use them directly for the authorized operator's own network/site/contract and do not resell or redistribute raw supplier data. Forecasts and public rates are not measured observations, retail bills, settlement or equipment-control commands.

## 安装与接入 / Install and connect

管理员按正式签名版本和架构安装，配置获准的精确 ENERGY_DATA_ALLOWED_CIDRS；保留 HTTPS 正常校验。按[既有标准租户服务接入 API 指南](../v1.0.3/README.md#安装和接入--installation-and-connection)，采用专用完整配置或精确 compact selector；完整 voucher 必须是原样 JSON 字符串且 ≤999 UTF-8 字节，锁定匿名模式 none，不让通用 GUI 的 manual/auto 覆盖。使用安全客户端管理租户令牌，body operation_key 与 Idempotency-Key 请求头相同，稳定发现和绑定原设备身份；不重复建立同一数据源的接入点。

Install the official signed version for the correct architecture, configuring the operator-approved exact ENERGY_DATA_ALLOWED_CIDRS and normal HTTPS validation. Use the [existing standard tenant service API guide](../v1.0.3/README.md#安装和接入--installation-and-connection) with the dedicated full configuration or exact compact selector. The complete voucher is a JSON string of at most 999 UTF-8 bytes. Keep locked anonymous auth none; do not let generic manual/auto GUI settings override it. Handle tenant tokens securely, keep the same operation_key in the body and Idempotency-Key header, retain the stable external identity when discovering and binding, and avoid duplicate access points.

## 版本验证 / Verification

候选 D025 与 D035 分别以独立源码构建通过 stock ThingsPanel 1.4.10 合成验证：[光伏 52906477055](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906477055)、[电价 52906124649](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906124649)。组合源码的 13 份原完整 voucher 配置/身份解析对照一致；不以源码验证代替最终签名制品验收，也不代表真实供应商、实际站址、实际合同或中断恢复已得到验证。可用版本以正式签名目录为准。

Independent source builds passed stock ThingsPanel 1.4.10 synthetic workflows for [D025 52906477055](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906477055) and [D035 52906124649](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906124649). The combined source preserved all 13 existing full voucher parsing/identity results. Source validation is not a substitute for final signed-package acceptance, and does not verify live providers, actual sites, actual customer contracts or outage recovery. Availability depends on the official signed catalog.
