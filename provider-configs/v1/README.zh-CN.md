# TP-819-v2 · P014 供应商服务配置首组

一份 P014 仓库内维护五个任务 ID，22 个区域配置与对应合成测试 fixture（不是 22 个任务或独立插件）。18 个配置有公开数据/有限开放访问依据；4 个仍有授权、凭据或接口阻塞。所有配置均经实际 P014 decoder 回环 mock 通过，公开状态校验不等同平台安装。

| ID | 配置与进度 | 权利和剩余风险 |
|---|---|---|
| D003 aWATTar | AT 公共 API schema 200；DE 独立离线草稿，封闭真实端点 | AT API 指南允许按公平使用 100 次/天免费、无 key，数据源为 EPEX Spot。默认每小时拉取完整连续两日的 UTC 毫秒起止；接受实际小时或其他上游明确的区间，不固定猜测。一进程共用 900 秒节流，避免大于96次/24h。AT 条款没有明确授予二次分发/转售权，仅限操作者合法直接读取；DE 当前页面仅明确客户免费，用户权益/商用权未证明，不以 AT 授权替代。实际市场电价不是包含税、网络费等的最终用电价格。 |
| D012 Energinet CO2 | DK1/DK2 5分钟预测，CC-BY；一次DK1公共schema 200 | UTC 无偏移的 Minutes5UTC 是区间起点，固定 300s；使用 5 分钟原始预测而不是上游 evcc 代码里未验证完整性的 15 分钟平均。gCO2/kWh，不推断 CO2e。市场时区 Copenhagen，PriceArea 匹配为硬校验。来源每日预测、约15min调整；每15min拉一次/组共享300s节流。官方归因、改变说明、CC BY4.0附在输出。 |
| D013 Energinet price | DK1/DK2 离线配置（封闭真实端点） | 官方条款 DayAheadPrices 明确排除 CC BY4.0；仅技术配置与虚构数据回放，不取真实价格，不把 API 可访问视为授权。固定 15min、UTC TimeUTC 起点、DayAheadPriceDKK DKK/MWh→DKK/kWh，实际电价权利确认后才允许启用真实 endpoint。 |
| D014 Energy-Charts | 15个现行 CC-BY 许可区域；DE-LU public schema 200，其余只离线 | 仅 SMARD/Bundesnetzagentur 授权地区。返回 license_info 必须同时含 CC BY 4.0 和 Bundesnetzagentur \| SMARD.de，unit 必须 EUR / MWh，deprecated=false；平行数组一一配对，当前源固定15min；区域时区生成今天、明天的日期请求。负电价和0均保留、非欧元地区也保留 EUR/kWh。历史合并区 DE-AT-LU 不作为现行报价配置，其他区域私用/内部使用限制不扩到外部或商用。每小时缓存、每进程至少60秒共享节流（官方2次/分钟/端点/IP且动态调节）。更高调用限额需由所有者联系供应商。 |
| D024 Fingrid CO2 | FI，离线 fixture 通过，实际 API 阻塞 | 官方 265 数据集为 Finland 消费用电 CO₂强度估计，每3min，gCO2/kWh，CC-BY4；官方页面示例有 datasetId/startTime/endTime/value；pinned evcc latest 路径仅使用 value，需要用户注册同意条款、API key 和真实 latest 结构实测后才可以启用。配置固定 x-api-key header、无 key 直接拒绝，禁止用 auth_type=none 绕过。每3min拉取，共享10s间隔限制。实际最新已完成区间只上报 latest_completed_*，不冒充当前。 |

配置用法：选择目标 ID 下某一区域 JSON；从该文件中提取 energy_config 对象放入 P014 接入点表单；不可将状态/来源说明混为插件参数。source_id 需在使用站点内稳定且不同地理区域分别标识。严禁将 blocked 的 loopback URL 修改成真实地址，除非获得明确数据权利和独立验证；D024 缺凭据不能启用，测试 token 仅针对本机模拟、绝非账号密钥。真实 API 与配置分离，全部 fixtures 都是人工合成假数据，不含真实价格或业务记录。归因元数据保留，供展示和后续分发合规审查使用。

公开资料和查重证据见 source-evidence.json、dedup-evidence.json；逐任务验收 acceptance.json、配置 hash manifest.json。复跑：在 P014 仓根执行 go test -race -v ./...；TestProviderFixturesAndActualDecoder 将真实生产映射对接临时回环 HTTP 端点，不调用实际 API。另验证跨日、23h/25h DST、价格数组空洞、错区域/单位/授权、空值/数组错配和全组 429。

生产前还需：用户合法 API 权利、公司网络/实例级总量节流（本机限流不能覆盖多副本或外部客户端，重启不持久化计数）、源方单位/时间/区域核对、TLS及凭据隔离、平台 v1.4.10 独立实验台、真实绑设备与MQTT权限、历史/在线和刷新周期验证。未完成部署、审批、正式发布。P014 本次改动后需重新运行平台回归，不能沿用旧代码验收结果。
