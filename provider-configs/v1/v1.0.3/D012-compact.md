# D012 Energinet 丹麦碳强度预测紧凑配置 / Danish carbon-intensity forecast compact profiles

现有正式 1.0.2 的 [使用说明](../D012-energinet-co2/README.md) 和 [完整 DK1/DK2 API 凭证](../api-examples/README.md) 保持不变。1.0.3 指南提供与其原配置、身份等价的紧凑选择器，[DK1](api-examples/D012-DK1.compact.voucher.json) 和 [DK2](api-examples/D012-DK2.compact.voucher.json) 各为 141 字节，不需要迁移既有接入点。仅选择自己的获准区域，遵循[正常租户 API](README.md)；请在正式签名目录实际提供该版本之后使用选择器。

[官方 Energinet / Energi Data Service CO2EmisProg](https://www.energidataservice.dk/tso-electricity/CO2EmisProg) 仅为 DK1/DK2 电网碳强度预测、5 分钟 UTC，gCO2/kWh（不是实测碳排或 gCO2e/kWh）。[官方 CC BY 4.0 条款](https://www.energidataservice.dk/terms-and-conditions) 要求保留归因、来源及数据变换说明，不包含丹麦电价。900 秒查询，组间隔 300 秒；集中缓存，管理多实例、共出口 IP 的额度，不让终端分别轮询。不得更改许可、区域、来源和身份或提高请求频率。显示有效期、接收时间和预测值，不用于实际碳排核算、账单或设备控制。

DK1/DK2 分别通过 1.4.10 合成平台时序流程验证，原版正式 1.0.2 的独立验收和发布状态不变。整合版本以官方签名目录实际提供的制品为准。

## English

The existing official 1.0.2 [guide](../D012-energinet-co2/README.md) and [full DK1/DK2 API vouchers](../api-examples/README.md) remain unchanged. Version 1.0.3 supports equivalent compact selectors: [DK1](api-examples/D012-DK1.compact.voucher.json) and [DK2](api-examples/D012-DK2.compact.voucher.json), 141 bytes each. Existing access points do not require migration. Select your authorized region and use the [normal tenant API](README.md). Use the selectors after the version is available from the signed catalog.

[Official Energinet / Energi Data Service CO2EmisProg](https://www.energidataservice.dk/tso-electricity/CO2EmisProg) is a DK1/DK2 five-minute UTC grid carbon-intensity forecast in gCO2/kWh, not measured emissions or gCO2e/kWh. The [official CC BY 4.0 terms](https://www.energidataservice.dk/terms-and-conditions) require attribution, source and change notices; Danish electricity-price data is excluded. Poll every 900 seconds with a minimum shared gap of 300 seconds, centralize caching and manage all instances sharing an egress IP together rather than per-terminal requests. Do not change the license, region, source, identity or accelerate requests. Display validity periods, receipt time and forecast values, not emissions accounting, invoices or device control.

DK1/DK2 separately passed ThingsPanel 1.4.10 synthetic-source series flows, and the independent acceptance and publication of 1.0.2 stay unchanged. Availability of the integrated version depends on the actual artifact in the official signed catalog.
