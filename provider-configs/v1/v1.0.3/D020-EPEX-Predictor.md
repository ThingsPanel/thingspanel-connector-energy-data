# D020 EPEX Predictor 电价规划 / Electricity price planning

EPEX Predictor 属于现有 energy-data 1.0.3 已公开配置，可作日前批发价格的补充规划参考。原 10 个区域（DE、AT、BE、NL、SE1–SE4、DK1–DK2）配置不变，不新增国家、插件或设备模板，不代替 Energy-Charts / SMARD 已公布日前价格。

EPEX Predictor is an existing energy-data 1.0.3 configuration for supplemental day-ahead wholesale price planning. The ten existing regions (DE, AT, BE, NL, SE1–SE4, DK1–DK2) are unchanged. No new country, connector or device template is added; this forecast is not a replacement for published Energy-Charts/SMARD prices.

## 来源和权限 / Source and permitted use

- [官方接口文档](https://epexpredictor.batzill.com/docs)和[OpenAPI](https://epexpredictor.batzill.com/openapi.json)确认公开接口免费公平使用，服务不保证可用性或数据准确性；[项目作者](https://github.com/b3nn0/EpexPredictor)允许自行托管且可能停止或限制公共服务。仅用于获准运营者本人自用直连规划，不托管转售或再分发原始数据。
- 保留 EPEX Predictor、Energy-Charts.info、ENTSO-E 和 Open-Meteo 来源归因。上游电价 CC BY 4.0 声明不等于全部上游内容均有相同许可；插件 Apache-2.0 软件许可不转授数据。推荐单部署单轮询、集中缓存，遵守公平使用和退避。现有 1800 秒刷新、同进程同组至少 60 秒间隔不是跨实例自动额度保障。
- 原 48 小时查询混合已公布价格和预测，统一标记 **forecast**。接口的 knownUntil 是来源字段，本插件不逐点划分已知或预测类别；不得作实时实测、零售含税价格、实际计费或结算使用。配置不增加税费或附加费。
- The [official API docs](https://epexpredictor.batzill.com/docs) and [OpenAPI](https://epexpredictor.batzill.com/openapi.json) describe free fair-use access without availability or accuracy guarantees. The [upstream project](https://github.com/b3nn0/EpexPredictor) invites self-hosting and may stop or restrict the public service. Direct access for the authorized operator's own planning only; no hosted resale or raw data redistribution.
- Preserve EPEX Predictor, Energy-Charts.info, ENTSO-E and Open-Meteo attribution. The price CC BY 4.0 statement does not establish identical rights for all upstream content; the connector's Apache-2.0 software license does not grant data rights. Prefer one deployment/poller with caching, respecting fair use and backoff. The existing 1800-second refresh and 60-second same-process group gap do not enforce an aggregate multi-instance quota.
- The existing 48-hour query may mix published prices and forecasts; the entire series is marked **forecast**. The source's knownUntil field is not used to classify individual points as known versus predicted. Do not interpret these values as live observations, retail tax-inclusive prices, actual billing or settlement. The configuration adds no tax or surcharge.

## 接入与查看 / Connect and inspect

1. 管理员通过[官方签名安装目录](https://github.com/ThingsPanel/thingspanel-installer/releases/tag/plugin-connectors-v1.0.20)安装 energy-data 1.0.3，按运营者批准的真实目标配置精确供应商 CIDR，保留正常 HTTPS。
2. 从[既有 API 配置目录](../api-examples/README.md)选一个获准区域的原完整 voucher，例如 [D020-DE.voucher.json](../api-examples/D020-DE.voucher.json)。DE 文本去尾换行后 870 UTF-8 字节；按照[通用服务接入 API 指南](README.md#安装和接入--installation-and-connection)传原文件 JSON 字符串（不是对象），保留匿名 auth_type:none。上游免 API key，不在文件中放租户令牌。
3. 发现绑定稳定 remote_id 和外部设备编号，避免重复接入。查看当前/下一值及有效起止 UTC 时间、series_json、fetched_at/observed_at、gap_count 和来源。15 分钟区间，EUR/kWh，保留负价和零价，不补缺口，不使用过期值。

1. Install energy-data 1.0.3 through the [official signed installer catalog](https://github.com/ThingsPanel/thingspanel-installer/releases/tag/plugin-connectors-v1.0.20). Set an operator-approved exact provider destination CIDR, preserving normal HTTPS.
2. Choose one authorized region from the [existing API configurations](../api-examples/README.md), for example [D020-DE.voucher.json](../api-examples/D020-DE.voucher.json), unchanged (DE is 870 UTF-8 bytes without its trailing newline). Follow the [normal tenant service API guide](README.md#安装和接入--installation-and-connection), passing the original JSON text as a string, not a nested object, retaining auth_type:none. No upstream API key is required; protect the tenant token.
3. Discover and bind the stable remote_id and external device number; avoid duplicate access points. Inspect current/next values, UTC validity windows, series, receipt timestamps, gap count and provenance. Intervals are 15 minutes, EUR/kWh, negative/zero prices preserved, no interpolation or expired-value use.

## 验证 / Verification

正式 energy-data 1.0.3 的 [DE 代表性配置平台验收 52899765201](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52899765201) 通过：精确已发布应用二进制及隔离合成 HTTPS 接口（不调用真实供应商）、原凭证保存及读回、发现与绑定、当前/下一价格及单位、来源、历史、在线、解绑、一次源 GET。其他区域保留原配置、此前十区域合成解析及[历史五配置平台验收](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52198258851)，不是本次1.0.3逐区域测试。[官方正式签名原包安装](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52896684226)另行验收。合成验证不保证真实供应商准确性或故障恢复。

The [DE representative stock test on released energy-data 1.0.3, run 52899765201](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52899765201) passed using the exact released app with isolated synthetic HTTPS (no supplier call): unchanged voucher storage/readback, discovery/binding, current/next prices and unit, provenance, history, online status, unbinding and one source GET. Other regions retain their existing profiles, earlier ten-region synthetic parsing and the [historical five-profile stock test](https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52198258851); they were not each re-tested on this 1.0.3 run. The [official signed raw installation](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52896684226) passed separately. Synthetic workflow tests are not live-provider accuracy or outage-recovery assurances.
