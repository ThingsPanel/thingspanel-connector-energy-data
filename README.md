# ThingsPanel 能源时序服务

能源时序服务（energy-data）面向电价、碳排强度、功率与能量预测、温度、辐照度等获授权的数据源，统一时间区间、时区、计量单位及缓存，提供设备发现、绑定和时序数据展示。插件不提供设备控制，也不包含供应商账号、数据授权或实际结算服务。

## 既有版本 1.0.1 / 1.0.2 数据源与使用范围

- [能源服务接入 API 配置](provider-configs/v1/api-examples/README.md)：aWATTar 奥地利市场电价、Energinet DK1/DK2 碳强度预测及 EPEX Predictor 十个区域。适用于 1.0.1 及保留该配置契约的 1.0.2。按各来源许可、接口、归因、区域和用量限制配置，预测数据不等同于实测。
- [Energinet DK1/DK2 碳强度预测安装与使用](provider-configs/v1/D012-energinet-co2/README.md)：免 API key 的 5 分钟 UTC 预测，CC BY 4.0（保留归因，非实测），适用于正式 1.0.2。
- [供应商配置参考](provider-configs/v1/README.zh-CN.md) 包含其他接口的技术参考；并非都可直接部署。Energinet 电价的授权、Fingrid 的注册、API key 和接口条件，以及 Energy-Charts 的许可校验与凭证容量必须分别确认，未具备条件不得启用。天气现况和其他专用多源配置不在本版本范围内。

## 1.0.3 使用说明 / Version 1.0.3 guide

[双语数据源使用指南 / Bilingual provider guide](provider-configs/v1/v1.0.3/README.md)：Bright Sky / DWD 柏林小时温度预报、Energy-Charts / SMARD 15 个列明市场日前价格、Energinet 紧凑配置，保留既有 Tempo 及原 13 份配置。仅在官方签名安装目录实际提供 1.0.3 时使用；否则继续使用上方 1.0.2 说明。

[aWATTar 奥地利使用说明 / aWATTar Austria guide](provider-configs/v1/v1.0.3/D003-aWATTar-AT.md)：现有 1.0.3 可选第二 AT 批发电价来源（运营者自用直连，100 次/日公平使用）。

[EPEX Predictor 使用说明 / Electricity price planning guide](provider-configs/v1/v1.0.3/D020-EPEX-Predictor.md)：已有十区域混合价格规划参考，统一 forecast（自用直连，不作零售结算）。

The 1.0.3 guide covers Bright Sky / DWD Berlin hourly temperature forecasts, Energy-Charts / SMARD day-ahead prices for 15 named zones, and compact Energinet selectors while preserving Tempo and the original 13 vouchers. Use it only if version 1.0.3 is actually available from the official signed catalog; otherwise continue using the 1.0.2 guide above.

## 1.0.4 使用说明 / Version 1.0.4 guide

[能源数据源使用指南 / Bilingual provider guide](provider-configs/v1/v1.0.4/README.md)：增加 Forecast.Solar 单面小时光伏功率预报与 Octopus Agile GB-C 单一公开购电价配置，保留 1.0.3 既有数据源。仅当官方签名目录实际提供 1.0.4 时使用；否则继续使用上方 1.0.3 指南。

The 1.0.4 guide covers the single-plane hourly Forecast.Solar power forecast and the exact Octopus Agile GB-C public import rate profile, preserving the existing 1.0.3 data sources. Use only when 1.0.4 is actually listed in the official signed catalog; otherwise continue using the 1.0.3 guide above.

## 1.0.5 使用说明 / Version 1.0.5 guide

[大不列颠电网碳强度预测 / Great Britain grid carbon-intensity forecast](provider-configs/v1/v1.0.5/README.md)：增加 NESO 大不列颠全国、区域 ID 13 和外向邮编 RG41 三份匿名直连接入配置；为预测而非实测。使用前运营者须阅读并接受当前官方 API 条款及数据许可，保留来源归因，仅自托管直连，不转售 API 或访问权限。原 1.0.4 及既有配置保留；仅在正式签名目录实际提供 1.0.5 时使用。

Adds three direct anonymous NESO forecast profiles for Great Britain national, region ID 13 and outward postcode RG41. Forecasts are not actual measurements. Operators must read and accept current official API terms and data license, retain attribution, use direct self-hosted access and not resell API access. Existing 1.0.4 and earlier configurations remain unchanged. Use only when 1.0.5 is available in the official signed catalog.

## 法国 Tempo 用户合约电价（1.0.2）

将独立第三方公开确认的蓝、白、红日历颜色与运营者自有六档含税峰谷合同费率（EUR/kWh TTC）组合为有效时间区间。用户自行填写各档费率及合同生效、截止时间；处理 Paris 当地 06:00/22:00 时段和夏令时，不生成未确认或合同有效期外的价格。颜色数据来源为 [calendrier-tempo.fr](https://www.calendrier-tempo.fr/api-tempo)，按 CC BY 4.0 保留归因及转换说明。它不是 EDF 官方价格接口，结果不代替供应商账单。

详见 [法国 Tempo 安装与使用说明](provider-configs/v1/tempo/README.md)。1.0.1 不支持该功能；安装以正式签名目录提供的版本为准。

## 配置契约

服务接入点表单的 energy_config 可粘贴 JSON，或传 JSON 对象。源地址必须为 HTTPS（字面 loopback HTTP 仅限本机 mock）。配置样例：examples/tariff.json；examples/ 中的电价、碳强度和太阳能数据均为本机虚构示例，不能用于真实供应商或实际计费。

**凭据说明（ThingsPanel 1.4.10 / energy-data 1.0.4）：** 已验收的配置均通过匿名方式访问上游。普通接入凭证的独立认证字段（auth_type、auth_username、auth_password、auth_token、auth_header_name）并不等同于安全密钥存储，请勿在其中填入真实供应商密钥或密码，也不要将密钥写入模板/URL。需认证的数据源应在安全存储和授权运行时交付方案经过独立验证后再评估。

**Credential guidance (ThingsPanel 1.4.10 / energy-data 1.0.4):** The validated profiles use anonymous upstream requests. Separate authentication fields in an ordinary service voucher are not a secret store. Do not enter real supplier keys or passwords there or embed secrets in templates or URLs. Evaluate credentialed sources only after secure storage and authorized runtime delivery have been verified.

- source_id：同租户/站点内稳定且每个数据源唯一的标识，避免站点/区域/时间序列用途冲突；provider_id 为来源标识。接入标识和 URL 路径不变时，凭据或倍率等更新不改变发现设备标识。发现只返回 remote_id 和设备名，不返回源配置/密钥。
- endpoint：来源授权的只读 GET JSON API；不支持 POST、URI 带密钥、跨站跳转。运营方配置 ENERGY_DATA_ALLOWED_CIDRS 限制已授权目标网络，禁止 universal /0、链路本地地址。未设平台的本地模式仅默认回环；托管模式必须显式配置。不要使用不可信端点。
- records_path、start_path、value_path：RFC6901 JSON Pointer（记录相对路径）；显式 end_path 或 duration_seconds 二选一。数据须为 1–512 条数组记录；duration_seconds 为 60–604800 秒，仅在上游明确固定间隔时配置。时间均表示有效期半开 [start,end)，不拿返回时间替代实际生效时间。正常零值保留；缺失、null、非法数字、重复、重叠、负碳/辐照或转换溢出整批失败，不编造价格，不插值。
- timezone：IANA 时区，如 Europe/Berlin 或 UTC。timestamp_mode=rfc3339（默认，偏移或 Z 由源明确给出）、unix（秒）、unix_ms（毫秒）、local（设备的无偏移本地时间）。local 必须能唯一对应UTC，DST 重复/不存在时间明确拒绝；要求供应商在真实变化日提供有偏移时间。动态电价按自然日有 23/25 小时也不能假设 24 个有效区间。
- metric：price、carbon_intensity、power、energy、temperature、irradiance。series_type：scheduled（已知计划/价表）、forecast（预测）、actual（实测/历史，拒绝未来起始区间）。每个接入点只对应一种指标与来源性质。若同厂商给出不同指标，使用不同 source_id 和配套配置。
- input_unit：严格以下表。货币单位保留币种，不做外汇转换；CO2 与 CO2e 保持基准不同，不相互代替。原值倍率显式计算。若供应商响应带单位，通过 unit_path/unit_value 严格核对；供应商 unit 名称不同，可按原文档语义选择 input_unit，但不能把单位猜测为真。

| 指标 | 输入 | 统一单位 |
|---|---|---|
| 电价 | ISO三字母币种/MWh、/kWh、/Wh | 同币种/kWh |
| 碳强度 | gCO2e/kWh、kgCO2e/kWh、gCO2/kWh、kgCO2/kWh | gCO2e/kWh或gCO2/kWh |
| 功率预测 | W、kW、MW | W |
| 能量 | Wh、kWh、MWh | kWh |
| 温度 | C、F、K | C |
| 辐照 | W/m2、kW/m2 | W/m2 |

未支持 cent/kWh、混合币种、跨单位数组、特殊税费/碳基准转换、通用分页或动态汇率；不得将未支持的接口格式直接套入。外部 API 著作权/条款/密钥和速率限制必须按供应商逐一获得或确认。实际接口、schema 与额度以获准的数据来源为准；Open-Meteo 气象现况不属于本插件。

- success_path/success_value：可选，存在时严格匹配字符串应用层成功标识。interval_seconds 默认 300（60–86400），timeout_seconds 默认 10（1–30）；429/503 Retry-After 与逐次失败退避；缓存按完整归一化配置及凭据哈希隔离，不输出密钥。缓存中的当前/下一区间切换无需额外 HTTP 请求；TTL 到期重取，失败即不再发送过期旧值，标离线；缓存内所有数据仍必须按对应有效期使用。

### 供应商配置约束

- record_mode：array（默认）、object（如最新单记录）或 parallel_arrays（根 timestamp/value 数组严格等长、固定长度区间；不填 records_path、end_path）。
- query_window：按 market_timezone（未设置时 source timezone）进行本地日历偏移；mode=local_date 或 unix_ms，start_offset_days/end_offset_days 生成受控 start/end，不与已有 start/end 重复。local_date 的结束日期是否含整日按供应商文档设置，不等同时间戳边界。
- root_guards/record_guards：严格的根/字段 JSON Pointer 校验，equals 指 JSON scalar，contains 只用于字符串授权元数据；不匹配整批拒绝。lock_auth 禁止覆盖供应商固定认证类型和 header。
- rate_group/min_request_gap_seconds 为同进程共享节流，不同接入点同组共享429等待。多副本同 IP 必须在部署侧共用额度控制；重启计数不持久化。region、market_timezone、attribution、data_license、data_source_url 可在安全遥测中注明来源。数据经UTC/单位规范化的改变说明同时上报。

## 遥测与安全语义

采集成功：provider_id、source_id、metric、series_type、unit、source_timezone、fetched_at、interval_count、gap_count、series_json（含 UTC start/end/value 的紧凑 JSON 字符串）、has_current/has_next 和存在时的 current_value/current_valid_from/current_valid_to、next_value/next_valid_from/next_valid_to。observed_at 为采集时间，不是历史时段的物理观测时间。历史/未来序列作为区间数据传出，不修改平台已有历史遥测时间戳，不把预测标为实测。series_json 最大 64KiB；使用时核对目标平台字符串长度及历史查询限制。消费者必须核对 has_current 和 current_valid_to；在空档/过期后 current_value 不再上报，后端若保留旧字段不可将其当有效。空档只报告 gap_count，不创建虚构记录。失败只发送设备状态离线，不发送正常测量值。

设备绑定/解绑、配置和凭据变更通过现有 ThingsPanel SDK v1.1.0 托管身份对账，实现每个绑定自己的 MQTT token；发现结果的 protocol_config 同时携带 remote_id 与原始 device_number，供 v1.4.10 平台判定绑定状态；平台命名空间设备号在运行对账中另存，不覆盖外部发现号。旧版已绑定且缺少原始号的记录需按平台授权流程更新绑定，不能以自动补假值声称读回已修复。HTTP 来源凭据与平台身份独立。校验失败不保留错误配置，解绑后清理无引用缓存；网络访问按明确批准 CIDR 限制。不支持任何设备命令/写入。

## 安装配置

- 本地离线 SDK 服务：CONNECTOR_SERVICE_IDENTIFIER=energy-data CONNECTOR_INSTANCE_ID=local-demo CONNECTOR_LISTEN_ADDR=:9001 go run .
- 管理员按现有服务插件安装指南配置真实镜像及版本；device-connector.yaml、plugin-catalog-entry.example.json 为配置示例，仿真占位镜像不能用来部署。正式安装使用签名目录；本地开发构建：docker build --build-arg APP=connector -t energy-data:local .。
- 平台注入 CONNECTOR_SERVICE_IDENTIFIER、CONNECTOR_INSTANCE_ID、THINGSPANEL_BACKEND_URL、TP_PLUGIN_RUNTIME_TOKEN 或 TP_PLUGIN_RUNTIME_TOKEN_FILE、TP_MQTT_BROKER，并由操作方设置 ENERGY_DATA_ALLOWED_CIDRS 与 SERVICE_SYNC_INTERVAL。
- 租户选择服务接入、按获授权的供应商文档填 energy_config、独立凭据、发现并绑定 remote_id。配置时核查历史时段、数据长度、MQTT ACL、时间线、重连及权限；供应商配置与许可限制见 [供应商配置参考](provider-configs/v1/README.zh-CN.md)，未获授权的数据源不得使用。

## 许可和维护

本插件使用 ThingsPanel SDK v1.1.0。软件许可及第三方通知见 LICENSE、LICENSE_SCOPE.md 和 licenses/；软件许可不替代供应商数据许可。开发和验证资料独立保存在 [平台验证说明](ci/v1410/README.md)。

## 正式安装要求

管理员必须在 ENERGY_DATA_ALLOWED_CIDRS 填写精确获准设备或 API 地址的 CIDR，无默认值，不允许 /0 或平台管理网络。正式镜像以非 root UID:GID 65534:65534 运行，绑定按 10s 刷新。
