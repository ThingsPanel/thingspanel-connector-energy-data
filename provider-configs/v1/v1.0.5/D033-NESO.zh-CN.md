# D033 — 大不列颠电网碳强度预测

适用于 energy-data 1.0.5。监测电网未来 48 小时碳强度预测（30 分钟时间区间、gCO2/kWh），为自有站点的能源监测、低碳用电时段规划提供参考。大不列颠（GB）范围不包括北爱尔兰；不是全英国（UK）碳强度。预测不是实测排放、电费账单或结算依据，本接入不执行设备控制。

## 选择配置

| 接入范围 | 完整凭证（JSON 字符串） | 默认采集间隔 |
|---|---|---|
| GB 全国 | [D033-national.voucher.json](D033-national.voucher.json) | 3600 秒 |
| 区域 ID 13 | [D033-region13.voucher.json](D033-region13.voucher.json) | 600 秒 |
| 外向邮编 RG41 | [D033-postcode-RG41.voucher.json](D033-postcode-RG41.voucher.json) | 600 秒 |

只支持这三份精确配置，不通过修改 URL、来源 ID、区域或认证方式扩展到其他范围。使用者应选符合自己用途的配置；同一数据源避免重复接入。三个来源在同一插件进程中共享至少 60 秒的请求间隔。这是插件保守节流措施，不是官方配额；多实例/共用出口还需统一限流，并遵守上游当前限流与退避要求。

## 使用条件、归因和安装

1. 启用前，运营者必须阅读并接受当时有效的 [NESO Carbon Intensity API 使用条款](https://github.com/carbon-intensity/terms) 和 [CC BY 4.0 数据许可](https://creativecommons.org/licenses/by/4.0/)，确认授权范围。只用于运营者自有、自托管环境直接调用官方匿名 API，不需要供应商密钥。不得出售、出租、转授权或转售 API/访问权限，不建收费或共享 API 代理，不作为替代官方核心产品，不重分发原始供应商数据，不冒称官方背书或使用其标识。插件自身的 Apache-2.0 软件许可不授予额外供应商权利。
2. 安装正式签名目录中与架构匹配的 energy-data 1.0.5。管理员设置 `ENERGY_DATA_ALLOWED_CIDRS` 为运营者批准的官方目标地址，保持 HTTPS 证书及主机名验证；不使用 /0、平台管理网、第三方镜像接口或不可信地址。
3. 在自身租户通过 [标准接入 API](../v1.0.3/README.md#安装和接入--installation-and-connection) 获得真实服务插件 ID。选上表的完整凭证，读取并去掉末尾换行后将原样 JSON 文本作为 voucher **字符串**（不是嵌套对象）。保留 `auth_type=none`，不让 1.4.10 通用界面 manual/auto 覆盖，不填供应商密钥或其他参数。各凭证低于 999 UTF-8 字节限制。
4. 按标准 API 保存接入，使用相同且稳定的 body operation_key 与 Idempotency-Key；读取实际保存结果，然后发现、绑定设备，保留服务返回的外部设备号。用受信客户端安全传递租户令牌，不写入文件、URL 或日志。
5. 查看 carbon_intensity、forecast、gCO2/kWh、region、current_value/next_value、各自 UTC 有效时间、has_current/has_next、series_json、gap_count 和来源归因。按需以 Europe/London 显示时间，保留 UTC 时间区间。零是有效预测；空档与过期值不作为当前值，不填补缺失或将 actual 替换为 forecast。

展示或使用数据时保留归因：**National Energy System Operator Carbon Intensity API**（[carbonintensity.org.uk](https://carbonintensity.org.uk/)；[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 与 [API 条款](https://github.com/carbon-intensity/terms)），说明插件将来源预测统一为 UTC 有效区间和 gCO2/kWh，来源数据有规范化处理。保留遥测字段 attribution、data_source_url、data_license、data_changes，不暗示官方认可。

## 验证

三个精确代表配置均已在 ThingsPanel 1.4.10 的独立合成 HTTPS 数据源环境通过[源码平台接入验证](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/53073530363)：发现、绑定、预测与归因、当前与历史数据、在线状态、解绑与清理。测试不是实时供应商 SLA 或实际合同/现场保证，正式安装以签名目录和实际制品为准。
