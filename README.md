# ThingsPanel Energy Data | TP-819-v2 P014

免费、只读的能源时序服务接入插件 1.0.1。统一电价、碳排强度、功率/能量预测、温度和辐照度的时间区间、单位及缓存。不是电网控制器，不发送控制命令，不自动提供第三方供应商账号或数据权利。provider-configs/v1 提供 D003、D012、D013、D014、D024 区域配置参考；使用前按该目录说明核对供应商许可、区域、接口与数据范围。这些是配置参考，不是已经上线的独立供应商服务。并非所有配置均获准使用：D013 的电价数据许可及 D024 的 API 注册、密钥与接口条件须另行确认；1.0.1 不支持 Tempo 多源六档合约或后续 D025/D035 专用配置。仅在目标接口、许可、数据格式均匹配时使用。

## Tempo 用户合约电价时序（D008）

支持 D008 的后续版本可按运营者自有峰谷六档合约费率和独立第三方确认日历颜色生成法国 Tempo 电价时序。详见 [D008 安装配置与使用说明](provider-configs/v1/tempo/README.md)。1.0.1 不支持 D008；以实际正式签名目录版本为准。

## 运行 / 测试

Go 1.22+：

    go test -race -v ./...
    go vet ./...
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/energy-data .
    go run ./cmd/mock-service
    # 另一个终端：
    go run . -probe-config examples/tariff.json
    go run . -probe-config examples/carbon.json
    go run . -probe-config examples/solar.json

mock-service 仅绑定 127.0.0.1，使用本机时钟生成合成数据，默认端口 18081。三份 examples 都是虚构同一接口的不同数据类型，不能用于真实厂商。运行无写权限，无需 API 账号。

## 配置契约

服务接入点表单的 energy_config 可粘贴 JSON，或传 JSON 对象。源地址必须为 HTTPS（字面 loopback HTTP 仅限本机 mock），非匿名来源的 credentials 通过独立受控 voucher 字段 auth_type、auth_username、auth_password、auth_token、auth_header_name 提供，不嵌入模板/URL。配置样例：examples/tariff.json。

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

### 首组供应商配置新增约束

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
- 租户选择服务接入、按获授权的供应商文档填 energy_config、独立凭据、发现并绑定 remote_id。配置时核查历史时段、数据长度、MQTT ACL、时间线、重连及权限；供应商配置参考和许可限制见 provider-configs/v1/acceptance.json，未获授权的数据源不得使用。

## 来源与测试

本项目复用 P001 第一方 SDK 生命周期、HTTP GET 安全守卫与绑定对账，不复制 evcc 受资助/冻结实现。原 Apache-2.0 许可及第三方通知保留；SDK v1.1.0 历史归档虽无 LICENSE，官方 SDK 已合并的许可范围声明覆盖其确切提交，许可与范围原件已附在 licenses/。第一方 Apache-2.0 许可范围见 LICENSE_SCOPE.md；SDK 授权不替代供应商数据许可。开发记录见 docs/dedup.md、docs/acceptance.md、docs/test-results.txt。

## 开发测试

开发验证流程见 [ci/v1410/README.md](ci/v1410/README.md)，测试用 CA 不属于正式镜像。

## 正式安装要求

管理员必须在 ENERGY_DATA_ALLOWED_CIDRS 填写精确获准设备或 API 地址的 CIDR，无默认值，不允许 /0 或平台管理网络。正式镜像以非 root UID:GID 65534:65534 运行，绑定按 10s 刷新。
