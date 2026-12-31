# D003 aWATTar 奥地利电价 / Austria wholesale price

aWATTar 是 energy-data 1.0.3 已有配置可选的第二个奥地利（AT）数据源；[Energy-Charts/SMARD 的 AT 配置](D014-Energy-Charts.md)仍可独立使用。不需要新插件、设备模板或新镜像。

aWATTar is an optional alternative Austrian (AT) source for the existing energy-data 1.0.3 service. The [Energy-Charts/SMARD AT profile](D014-Energy-Charts.md) remains independently available. No new connector, template or image is required.

## 来源和使用范围 / Source and permitted use

- [官方 API 说明](https://www.awattar.at/services/api)：免费 HTTPS GET，免供应商 API key，公平使用每日 100 次。原始来源为 EPEX Spot 奥地利批发市场，第二天价格按供应商公布更新。保持 aWATTar / EPEX Spot 归因，数据为计划/已公布价格（scheduled），不是现场实测、零售合同含税价、实际账单或结算金额。
- 仅在运营者自身获准的单一部署中直接获取用于用电时段监测和规划；不要托管转售或再分发原始数据，德国不属于本配置可用范围。Apache-2.0 是插件软件许可，不转授上游数据权利。
- 按已公布的完整配置 3600 秒刷新、同一进程同源组至少 1800 秒间隔，保持缓存、遵守 Retry-After。推荐单部署单轮询；不得为规避公平使用增加实例、IP 或重启。官方未声明多安装如何汇总，跨实例/重启/其他程序的总额度不是插件自动保障，运营者须自行协调并确保不超 100 次/日。
- [Official API guide](https://www.awattar.at/services/api): free HTTPS GET, no upstream API key, fair use up to 100 requests/day. The data is Austrian EPEX Spot wholesale scheduled/published price, not a sensor observation, retail tax-inclusive contract rate, customer bill or settlement amount. Preserve aWATTar / EPEX Spot attribution.
- Use the data directly in the operator's own authorized deployment for consumption-period monitoring/planning. Do not provide hosted resale or redistribute raw data. Germany is outside this profile's scope. The connector's Apache-2.0 software license does not grant upstream data rights.
- The published configuration refreshes every 3600 seconds with a minimum group gap of 1800 seconds within one process; preserve caching and Retry-After. Prefer a single deployment and poller. Do not add instances, change IPs or restart to evade the fair-use limit. The vendor does not specify multi-installation aggregation, and the connector cannot enforce an aggregate quota across processes, restarts or other apps; operators must coordinate their usage.

## 接入与查看 / Connect and inspect

1. 管理员通过[官方签名安装目录](https://github.com/ThingsPanel/thingspanel-installer/releases/tag/plugin-connectors-v1.0.20)安装 energy-data 1.0.3，由运营者确认并配置供应商目标地址的精确 CIDR，保留 HTTPS 主机名和证书校验。
2. 直接采用原 PR5 已公开 [D003-AT.voucher.json](../api-examples/D003-AT.voucher.json)（无需修改）。按照[通用服务接入 API 指南](README.md#安装和接入--installation-and-connection)，将原文件 JSON 文本作为 voucher **字符串**发送，不将其作为嵌套对象，不用 manual/auto 覆盖 auth_type:none。原始完整 voucher 去除文件尾换行后为 907 字节；请求处理结果不确定则核对原操作键。租户会话令牌由安全客户端传入。
3. 通过既有发现、绑定流程选择稳定的 remote_id（awattar-at）及返回的外部 device_number。每个用户数据源避免重复创建接入点。查看 current_value、next_value、has_current、has_next、有效起止时间、series_json、gap_count、fetched_at/observed_at 及来源归因。源时间戳和实际区间（毫秒 epoch）规范化为 UTC，按 Europe/Vienna 本地日历计算查询窗口；EUR/MWh 转换 EUR/kWh，保留负价和零价；不填补缺口、不过期后继续使用旧价。

1. Install energy-data 1.0.3 using its [official signed installer catalog](https://github.com/ThingsPanel/thingspanel-installer/releases/tag/plugin-connectors-v1.0.20). Configure the operator-approved exact provider CIDR, keeping HTTPS certificate and hostname checks.
2. Reuse the unchanged [D003-AT.voucher.json](../api-examples/D003-AT.voucher.json) from PR5. Follow the [standard tenant service-connection API guide](README.md#安装和接入--installation-and-connection), passing its original JSON text as the voucher **string**, never a nested object. Do not replace auth_type:none with manual/auto. The full voucher without its file trailing newline is 907 UTF-8 bytes. If creation is uncertain, read back the original operation key. Supply the tenant token through a secure client.
3. Use normal discovery and binding with the stable remote_id (awattar-at) and the external device_number returned by the platform. Avoid duplicate access points for the same user source. Inspect current/next values, availability flags, validity windows, series, gap count, fetch/observation receipt times and provenance. Epoch-millisecond source intervals are normalized to UTC; the query uses the Europe/Vienna local calendar. Prices convert EUR/MWh to EUR/kWh, preserving negative and zero prices; no interpolation or use of expired values.

## 验证 / Verification

[ThingsPanel 1.4.10 平台接入验收 CI 52897985877](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52897985877) 通过：正式 P014 1.0.3 精确应用二进制，隔离测试 HTTPS 接口（不调用实际供应商）、租户接入凭证保存及读回、设备发现与绑定、当前/下一价格及单位、归因、历史记录、在线、解绑和一次源 GET。另有[正式签名目录原包安装验收](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52896684226)。这是基础接入流程的合成验证，并非实际供应商数据保证，也不涵盖长时间故障后的恢复。

[ThingsPanel 1.4.10 stock lifecycle CI 52897985877](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52897985877) passed using the exact released P014 1.0.3 application binary with an isolated synthetic HTTPS endpoint (no supplier call): tenant voucher storage/readback, discovery/binding, current/next prices and units, provenance, history, online status, unbinding, and one source GET. The [official signed raw on-demand installation test](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52896684226) is separate. This is a synthetic baseline connection check, not a live-provider data assurance or long-outage recovery test.
