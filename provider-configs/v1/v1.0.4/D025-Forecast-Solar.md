# D025 Forecast.Solar 光伏功率预报 / Solar production power forecast

本指南适用于 energy-data 1.0.4，仅在 ThingsPanel 正式签名安装目录实际提供该版本时使用；如暂不可用，请使用 [1.0.3 指南](../v1.0.3/README.md)。 / This guide applies to energy-data 1.0.4 when that version is actually available in the official signed ThingsPanel catalog. If unavailable, use the [1.0.3 guide](../v1.0.3/README.md).

## 适用范围 / Scope

Forecast.Solar Public 允许用户直接免供应商 API key 获取自己的单面光伏未来功率预报。官方免费档提供当地今天和明天、1 小时数据；每个出口 IP 的滚动 60 分钟最多 12 次请求。只用于明确获授权的运营者本人自用或自托管部署，不共享任何付费 key，不做托管转售、再分发原始数据或高频代理。商业托管、多个面、更细分辨率、更多预测日、气象/历史等付费功能不属于本配置。保留 Forecast.Solar 来源链接，插件 Apache-2.0 软件许可不转授供应商数据权利。

Forecast.Solar Public provides anonymous, no-key solar production forecasts for the operator's own authorized single PV plane, today and tomorrow, 1-hour resolution. The official public limit is 12 calls per rolling 60 minutes per egress IP. Use direct access in the operator's own authorized or self-hosted deployment only, no shared paid key, hosted resale, raw data redistribution or high-rate proxying. Commercial hosted access, more planes, greater resolution, longer horizons, weather or historic paid features are outside scope. Preserve Forecast.Solar attribution; the connector's Apache-2.0 software license does not grant upstream data rights.

Official [public plan and developer notes](https://forecast.solar/pricing), [account models and rate limits](https://doc.forecast.solar/account_models), [estimate API and period semantics](https://doc.forecast.solar/api:estimate), [Swagger descriptor](https://api.forecast.solar/swagger.yaml).

## 接入 / Setup

1. 确认 1.0.4 已在 ThingsPanel 官方签名目录提供后再安装。管理员配置运营者批准的供应商目标精确 CIDR，禁止 /0 和管理网，保留正常 HTTPS 证书和主机校验。
2. 只使用运营者明确同意传输的真实站址经纬度、组件倾角、方位角、装机峰值 kWp，先确认数据来源适用且网络可达；不要用文档虚构坐标替代实际站点。经纬度、位置和阵列参数属于私有站点信息，会进入供应商 HTTPS 请求路径，不写入公开模板、共享日志、聊天或示例；只在运营者受控配置中保留。方位角 South=0、West=90、East=-90；纬度[-90,90]、经度[-180,180]、倾角[0,90]、方位角[-180,180]、kWp 0.001–100000 且符合官方 0.001 kWp 步进及候选限制。参数使用普通十进制字符串，不用科学计数、编码绕过、猜值或额外路径。
3. 固定 GET JSON 形式为 https://api.forecast.solar/estimate/<lat>/<lon>/<dec>/<az>/<kwp>?time=utc 。仅 time=utc 是本方案使用的文档化查询参数；不添加 key、full、resolution 或其他参数。将这五个原样十进制字符串以 / 连接，计算 SHA256，source_id 为 solar- 加前 20 个十六进制字符，保持稳定。region=site、provider_id=forecast-solar、auth_type:none，锁匿名；其他字段保持本文尾部结构。通过正常租户服务接入 API，将 energy_config JSON 字符串放进完整 voucher，再作为 POST 请求的字符串字段；核对完整 UTF-8 ≤999 字节，不截断。用安全客户端管理租户令牌，按原稳定 operation_key 和 Idempotency-Key 写入，若不确定先读回原操作键。不要用 GUI manual/auto 覆盖上游 none。原候选完整合成输入可通过受控脚本生成；不得直接把模拟位置作为生产配置。
4. 发现、绑定返回的稳定 remote_id 和外部 device_number，然后查看当前/下一有效区间、功率预测 W、源归因及有效时间。推荐单部署单轮询，3600秒刷新，同一进程的 forecast-solar-public 组至少310秒间隔；遵守 Retry-After，未知 429 保守共享暂停一小时。跨实例、IP共享应用和重启后的总体额度由运营者自行协调，不得通过增加实例、换 IP 或重启规避。

1. Install energy-data 1.0.4 only after it is listed in the official signed ThingsPanel catalog. Set the operator-approved exact provider destination CIDR; no /0 or management network; retain standard HTTPS certificate and hostname validation.
2. Enter the real site latitude/longitude, plane tilt/azimuth and installed peak kWp only with explicit operator approval to transmit them to Forecast.Solar, confirming coverage and access. These geometry/location values are private site information and form the provider HTTPS request path; keep them in the operator's controlled configuration, never public templates, shared logs, chat or examples. Azimuth South=0, West=90, East=-90; latitude [-90,90], longitude [-180,180], tilt [0,90], azimuth [-180,180], kWp 0.001–100000 conforming to the documented 0.001 kWp step and candidate limit. Use ordinary decimal strings; do not guess, encode different paths or use scientific notation. No example coordinates should be deployed as a real site.
3. Use only the fixed JSON GET https://api.forecast.solar/estimate/<lat>/<lon>/<dec>/<az>/<kwp>?time=utc . The documented time=utc is the sole query parameter; no paid key, full, resolution or arbitrary parameters. Join the five exact decimal strings with / and hash with SHA256; source_id is solar- plus the first 20 lowercase hex characters. Keep it stable, with region=site, provider_id=forecast-solar and locked anonymous auth_type:none. Preserve the remaining config fields below. Use the standard tenant service API; send the energy_config JSON text as the string inside the complete voucher, then the voucher JSON itself as a string in the POST body. Validate the complete UTF-8 voucher ≤999 bytes; never truncate. Securely supply the tenant token, use matching stable operation_key and Idempotency-Key, and read back the original operation if uncertain. Do not replace the anonymous upstream auth mode with manual/auto in the GUI. Generate with approved site information locally, never use synthetic geometry as a deployed configuration.
4. Discover and bind the stable remote_id and external device_number; inspect current/next validity intervals, forecast W and provenance. Prefer a single deployment and poller: refresh 3600s, same-process forecast-solar-public group minimum310s; honor Retry-After, and conservative group one-hour pause for unknown 429. The operator must coordinate aggregate quota across processes/restarts and other applications sharing the IP; never evade limits through more instances, different IPs or restart.

## 解释区间 / Correct interval interpretation

官方 watts 是从上一时间戳至当前键时间戳的区间平均功率，当前键为结束时刻，不是起始时刻。只保留有明确相邻 UTC 端点且物理间隔恰为一小时的区间，采纳结束键的 W 数值。[start,end)；保留有效零值，负值、无效数字、重复时间、缺少明确 UTC/合法来源时区、超出来源当地今天明天或错误响应拒绝；不假定首端前一小时、不扩展空档或日出日落非一小时间隔，不插值。用 has_current/has_next、current_valid_from/to、next_valid_from/to、series_json、gap_count 与 fetched_at/observed_at 判断有效期。过期、缺测或未来预测不能算现场实测。W 是平均功率预测，不是 kWh、电量结算、控制命令或精度保证。

Official watts represents average power over the interval from the previous timestamp to the key timestamp; the key is the **end**, not the start. Retain only true adjacent explicit UTC endpoints exactly one physical hour apart, using the end key's W value for [start,end). Preserve valid zero; reject negative, invalid or duplicate numeric/timestamp data, missing explicit UTC/valid source timezone, out-of-window keys or failed response. Omit the unproven first period, gaps and partial sunrise/sunset intervals; no interpolation or fabricated values. Inspect has_current/has_next, current/next validity windows, series_json, gap_count and receipt timestamps. Old/missing/future forecast values are not actual site observations. W is predicted average power, not kWh, production measurement, billing, device control or an accuracy assurance.

## 固定配置结构 / Fixed configuration structure

Fill the explicit approved endpoint and its matching source identity; the configuration below uses placeholders and is deliberately not a valid ready-to-deploy voucher. / 仅将授权的实际参数和相应稳定标识填入；下方占位符不是可直接安装的凭证。

    {
      "provider_id":"forecast-solar",
      "source_id":"solar-<first20_sha256_of_exact_five_path_segments>",
      "endpoint":"https://api.forecast.solar/estimate/<lat>/<lon>/<dec>/<az>/<kwp>?time=utc",
      "region":"site","auth":{"type":"none"},"lock_auth":true,
      "interval_seconds":3600,"timezone":"UTC","market_timezone":"UTC",
      "metric":"power","series_type":"forecast","input_unit":"W","timestamp_mode":"rfc3339",
      "attribution":"Forecast.Solar","data_license":"Public plan; no redistribution rights asserted",
      "data_source_url":"https://forecast.solar/pricing",
      "record_mode":"timestamp_map","records_path":"/result/watts",
      "start_path":"/start","value_path":"/value","duration_seconds":3600,
      "root_guards":[{"path":"/message/code","equals":0}],
      "rate_group":"forecast-solar-public","min_request_gap_seconds":310
    }

## 验证与可用性 / Verification and availability

2026-12-31 已通过 [D025 精确候选源码 stock ThingsPanel 1.4.10 合成接口验收 52906477055](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906477055)：固定候选源码 b8af760… 的非正式本地构建、隔离测试 HTTPS、真实租户接入凭证保存读回、设备发现和绑定、当前/下一小时 end-key 预测功率及来源、历史记录、在线、解绑和接入清理、一次合成源 GET；未接入真实供应商或真实用户站址。原历史实现的时间戳作为起点会产生错位，已纠正。此 CI 验证的是独立源码构建及合成平台流程；最终成品的可用性以正式签名目录为准。它并未证明真实接口恢复、真机实际发电、长时间故障恢复或供应商 SLA。官网 [Forecast.Solar](https://forecast.solar/) 在 2026-12-31 查阅时显示 PVGIS 新站址服务暂不可用至 1 月 3 日（含该日），亦显示维护提示；正式使用前核对最新官方状态，不把暂时公告当永久故障或已恢复证明。

On 2026-12-31 the [D025 exact candidate-source stock ThingsPanel 1.4.10 synthetic acceptance 52906477055](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52906477055) passed: local non-release build of source b8af760…, isolated test TLS, actual tenant voucher persistence/readback, discovery/binding, current/next hourly end-key power and attribution, history, online, unbinding and access cleanup, one synthetic source GET. There was no live provider request or real user site. The historical incorrect timestamp-as-start interpretation is corrected. This CI verifies the independent source build and synthetic stock flow; availability of the final artifact depends on the official signed catalog. It is not proof of live service recovery, actual production, outage recovery or a supplier SLA. The [Forecast.Solar homepage](https://forecast.solar/) on 2026-12-31 displayed a PVGIS new-location service disruption until January 3 inclusive plus a maintenance notice; recheck the official current status before real deployment. The dated notice is not a claim that disruption is permanent or that service has recovered.
