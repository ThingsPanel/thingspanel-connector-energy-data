# Octopus Agile 公开购电电价（GB-C）接入指南

本指南适用于 energy-data 1.0.4，仅在 ThingsPanel 正式签名安装目录实际提供该版本时使用；如暂不可用，请使用 [1.0.3 指南](../v1.0.3/README.md)。

[English](D035-Octopus-Agile-GB-C.en.md)

使用 ThingsPanel 能源数据插件，在经用户授权的独立网络中读取英国 Octopus Energy Agile 的公开分时购电单价，展示已公布的当前、下一时段及当天/次日价格计划。适合查看低价/负价时段，辅助用电规划。仅支持本指南中经核对的一个产品/区域，不包含电力控制、订购、账户消费、站点计费或第三方数据转售。

## 支持范围

- 公共产品代码：`AGILE-FLEX-22-11-25`。
- 单寄存器进口电价代码：`E-1R-AGILE-FLEX-22-11-25-C`，大不列颠 DNO 区域 C。
- [厂商当前 REST API 指南](https://docs.oegb-kraken.energy/rest/guides/endpoints/)列出该历史产品示例，使用 `standard-unit-rates` 端点的 `value_inc_vat`（含 VAT 英便士/kWh）。插件数值乘以 0.01 转为 GBP/kWh，保留负价和实际零值，不从未含税价格推算。

公开示例不意味着该历史产品仍在售、适用于当前用户合同或实际费用等于接口单价。请用户从自己的合同/供应商页面核对产品及区域；若不匹配，此配置不得使用，不改路径、区域或费率猜测。不需要提供任何账户名、API Key、地址、MPAN 或电表数据。[厂商公开 API 介绍](https://octopus.energy/blog/agile-smart-home-diy/)和[技术研讨说明](https://octopus.energy/blog/supergroup-smart-home-tariff-masterclass/)支持用户利用公开价格自行接入，但不意味着取得数据再分发、转售、品牌背书或付费服务授权。

## 配置步骤

1. 确认 1.0.4 已在 ThingsPanel 官方签名目录中提供后，安装相应版本及架构。管理员在 `ENERGY_DATA_ALLOWED_CIDRS` 仅允许用户已获准的官方服务实际目的地址。采用租户独立网络/实例与出口限制、核实 DNS/TLS；不要使用测试 CA、代理跳转、任意目的网段或匿名公网共享服务。
2. 采用 [通用租户服务接入 API 指南](../v1.0.3/README.md#安装和接入--installation-and-connection) 创建 Energy Data 服务接入点。保持 `auth_type:none` 和空认证字段；不要让 1.4.10 通用 GUI 的 manual/auto 覆盖匿名认证。energy_config 的 JSON 字符串内容如下：

   ```json
   {"profile":"D035/GB-C"}
   ```

   可直接复用 [原完整 API voucher](../next-review/D035-GB-C.compact.voucher.json)（去尾换行后 142 UTF-8 字节）作为请求的字符串字段，不作嵌套对象。保持完整 voucher ≤999 字节及 body operation_key 与请求头 Idempotency-Key 相同；若结果不确定则读原操作记录。这个 compact profile 无需把完整厂商 URL、账户凭据或额外字段写进表单。仅适用于精确产品和区域，不修改来源、币种、VAT 映射或认证方式。默认 1800 秒采集，插件进程内公共 API 共享最小间隔 60 秒；这不是厂商公开额度，运营方必须确保跨租户/实例的实际限制。遇限流或拒绝应尊重供应商响应，不通过切换地址或账号绕过。
3. 按正常发现、绑定 Energy Data 设备流程，将价格数据关联到租户物模型。主要遥测：`current_value`、`next_value`、各自 `*_valid_from` / `*_valid_to`、`has_current`、`has_next`、`series_json`、`interval_count`、`gap_count`、`provider_id`、`source_id`、`region`、`unit`、`fetched_at` 与 `observed_at`等。单位 GBP/kWh，系列为 `scheduled`（已公布的单价计划），不是测量能耗或结算金额。未公布的时段应显示缺失，不填 0、不插值。

## 时间和完整性约束

每次请求按 Europe/London 本地今天零点至后天零点的两个日历日生成 `period_from` 和 `period_to`（UTC RFC3339 格式），适用于夏令时切换。每条必须为明确 UTC 的 30 分钟电价区间，排序后禁止重复、重叠、窗口外数据；`page_size=200`，要求 `next` 与逐条 `payment_method` 字段存在且严格为 JSON `null`，响应 `count` 等于记录数，记录数不超过 98（两日跨秋季夏令时最长 49 小时）。不追踪分页或选择其他付款类型；缺失/无效/多页/字段不匹配时拒绝新数据。真实负价和零价保留，不视为缺失。当前价仅对应覆盖当下的已公布区间；未来未公布时段、供应商变价、附加费或现行合同差异不会通过推算解决。

## 已验证与未验证

[实际 CI 52906124649](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906124649) 使用原版 ThingsPanel 1.4.10（后端 1.4.9）与经过核对的独立源码 `15c72c4`，在私有 TLS 合成环境验证当前负价、下一时段零价、UTC 半小时区间及 VAT 换算、来源信息、租户认证与精确接入凭证持久化、绑定、当前/历史/在线、解绑和单次采集请求全部通过。离线回归亦验证错误区域/认证、分页、空值及缺失、夏令时和重复 JSON 键拒绝。该 CI 仅验证独立源码构建及合成平台流程，不包含真实 Octopus 服务、账户、当前市场报价、合同或 503/恢复。最终成品可用性以正式签名目录为准。
