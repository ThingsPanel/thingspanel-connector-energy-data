# P014 查重（2026-12-27 北京时间）

- GitHub：实时 gh repo list ThingsPanel --limit 400 --json name,description,url 返回 251 个可见仓库。名称与描述查询 energy/weather/meteo/tariff/forecast/electricity/carbon/co2/电价/碳排/天气：现有 thingspanel-plugin-qweather、thingspanel-plugin-open-meteo、weather-plugin、thingspanel-device-connector-openweathermap；无 energy-data/tariff/electricity/carbon 集成专仓。
- 开放 PR：gh api search/issues（org:ThingsPanel is:pr is:open + energy-data/tariff/Open-Meteo/electricity/forecast）每个 0。
- 现有 Open-Meteo README 明示按经纬度获取当前天气，不提供未来预报：[仓库](https://github.com/ThingsPanel/thingspanel-plugin-open-meteo)，不重复开发、不把气象接口当能源计费。
- 资源中心公开 API https://r.thingspanel.cn/api/market/templates?page=1&page_size=100 返回 16 份公开模板，均没有能源时序服务精确项；旧气象插件沿用。用户私有租户及未公开分支未扫描，平台安装前再次核查。
- 本地 P001 HTTP Poll 已提交 d53c0b2a858669f2b4ae8e4d066ef29aecfa9727，支持当前快照 JSON GET/认证/分页，但不定义能源时序的 start/end、完整时段缓存、时区、未来预报与单位语义。本项目复用第一方 SDK 生命周期、HTTP 网络安全守卫，新增区间数据规范化与端点配置能力；不新建 55 个服务配置仓。
- 本次只建立 P014 共享能力。D001–D055 各独立供应商的接口权利、价格、配额、字段、实际生产 API 待逐项核实；不复制 evcc 收费/赞助功能及待核权实现，不发布具体第三方 API 支持声明。

## 2026-12-28 03:15 北京时间复查
- GitHub 实时可见 252 仓；按 energy.data / tariff / carbon.intensity / electricity.price / carbon.footprint 搜索名称与描述无命中；energy-data 开放 PR 0。现有 P001 通用主动轮询、天气插件边界不变。
- 资源中心公开增量目录 GET /api/market/plugins 实时返回 20 条 approved 元数据，按能源数据/碳排/电价及英文对应名称无完全匹配；此 API 不含内置目录及私有审核单。以先前模板目录查重补充，不宣称私有覆盖。
