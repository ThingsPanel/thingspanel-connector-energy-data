# ThingsPanel 能源时序服务 1.0.3 使用指南
# ThingsPanel Energy Series 1.0.3 user guide

本指南适用于 energy-data 1.0.3。安装及配置请以官方签名安装目录实际提供的版本为准；若目录尚未提供 1.0.3，请继续使用已有 [1.0.2 指南](../D012-energinet-co2/README.md)、[Tempo 指南](../tempo/README.md)及[原13份配置](../api-examples/README.md)。

This guide applies to energy-data 1.0.3. Install only a version actually available in the official signed catalog. If 1.0.3 is not available, continue to use the [1.0.2 guide](../D012-energinet-co2/README.md), [Tempo guide](../tempo/README.md) and [original 13 vouchers](../api-examples/README.md).

## 选用数据源 / Choose a data source

| 数据源 / Source | 可用信息 / Information | 配置 / Configuration |
|---|---|---|
| D006 Bright Sky / DWD | 德国柏林示例站点的小时温度预报；hourly temperature forecast for the Berlin example site | [使用说明 / Guide](D006-Bright-Sky.md) |
| D003 aWATTar / EPEX Spot | AT 可选第二来源的计划批发电价（自用直连）；optional second AT scheduled wholesale price source (direct own use) | [使用说明 / Guide](D003-aWATTar-AT.md) |
| D020 EPEX Predictor | 既有十区域 48 小时混合价格规划参考（统一 forecast）；existing ten-region 48-hour mixed-price planning, all forecast | [使用说明 / Guide](D020-EPEX-Predictor.md) |
| D014 Energy-Charts / SMARD | 15 个列明市场的 15 分钟日前电价；15-minute day-ahead wholesale price for 15 named bidding zones | [使用说明 / Guide](D014-Energy-Charts.md) |
| D012 Energinet | DK1、DK2 五分钟 UTC 电网碳强度预测；5-minute UTC grid carbon-intensity forecast | [紧凑配置 / Compact configuration](D012-compact.md) |
| D008 Tempo | 法国独立确认日历颜色与用户自有六档含税合约费率；third-party confirmed calendar colors + six user-provided TTC rates | [现有说明 / Existing guide](../tempo/README.md) |

此前公开的 13 份 [完整 API 配置](../api-examples/README.md)（D003、D012、D020）原样保留。D012 新增的选择器与其原配置语义一致，原配置无需迁移。所有数据源属于同一个 energy-data 服务插件，不需要另外安装插件或导入设备模板。数据用于运营监测、预测展示与计划参考，不执行设备控制、结算或供应商账单生成。

The 13 [existing full API vouchers](../api-examples/README.md) for D003, D012 and D020 remain unchanged. The additional D012 selectors are equivalent to the original provider configurations; migration is not required. These data sources belong to the same energy-data service, not separate plugins or device templates. The data supports monitoring, forecasts and planning, not actuation, settlement or supplier invoices.

## 安装和接入 / Installation and connection

1. 管理员通过 ThingsPanel 正式签名目录安装支持所选配置的 energy-data 版本。配置 ENERGY_DATA_ALLOWED_CIDRS 为运营者批准的供应商目标地址，不使用 /0、平台管理网或不可信地址；保持 HTTPS 证书与主机名验证。
2. 在自己租户中通过正常服务接入 API 查询 GET /api/v1/service/plugin/info?service_identifier=energy-data，取得真实服务插件 ID。1.4.10 的通用图形接入界面可能覆盖匿名认证字段，因此以下示例使用正常租户 API；不要将 manual、auto 写入供应商认证方式。
3. 选择本目录 api-examples 中的一个配置文件。voucher 必须是原样 JSON **字符串**，不是嵌套对象；外层 voucher UTF-8 长度不得超过 999 字节。不得截断、改写许可、区域或来源。租户 token 通过受信客户端的秘密配置传入，不写入文件、URL 或日志。
4. POST /api/v1/service/access 保存接入点。示例 body 中的 operation_key 与请求头 Idempotency-Key 必须相同，且每个接入点使用稳定的键。若响应不确定，先使用 GET /api/v1/service/access/operations/&lt;原键&gt; 读取结果，再决定是否按原键和原内容重试。
5. code=200 且 data.id 存在才表示接入点已保存；随后使用正常发现与绑定流程，选择服务返回的 remote_id 和外部 device_number。平台分配的设备号为独立标识，不替代外部原号。保持 source_id 稳定，同一数据源不要重复建立接入点。

1. Install a compatible energy-data version from the official signed ThingsPanel catalog. Set ENERGY_DATA_ALLOWED_CIDRS to the operator-approved provider addresses, never /0, platform management networks or untrusted addresses; retain TLS certificate and hostname verification.
2. Use your own tenant's standard API to read GET /api/v1/service/plugin/info?service_identifier=energy-data and obtain the real service plugin ID. The generic ThingsPanel 1.4.10 UI can overwrite anonymous authentication fields; use the existing tenant API below instead. Do not use manual or auto as upstream authentication modes.
3. Select one voucher file under api-examples. Send its exact JSON text as the **string** value of voucher, not as another nested object. The outer voucher must be no more than 999 UTF-8 bytes. Do not truncate it or edit the licensed region or provenance. Pass the tenant token via a secure client configuration; never write it to files, URLs or logs.
4. POST /api/v1/service/access. Use the same stable key for body operation_key and header Idempotency-Key when both are supplied, one key per access point. If the outcome is unclear, read GET /api/v1/service/access/operations/&lt;same-key&gt; before another request; keep the original key and request unchanged.
5. API code=200 with data.id confirms the access point was stored. Use normal discovery and binding, retaining the supplied remote_id and external device_number. The platform-assigned device number is distinct. Keep source identity stable; avoid duplicate access points for one source.

### 请求样例 / Example request

在 api-examples 目录运行下列命令。占位符是实际服务插件 ID 和唯一稳定操作键，并非供应商凭据。示例仅生成 body，不执行网络请求。

Run this command in api-examples. Supply the actual service ID and a unique stable client operation key, not upstream credentials. This example generates a request body only; it makes no network request.

    python3 - <<'PY' > body.json
    import json, pathlib
    key = "<unique-stable-operation-key>"
    voucher = pathlib.Path("D014-DE-LU.compact.voucher.json").read_text().strip()
    assert len(voucher.encode("utf-8")) <= 999
    print(json.dumps({"name":"Energy-Charts DE-LU","service_plugin_id":"<installed-service-id>",
                      "operation_key":key,"voucher":voucher}, ensure_ascii=False))
    PY

向自己的租户 HTTPS 接口发送该 body，使用 Content-Type: application/json、真实安全租户会话 x-token，并且 Idempotency-Key: &lt;unique-stable-operation-key&gt; 与 body 一致。不要在命令行历史或共享记录中填实际令牌。

Send that body to your own tenant HTTPS API with Content-Type: application/json, a securely supplied tenant x-token, and an Idempotency-Key equal to the body value. Do not put real tokens in command history or shared records.

## 查看数据 / Interpret the data

绑定后查看 current_value、next_value 及相应有效起止时间，has_current、has_next、series_json、metric、series_type、unit、region、fetched_at/observed_at、attribution、data_license、data_source_url、data_changes。只有当前有效时间区间中的值可作当前参考；不能把历史、已过期、缺失或未来预测当作实测。保留归因与转换说明；原数据许可与插件 Apache-2.0 软件许可相互独立。不同实例和共用出口 IP 的访问量统一管理，集中缓存、尊重上游配额和退避，不让每个终端单独轮询。

After binding, show current/next values, their valid intervals, availability flags, series, metric, series type, unit, region, receipt timestamps and attribution/license/source/change fields. Display a current value only in its effective interval; do not treat historical, expired, missing or predicted data as measured values. Preserve attribution and change notices. The upstream data license is separate from the Apache-2.0 software license. Manage traffic from all instances sharing an egress IP together, centralize caching, respect quotas and backoff, and avoid per-terminal requests.

## 验证范围 / Verification scope

D006 柏林示例单次基础流程与 D014 DE-LU、D012 DK1/DK2 已分别通过 ThingsPanel 1.4.10 合成接口接入和时序展示流程；D014 其他 14 区通过配置和数据解析回归。现有 D008 与其他正式数据源兼容检查通过。整合版本可用性以官方签名安装目录和实际制品为准。这些验证不等同于真实供应商数据保证，D006 未验证实际供应商或服务中断后的恢复。

The single baseline Berlin D006 flow and the D014 DE-LU and D012 DK1/DK2 flows separately passed ThingsPanel 1.4.10 synthetic-source connection and series checks; the other 14 D014 zones passed configuration and data-parsing regressions. Existing D008 and other released profiles passed compatibility checks. Availability of the integrated version is governed by the actual signed-catalog entry and release artifact. These checks are not live-provider assurances; D006 live supplier behavior and outage recovery have not been verified.
