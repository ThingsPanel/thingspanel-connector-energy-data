# 已安装 energy-data 1.0.1：能源服务接入 API 配置

这些是现有 P014 插件的服务配置，不是设备模板，也不需要另外安装插件。使用正式签名目录安装 energy-data 1.0.1 后，按实际授权配置 ENERGY_DATA_ALLOWED_CIDRS，使用受信 HTTPS。禁止 /0、管理网地址、公开或共享供应商凭证。

|配置|适用范围|
|---|---|
|D003-AT.voucher.json|aWATTar 奥地利公开无 key 市场价格，100 次/日公平使用；每实例3600秒刷新、同源组至少1800秒、不同实例/IP 额度统一由获准使用者管理。仅 EPEX Spot 交易所价格（EUR/MWh 转 EUR/kWh），不是零售合同含税价；不再分发原始数据、不扩展德国。归因 aWATTar / EPEX Spot，来源 https://www.awattar.at/services/api。|
|D020-DE/AT/BE/NL/SE1–4/DK1–2.voucher.json|EPEX Predictor 单用户自托管公平使用。48 小时混合规划参考，整条标 forecast，不是实际结算费率，不声称区分逐点已知/预测。30 分钟查询，统一管理同 IP/多实例配额；不转售、转发原始数据、不保证价格正确。归因 EPEX Predictor / Energy-Charts / ENTSO-E / Open-Meteo。来源 https://epexpredictor.batzill.com/docs。|
|D012-DK1/DK2.voucher.json|Energinet CO2 五分钟 UTC 预报（gCO2/kWh，非实测或 CO2e），CC BY 4.0，保留来源、归因与变换说明。以获准供应商集中缓存部署，不让每个终端直接分别轮询。15 分钟查询，组间隔 300 秒；省略的 timeout_seconds 默认10、end_path 原为空，不改变其他原映射。来源 https://www.energidataservice.dk/tso-electricity/CO2EmisProg 及 https://www.energidataservice.dk/terms-and-conditions。|

## 使用方法（ThingsPanel 1.4.10）

当前 1.4.10 图形界面创建服务接入点会把插件认证字段 auth_type 覆盖成 manual/auto。energy-data 1.0.1 不能将该值当作供应商认证方式。下面使用正常租户服务接入 API，不通过图形界面创建；文件没有用户 token 或真实设备信息。

1. 按管理员的正式安装流程启用 energy-data，使用自己的正常租户 token 访问 GET /api/v1/service/plugin/info?service_identifier=energy-data，取得实际服务插件 ID。
2. 从本目录选择一个获准区域，生成 POST 请求 body。其中 voucher 必须是文件内容的 JSON **字符串**（不是嵌套对象）。示例（在本目录执行，替换占位符）：

   ```sh
   python3 -c 'import json,pathlib; print(json.dumps({"name":"D020-DE","service_plugin_id":"<已安装服务ID>","operation_key":"<唯一稳定操作键>","voucher":pathlib.Path("D020-DE.voucher.json").read_text().strip()}))' > body.json
   curl -fsS -X POST '<本租户平台HTTPS地址>/api/v1/service/access' -H 'Content-Type: application/json' -H 'x-token: <租户token>' --data-binary @body.json
   ```

   token 仅通过受信客户端的秘密配置传入，不写入文件或日志。响应 code=200 且 data.id 存在才代表接入点保存成功。若断连，先 GET /api/v1/service/access/operations/<原操作键> 核对，再决定是否重复提交，保持原键与原内容。
3. 通过既有服务插件设备发现/绑定流程，选取该源的稳定 remote_id 和设备号，统一配置源、region、metric、series_type、unit、fetched_at、interval_count、gap_count、has_current/has_next、current_value/next_value 及有效时段、attribution、data_license、data_source_url。结果过期或存在缺口时不要把旧值、零或未来预报当作实际数据。

这些配置使用发布的 P014 1.0.1 数据解析和现有服务接入 API。D020 适用于规划用途；D003 仅奥地利已核定的直接使用权限，D012 的 [1.0.2 使用说明与双区域独立平台模拟验收](../D012-energinet-co2/README.md) 记录了现有正式应用的测试边界；不代表真实供应商数据保证。其他配置不代表供应商真实数据或平台全生命周期保障。首次部署按实际账户权限、源数据时间、用量额度及现场网络核对，不用于计费和控制。没有在文件中包含真实供应商观测数据。D014 不属于本组配置，使用前需要确认新版的许可证和容量校验。

相关资料：[原版 provider 配置](../README.zh-CN.md)、[D012/D014 原版接口记录](../../../docs/d012-d014-platform-validation.md)、[原任务 D020 配置说明](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/25)。
