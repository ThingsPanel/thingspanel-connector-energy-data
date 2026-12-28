# D006 / D033 候选接入配置（非正式版）

这三项配置仅用于当前 P014 PR #1 的候选代码，不能用于正式 1.0.1。
复用原 energy-data 插件；不新建 D 服务插件或模板仓库。不附带供应商数据、账号、商业访问权。
本目录是新增免费使用配置候选，而不是对其它付费或待核权条目的授权。

## 安装与检查

在经过验收的 ThingsPanel 1.4.10 新版 energy-data 接入服务中，将相应 JSON 文件
的 `energy_config` 对象压缩为 JSON 字符串填入能源数据源 JSON 配置表单。
两种数据源均为匿名免注册，保持 lock_auth=true，不填写凭据。运营方明确批准
真实端点的目标 CIDR（不可用 /0、不可关闭 TLS、不可未经授权转发代理），
按当地部署网络核验 DNS 及服务条款。发现/绑定源后检查当前/下一时段、UTC
有效区间、series_json、gap_count、fetched_at、attribution/data_license/data_source_url
及数据变换说明；在实际数据显示旁呈现来源和许可。不要以抓取时间冒充预测发报时间。

- D006 Germany Berlin 示例是公开位置，不是用户位置，选择运营方批准的实际坐标。
  明确使用 Bright Sky /weather 固定 Germany 范围、max_dist=15000、Europe/Berlin
  正式日期 0..2 天（结束时刻包含）、DWD 摄氏温度，一小时预报时段。
  仅 forecast 类型 source_id 与 sources[] 的对应关系才被接受；历史/当前/synop
  不作为预测，null 跳过，不插值，重复/未知源或错误时区/数值拒绝。
  不产生实时测量结果；0/负数保留。UTC 转换及选择/舍弃记录要披露。
  保守刷新至少 3600s、进程内共享间隔 60s，跨实例限流/合并缓存由运营方负责，
  429 Retry-After、无 SLA。官方没有承诺可依赖的固定配额。
  Bright Sky OpenAPI 2.2.16： https://api.brightsky.dev/openapi.json ；
  https://brightsky.dev/docs/ 公共服务免费无需 API key，底层 DWD 开放地点气象数据
  按 https://www.dwd.de/EN/service/legal_notice/legal_notice.html CC BY 4.0；
  https://www.dwd.de/EN/service/legal_notice/templates_dwd_as_source.html 规定来源显示。
  近数据标注 “Source: Deutscher Wetterdienst; via Bright Sky”，链接
  https://creativecommons.org/licenses/by/4.0/ ，注明上述改变，不用供应商图标或暗示背书。
- D033 两份配置直接复用原 Kit PR #17 aa0c4cdddd573e1338e5e31b5503ee357b16a637
  生成器 region 13 或公开示例 outward postcode RG41；不保存完整邮编。
  只选官方 region 1–17 或用户批准的有效 outward postcode。响应 guard 与输入精确相同。
  30 分钟 forecast、UTC 半小时滚动 48h、gCO2/kWh；不是实时实际排放、
  碳核算、CO2e 或电价。600s 刷新、共享 60s；遵守动态限流、运营方全局合并缓存。
  数据来源 https://carbonintensity.org.uk/ ，API https://api.carbonintensity.org.uk/ 。
  CC BY 4.0 与 API 特定条款同时适用：
  https://github.com/carbon-intensity/terms/blob/25440ec84becde003c22fc40acf8bbe6dedb0980/README.md 。
  不销售/出租/转授权 API 或接入能力，不替代官方服务或暗示背书。只允许用户同意条款
  后在自己部署直接匿名读取，不对外转售供应商数据或提供代理，不上传供应商记录。

所有配置只在合成测试中确认；D006 另做过公开 schema 一次性读取（无公开实际值留存），
不等于真实生产端到端。旧 PR#1 region 合成验收不是当前源或正式镜像验收。详情见
[平台验收计划](../../docs/d006-d033-review-acceptance.md)。
