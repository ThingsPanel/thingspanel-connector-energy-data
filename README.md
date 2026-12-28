# ThingsPanel Energy Data | TP-819-v2 P014

免费、只读的能源时序服务接入基础能力。统一电价、碳排强度、功率/能量预测、温度和辐照度的时间区间、单位及缓存。不是电网控制器，不发送控制命令，也不包含任何已上线的第三方供应商。provider-configs/v1 提供首批 D003、D012、D013、D014、D024 五项区域配置和合成测试；其官方许可、可用区域、公开 schema 检查和阻塞见该目录说明。先按供应商接口文档和授权形成受控配置，再完成每个 D001–D055 服务配置的独立验证。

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

未支持 cent/kWh、混合币种、跨单位数组、特殊税费/碳基准转换、通用分页或动态汇率；先留证据再扩展，不能假设上游接口。外部 API 著作权/条款/密钥和速率限制必须按供应商逐一获得或确认。未以 P014 连接生产供应商；少量已合法公开的 schema 经独立只读查询核对。未开发 Open-Meteo 气象现况已有仓。

- success_path/success_value：可选，存在时严格匹配字符串应用层成功标识。interval_seconds 默认 300（60–86400），timeout_seconds 默认 10（1–30）；429/503 Retry-After 与逐次失败退避；缓存按完整归一化配置及凭据哈希隔离，不输出密钥。缓存中的当前/下一区间切换无需额外 HTTP 请求；TTL 到期重取，失败即不再发送过期旧值，标离线；缓存内所有数据仍必须按对应有效期使用。

### 首组供应商配置新增约束

- record_mode：array（默认）、object（如最新单记录）或 parallel_arrays（根 timestamp/value 数组严格等长、固定长度区间；不填 records_path、end_path）。
- query_window：按 market_timezone（未设置时 source timezone）进行本地日历偏移；mode=local_date 或 unix_ms，start_offset_days/end_offset_days 生成受控 start/end，不与已有 start/end 重复。local_date 的结束日期是否含整日按供应商文档设置，不等同时间戳边界。
- root_guards/record_guards：严格的根/字段 JSON Pointer 校验，equals 指 JSON scalar，contains 只用于字符串授权元数据；不匹配整批拒绝。lock_auth 禁止覆盖供应商固定认证类型和 header。
- rate_group/min_request_gap_seconds 为同进程共享节流，不同接入点同组共享429等待。多副本同 IP 必须在部署侧共用额度控制；重启计数不持久化。region、market_timezone、attribution、data_license、data_source_url 可在安全遥测中注明来源。数据经UTC/单位规范化的改变说明同时上报。

## 遥测与安全语义

采集成功：provider_id、source_id、metric、series_type、unit、source_timezone、fetched_at、interval_count、gap_count、series_json（含 UTC start/end/value 的紧凑 JSON 字符串）、has_current/has_next 和存在时的 current_value/current_valid_from/current_valid_to、next_value/next_valid_from/next_valid_to。observed_at 为采集时间，不是历史时段的物理观测时间。历史/未来序列作为区间数据传出，不修改平台已有历史遥测时间戳，不把预测标为实测。series_json 最大 64KiB，平台字符串长度和历史查询行为待验收。消费者必须核对 has_current 和 current_valid_to；在空档/过期后 current_value 不再上报，后端若保留旧字段不可将其当有效。空档只报告 gap_count，不创建虚构记录。失败只发送设备状态离线，不发送正常测量值。

设备绑定/解绑、配置和凭据变更通过现有 ThingsPanel SDK v1.1.0 托管身份对账，实现每个绑定自己的 MQTT token；发现结果的 protocol_config 同时携带 remote_id 与原始 device_number，供 v1.4.10 平台判定绑定状态；平台命名空间设备号在运行对账中另存，不覆盖外部发现号。旧版已绑定且缺少原始号的记录需按平台授权流程更新绑定，不能以自动补假值声称读回已修复。HTTP 来源凭据与平台身份独立。校验失败不保留错误配置，解绑后清理无引用缓存；网络访问按明确批准 CIDR 限制。不支持任何设备命令/写入。

## 安装预备

- 本地离线 SDK 服务：CONNECTOR_SERVICE_IDENTIFIER=energy-data CONNECTOR_INSTANCE_ID=local-demo CONNECTOR_LISTEN_ADDR=:9001 go run .
- 管理员按现有服务插件安装指南配置真实镜像及版本；device-connector.yaml、plugin-catalog-entry.example.json 为待发布清单，仿真占位镜像不能用来部署。容器构建：docker build --build-arg APP=connector -t energy-data:local .（本次未实际 Docker 构建/部署）。
- 平台注入 CONNECTOR_SERVICE_IDENTIFIER、CONNECTOR_INSTANCE_ID、THINGSPANEL_BACKEND_URL、TP_PLUGIN_RUNTIME_TOKEN 或 TP_PLUGIN_RUNTIME_TOKEN_FILE、TP_MQTT_BROKER，并由操作方设置 ENERGY_DATA_ALLOWED_CIDRS 与 SERVICE_SYNC_INTERVAL。
- 租户选择服务接入、按获授权的供应商文档填 energy_config、独立凭据、发现并绑定 remote_id。在授权隔离环境核查历史时段、数据长度、MQTT ACL、时间线、重连及权限；不得在生产环境未验收时上线。供应商完成与阻塞按 provider-configs/v1/acceptance.json 标记，仍需平台和授权实接。

## 来源与测试

本项目复用 P001 第一方 SDK 生命周期、HTTP GET 安全守卫与绑定对账，不复制 evcc 受资助/冻结实现。原 Apache-2.0 许可及第三方通知保留；SDK v1.1.0 历史归档虽无 LICENSE，官方 SDK PR #1 的明确追溯授权包含其确切提交，许可与范围原件已附在 licenses/。P014 新增代码的独立对外许可证仍待所有者确认，见 LICENSE_SCOPE.md；不能以 SDK 授权代替插件发布许可。docs/dedup.md、docs/acceptance.md、docs/test-results.txt 记录查重、测试和边界。未完成真实第三方 API、真机、端到端平台验收，也未正式发布镜像或资源中心。

## 隔离 Linux 平台验收（待执行）

见 [ci/v1410/README.md](ci/v1410/README.md)。仅手动 GitHub-hosted Ubuntu 运行，实际使用官方 v1.4.10 及原版 amd64 Agent；四种合成 HTTPS 能源区间经过正式 API 安装、发现/绑定、当前值、历史值、在线状态、解绑。CI 本地实验镜像仅添加临时合成源公共 CA，禁止推送或发布。

## 新增 JSON 能源时序候选（D025、D033、D035；仅开发分支）
- `record_mode=timestamp_map`：从 records_path 指向的时间戳键/数字值对象形成半开区间；只允许固定 duration_seconds、/start、/value，无记录级单位或 guard；原始 JSON 对象重复键或重叠区间、null、错误值均拒绝，缺测不补。仅指定明确时区的供应商时间戳。
- `timestamp_mode=iso_minute`：仅显式 Z 或 ±hh:mm 偏移的 YYYY-MM-DDThh:mm 时间；旧 rfc3339 严格语义不变。rolling_from_utc=true：在已授权只读端点一个完整 /__from_utc__/ 路径段替换为当前 UTC 半小时整点时间，不允许身份凭据、query、额外动态项或重定向。NESO 区域/邮编只读预报接口用此配置。
- query_window 可用 rfc3339 UTC 终点并仅允许 period_from/period_to，local_date 可明示 date/last_date；其余保持原 start/end，禁止用户定义凭据参数名或静态冲突。以 market_timezone 的自然日计算，跨夏令时按 IANA 处理。
- 电价新增明确 GBp/kWh（英镑便士/千瓦时），规范化为 GBP/kWh 除以100；不推断其他币种/单位。显式 JSON null guard 仅匹配存在且值为 null 的路径；用于禁止不完整分页和有支付方法歧义的 Octopus 样本。
- 仅免费本地自托管的文档接口候选，不能用以代理售卖 API/代替供应商。所有真实厂商配置的适用条款、地域、缺测、限流及来源由 Kit 记录，账户/付费计划不自动使用；扩展分支、合成验收和正式发布需单独核验。
