# D008 法国 Tempo 合约电价时序（Energy Data）

适用于已安装 **支持 D008 Tempo 配置的 energy-data 版本**。1.0.1 不支持此功能；请以正式签名目录的版本为准。D008 在同一个能源服务插件内新增服务配置，不是独立插件、设备模板或控制功能。

提供法国 Tempo 日历颜色对应的运营者自有六档合约电价：BLEU/BLANC/ROUGE（蓝/白/红）× HP/HC（峰/谷），按 EUR/kWh TTC 及 Europe/Paris 当地时间生成 UTC 有效区间。06:00–22:00 为 HP，22:00–次日 06:00 为 HC；时区转换处理夏令时，区间长度并非固定。运营者必须自行核对合约费率与有效期；插件仅读取独立第三方确认的日历颜色，**从不取得、自动计算或代表 EDF 客户的实际结算价**。未确认的未来颜色、过期、缺失或冲突的数据不构造价格。

## 配置

1. 管理员按正式安装流程启用 energy-data。设置 ENERGY_DATA_ALLOWED_CIDRS 为经批准的目标 API 地址精确 CIDR，确认正常 TLS、DNS 和出网权限；不得禁用证书校验，也不要设置 /0 或管理网。
2. 从 [D008-synthetic-example.voucher.json](D008-synthetic-example.voucher.json) 复制接入凭证。这个文件中的六个价格和日期均为**虚构示例**，不可直接用于计费或实测；必须替换为自己的合约 EUR/kWh 含税六档价格及实际有效期（最长 366 天，RFC3339 带明确时区）。每个合约使用独立 source_id。零费率只有明确来自自己合约时才可填写；缺少、null 或非法费率将拒绝。
3. 现有 ThingsPanel 1.4.10 图形界面可能把 auth_type 覆写为 manual/auto，而该公开日历接口固定匿名认证。使用正常租户服务接入 API，而不是改源码或关闭认证守卫，具体参照 [1.0.1 的 API 创建步骤](../api-examples/README.md)。在步骤 2 使用编辑后的 D008 voucher，压缩 JSON；服务凭证仍传为 JSON 字符串，UTF-8 不超过 999 字节。外层 auth_type 保持 none，所有认证字段空。
4. 通过既有服务插件发现/绑定流程创建对应虚拟设备；核对 current_value、current_valid_from/current_valid_to、has_current、next_value、has_next、observed_at、region、metric、series_type、unit、attribution、data_license 和 data_source_url。消费者必须以当前有效区间与 has_current 判断可用性；不使用过期历史当前字段。另一个合约必须使用另一独立 source_id，严禁共用一个外部设备标识。

## 来源与使用限制

- 颜色来源：[calendrier-tempo.fr API](https://www.calendrier-tempo.fr/api-tempo)，独立第三方，不是 EDF/RTE 官方费率接口；只读取公开确认颜色。来源颜色日历 CC BY 4.0，保留来源及归因、数据转换说明；运营者自己的价格/合约数据不属于该来源授权，不得据此转售或再分发第三方/用户数据。
- 固定匿名 HTTPS GET /api/history?days=2、/api/today 与符合来源确认时段的 /api/tomorrow。同一进程共用颜色源缓存，每角色/日期最多每小时一次请求，相邻请求至少 60 秒。多个部署或出口需运营者统一控制总额度。插件不会绕过速率限制或因用户合约数量增加逐一请求。
- 价格由用户自行确认，仅供时序展示和参考，不代表供应商实际账单；不包含车充、电池、逆变器或其他设备控制。

历史格式、供应商许可和条款须使用前再次核查。
