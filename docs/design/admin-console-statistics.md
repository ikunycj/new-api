# 控制台与渠道用量统计

日志库只写一份用量明细，按 `logs → usage_5m → usage_1h → usage_1d` 逐级汇总。管理控制台、渠道、用户、令牌、模型和定价分组共用这条统计链路。新库初始化和存量库升级见[数据库初始化与切换](database-usage-design.md)。

## 表和粒度

[日志库](../../model/usage_schema.go)共 5 张表。未配置 `LOG_SQL_DSN` 时，它们和主库表位于同一个数据库。

| 表 | 粒度和用途 |
| --- | --- |
| `logs` | 每条消费、失败或退款连同诊断信息保存在同一行。另存普通审计日志。用于明细查询、逐笔对账、精确分位数和最近 60 秒指标 |
| `usage_progress` | 全库一条进度。记录可信起点 `from_at`、完整明细起点 `detail_from`、不包含的发布上界 `until_at`、事务快照、版本和发布时间 |
| `usage_5m` | 每 5 分钟结束后，从日志累计该时段用量 |
| `usage_1h` | 每小时结束后，从该小时的 5 分钟汇总生成 |
| `usage_1d` | 业务时区的自然日结束后长期保存。起止零点均对齐 UTC 整点时从小时表生成，否则直接从 5 分钟表生成 |

三张汇总表共用主键 `(bucket_start, user_id, token_id, model_name, use_group, channel_id, node_name)`，只为实际出现的组合建行。用户、令牌、定价分组、渠道各有与时间组合的索引。每行保留成功和失败次数、消费和退款笔数、输入输出 Token、消费额度、客户扣费和退款、缓存用量和样本、流式 TTFT 和响应耗时的总和与样本数、成本额度、缺价笔数和历史估算标记。

[汇总查询](../../model/usage_schema.go)按所需粒度拆成互不重叠的区间。完整自然日可读日表，其余整小时读小时表，剩余完整的 5 分钟读 5 分钟表。例如今天已发布至 14:20 时，今日用量合并零点至 14:00 的小时数据和之后的四个 5 分钟区间。活跃数对选定范围的 ID 去重，平均值和命中率在合计分子、分母后计算。

主库的 `usage_incidents` 保存采集异常时段、受影响渠道、原因和解决时间。`channel_id=0` 表示全局。`channel_probe_states` 保存探测状态、租约、最近测试时间及来源、最近有效 TTFT 及采样时间。`channel_probe_histories` 保存探测结果。`channel_iq_test_runs` 和 `channel_monitor_histories` 分别用于 IQ 与分组监控。`channel_cost_entries` 保存登记的实际采购支出。

## 写入与发布

[写入](../../model/usage_event.go)时把来源、请求与上游路径、任务、分组倍率、成本和事务号等信息写入日志。非空 `event_id` 由部分唯一索引去重，同一请求的不同动作共用 `request_id`，各有自己的 `event_id`。请求路径去除查询串，内部上游路径不向普通用户暴露。写入失败会尝试在主库登记异常，停采按 5 分钟登记。主库也不可用时只能报告错误。

[调度任务](../../controller/system_task_handlers.go) `console_rollup` 每 5 分钟运行，每次最多推进 300 个区间，成功后仍有积压时在下一次调度继续。[发布器](../../model/usage_publish.go)每个事务锁定进度行，以 PostgreSQL 可重复读快照读取新时段和此前不可见的迟到日志。它增量更新 5 分钟数据，再重算刚结束或受迟到记录影响且已结束的小时、自然日。即使最后 5 分钟没有请求，已结束的上级周期也会发布。汇总、快照、进度和版本一起提交。没有新增数据且无需推进时，版本保持不变。

请求从 14:14:58 持续到 14:15:03，次数归入 14:15 至 14:20。计算逐秒并发时，前后两个区间分别贡献 2 秒和 3 秒。

[清理](../../model/console_retention.go)只删除 `logs` 明细，保留三级汇总。清理范围对应的自然日必须已发布，待删用量日志也必须在发布快照中可见。每批删除与 `detail_from` 前移在同一事务中完成。若一秒内只删除了部分日志，该秒已不完整，完整明细起点至少推进到下一秒。下批仍可清理同秒剩余记录。超出明细留存范围后，累计用量、成本、平均响应时间等仍可从汇总查询。逐笔对账和响应时间、RPM、TPM、并发分位数需要完整明细，无法用汇总恢复。

### 日志页统计和分析

`GET /api/log/stat` 和 `GET /api/log/self/stat` 从保留的消费明细计算所选区间的消费总额和缓存指标。起止时间均包含在内。消费总额含任务补扣、违规费，未扣除退款。RPM 和 TPM 使用相同筛选条件下最近 60 秒的数据，排除补扣和违规费。两者均支持精确筛选 `request_id`，管理员还可指定 `channel` 和 `upstream_request_id`。个人统计只查当前用户。管理员接口 `GET /api/log/analytics` 按小时或天返回最长 90 天的明细分析，补扣和违规费只累计金额，不增加成功次数和耗时样本。

三个接口都返回 `data.coverage`。其中 `available_from` 表示完整明细起点，`published_until` 是汇总发布上界，不含该秒。`truncated` 表示起点早于完整明细，`has_incidents` 表示区间内存在未解决的全局或相关渠道异常。只有整个区间已发布、明细齐全且无已知异常，`complete` 才为真。明细可包含尚未发布的尾段，仅因尾段未发布时，页面仍显示实时值。

缓存命中率按可用样本的读取 Token 总量除以输入 Token 总量计算。输入由本地估算、读取量为负或超过输入量时，不计入样本。仅估算输出时可保留实测输入和缓存数据。实时语音按会话记账，每一轮都需要上游明确返回有效的 `cached_tokens`，包括明确返回零。缓存样本不足不影响原有计价。

### 定价分组历史用量迁移

以下脚本依赖旧事件表和旧汇总表，只适用于执行 `db-usage-migrate` 前的旧库。切换时，迁移程序将旧事件中已核实的分组和 ID 写回对应日志。

流量图按 `use_group` 区分节点，显示名称取自当前可见的定价分组目录。旧编码和新 ID 指向同一分组时，使用[离线迁移脚本](../../scripts/migrate-usage-pricing-groups.sql)统一历史用量。脚本只连接日志库，不改主库、`logs` 原始详情、账单或余额。

1. 在主库恢复副本上导出无表头的旧编码和 ID。下例适用于已执行 `migrate-pricing-group-identities.sql`、尚未执行 `migrate-pricing-group-selectors.sql` 的快照。若恢复到前一个脚本执行前且表中仍有 `display_name`，使用 `SELECT name, id FROM pricing_groups ORDER BY id`。后一个脚本已删除 `code`，不能用新表的显示名反推旧编码。

```sh
psql -X -v ON_ERROR_STOP=1 -d "$RESTORED_MAIN_DB" -c 'COPY (SELECT code, id FROM pricing_groups ORDER BY id) TO STDOUT WITH CSV' > "$GROUP_MAP_CSV"
```

2. 用目标主库的 `SELECT id, name, deleted_at FROM pricing_groups ORDER BY id` 核实同一环境的 ID，保留能确认的一对一映射。旧编码曾被复用且无法确认归属时，从映射中排除。根据实际部署记录设置 `CUTOVER`，取开始使用 ID 的 Unix 秒。先在日志库恢复副本演练，使用 psql 10 或以上客户端，连接参数通过环境配置。

```sh
psql -X -d "$RESTORED_LOG_DB" -v cutover="$CUTOVER" -f scripts/migrate-usage-pricing-groups.sql < "$GROUP_MAP_CSV"
```

3. 核对输出的 `old_code`、`target_id`、事件数和汇总。脚本只处理切换前且缺少 ID 的事件，保留未匹配的编码。无法归属的纯数字旧编码可能与新 ID 冲突，脚本会中止。演练也会获取写锁、产生 WAL 并在结束时回滚。可在恢复副本加 `-v apply=on` 验证提交后的图表和重跑结果。
4. 正式操作前停止所有写入和统计发布任务，排空在途请求，验证备份可恢复。确认 `LOG_DB` 指向实际日志库（独立配置时取 `LOG_SQL_DSN` 对应的库），使用相同的映射和时间执行。

```sh
psql -X -d "$LOG_DB" -v cutover="$CUTOVER" -v apply=on -f scripts/migrate-usage-pricing-groups.sql < "$GROUP_MAP_CSV"
```

脚本同时更新 `usage_events.pricing_group_id` 和 `pricing_group`，按原发布快照重建受影响的刻钟流量和分钟缓存。逐刻钟核对请求数、输入输出 Token 和消费额度，逐分钟核对缓存请求、命中和输入、读取、写入 Token。差异会使事务回滚。重建后仅增加 `revision`，不推进时间边界或替换快照。核对结果后继续执行[用量切换](database-usage-design.md#存量环境一次性切换)，期间保持停写。

### 个人控制台用量概览

个人概览沿用浏览器当天的起止时间。带 `include_balance_usage=true` 的 `GET /api/data/self` 按已发布的小时数据返回成功数 `count`、失败数 `failed`、输入 `input_tokens`、输出 `output_tokens` 和缓存读取 `cache_read_tokens`。今日请求数为成功与失败之和，成功率以两者之和为分母。今日总用量为输入与输出之和，缓存读取单列展示，不重复累加。没有有效缓存样本时显示 `--`。

页面在前台时每 5 秒请求一次 `GET /api/user/self/in-flight`。并发来自当前用户所有密钥的活动请求。TPM 和 RPM 取该用户最近 60 秒消费明细中的输入加输出 Token 数和成功请求数，排除补扣与违规费。并发降级时仍可显示速率，速率查询失败时保留并发并省略速率字段。

`GET /api/data/self` 带上 `include_balance_usage=true` 时，[个人用量查询](../../model/usedata.go)在小时图的同一发布快照中读取个人钱包数据。原有 `data` 中的调用量和 Token 仍包含订阅用量。`balance_usage.wallet_quota` 为客户钱包扣款减去区间内的钱包退款，单位为内部额度。尚未发布、日志详情缺失或任务资金来源无法判断时，省略 `balance_usage`。

`balance_usage.official_quota` 是模型官方参考额度，逐条累加 `quota ÷ group_ratio`，使用消费时记录的分组倍率。渠道采购价格缺失不影响这项对比。同一任务的部分退款按原倍率扣减。该估算依赖站点模型定价与厂商公开价格一致。分组倍率缺失、无法匹配原扣款的退款、违规费、额度钳制或采集缺口会使对比不可用。界面在同一币种下显示两项金额，仅在有正向节省时显示比例。

## 管理控制台

`GET /api/admin/console` 需要管理员身份。起止参数使用 Unix 秒，接口终点包含在内，内部统一换成左闭右开区间。默认查询今天，最长 90 天。用量只统计区间内已发布的完整 5 分钟区间，小时图只展示整小时。图表携带概览 `revision` 时，版本变化会要求刷新。

| 指标 | 口径 |
| --- | --- |
| 用户、密钥、渠道 | 主库当前快照。新增按注册时间统计，活跃按用量区间内有消费的非零 ID 去重 |
| 钱包收入 | 主库成功且有正实付金额的外部充值，排除余额支付。优先取实付分值，完成时间为空时按创建时间归属。订单状态修正后重新读取即生效 |
| 请求、Token、缓存 | 成功和失败的 API 请求分别计数。异步任务补扣、违规费和退款只影响金额，不增加请求次数。Token 为消费输入加输出。缓存命中率按可统计样本的读取 Token 除以输入 Token 计算 |
| 客户净扣费 | 客户消费减客户退款。手动测试和自动探测计入实际流量及采购消耗，不计入客户收入 |
| 估算净利润 | `estimated_net_profit_quota = net_quota − Σ cost_quota`。成本含客户请求、手动测试和自动探测。含回算成本时返回 `cost_backfilled=true`，缺价时利润为空 |
| 性能 | 有效耗时样本计算响应统计。`load_seconds` 表示可用于负载分布的秒数。`/api/admin/realtime` 独立读取最近 60 秒，实时并发取当前连接数 |

[概览](../../model/console_overview.go)分别返回用量区间、钱包区间和账户快照时间。`ready` 表示覆盖所选区间，`partial` 表示只覆盖部分时间、明细已过期或存在采集异常，`pending` 表示暂无完整分片，`missing` 表示早于可信起点，`unavailable` 表示独立日志库读取失败。采集异常时保留已记录的请求、Token、活跃数和趋势，负载分位数排除受影响的 5 分钟区间。`performance_available=false` 时，分位数不可用，客户端不能将其显示为零。无缓存、无耗时样本或缺计价信息的指标显示不可用。存在采集异常时不提供完整利润估算。主库故障仍会影响整个概览。

## 渠道

列表、搜索和编辑详情读取基础信息。「响应」读取 `channels.response_time`，单位为毫秒。手动测试和自动探测共用此字段。自动探测保存可用性结果时，无论成功还是失败，都会将整轮耗时（含重试）和完成时间写入 `response_time` 和 `test_time`。没有可用性结果的自动智商测试不覆盖这两个值。

页面通过 `POST /api/channel/runtime-metrics` 批量获取动态数据，每次最多 1,000 个 ID，需要渠道读取权限。默认仅查询当前页的日汇总。选中分组且[策略](pricing-group-dynamic-routing-strategy-design.md)启用日缓存命中权重或下限时，查询完整候选集的日汇总，当前页的命中率与优先级得分复用同一份数据。按优先级排序时先评分再分页。动态选路、优先级和页面使用相同口径的日缓存命中率、最近有效测试 TTFT、最近 24 小时的探测成功率与流式平均 TTFT。启用渠道内存缓存时，选路使用最近一次刷新时的日汇总。

[健康指标](../../model/channel_runtime_metrics.go)以查询时刻为终点，统计前 24 小时，包含起点、排除终点。成功率为成功探测次数除以全部探测次数。平均 TTFT 为有效流式消费的首 Token 耗时总和除以样本数。[查询](../../model/channel_ttft_metrics.go)复用已发布的整小时和完整 5 分钟汇总，在窗口起始的零散区间和尚未发布的尾段读取留存日志。标签行分别按探测次数和有效流式样本数加权。失败测试更新上次测试时间，保留最近有效测试 TTFT。标签行独立选取这两个值。

[日用量、日缓存命中和日成本](../../model/channel_usage_metrics.go)合并今日已发布的小时和 5 分钟汇总。`usage_coverage.daily_from` 为今日零点与可信起点中的较晚者，`until` 为发布上界，`daily_partial` 标记采集缺口。标签汇总保留已记录的小计并合并各成员异常标记。未发布、缺价和确认零值分别处理。

日缓存命中按 Token 计算。仅计入提供可用缓存数据的消费，读取量为 `daily_cache_read_tokens`，输入量为 `daily_cache_input_tokens`。标签行先分别加总读取量和输入量，再计算百分比。输入量为零或尚未发布时显示 `--`，有可统计输入且读取量为零时显示 `0%`。

### 渠道采购成本

[选路](../../middleware/distributor.go)时记录渠道报价和折算参数。[写入消费日志](../../model/usage_event.go)时计算 `cost_quota`，保留到小数点后 18 位。这个数值只用于核算，用户余额、扣费、退款仍用原有的整数额度。按当前币种展示时才进行金额换算，后续修改倍率、汇率或采购方式不会改变已入库的成本额度。

设 `Q` 为本次消费额度，`G` 为消费时分组倍率，`R` 为每美元对应的人民币金额。每美元对应 500,000 quota。

| 采购方式 | 渠道报价 | 单条消费的成本额度 |
| --- | --- | --- |
| 美元额度 | 每美元额度的人民币采购价 M | `Q × M ÷ (G × R)` |
| 人民币额度 | 人民币额度折扣 M | `Q × M ÷ G` |
| 按次 | 单次人民币价格 P | `P × 500000 ÷ R` |

按次模式下，一次请求生成多张图片只计一次，异步任务在提交成功时计一次。补扣、违规费不增加按次成本。异步任务将选中渠道的报价写入任务私有计费快照，后续补扣沿用该快照。没有选路快照的记录在写入时读取渠道报价。失败和退款不新增采购费用，客户退款从客户净扣费中扣除。

缺少所需报价、分组倍率或折算参数时，保留消费，`cost_quota` 留空并记录 `price_error`。汇总中 `unpriced` 记录缺价条数，任一笔缺价都会使对应成本合计为空。渠道日成本返回 `daily_cost_quota`。按[切换时配置回算](database-usage-design.md#渠道成本额度迁移)的有效成本标为 `cost_backfilled=true`。三级汇总、渠道的 `usage_coverage`、渠道标签、控制台和对账摘要均会标记含有历史估算的结果。

单机或主节点初始化空库时自动创建单价字段，普通升级时具备建表和改表权限的主节点可自动补齐。若主库缺少该字段，且需要在启动前[离线回算历史成本](database-usage-design.md#渠道成本额度迁移)或由所有者升级结构，请先停写并确认备份可恢复，再由所有者在主库执行以下升级。原有渠道的充值方式保持不变，启用按次模式时需填写正数单价。

```sql
ALTER TABLE channels ADD COLUMN IF NOT EXISTS price_per_request_cny double precision NOT NULL DEFAULT 0;
```

[对账](../../model/channel_reconciliation.go)按单渠道和时间范围读已发布快照可见的消费与退款，按日、模型、入口路径和上游路径拆分。采购登记接受 `amount_usd` 并保留美元原始凭据。对账时将每条支出按固定比例换成 `amount_quota`，按费用区间与查询区间的交集分摊。摘要中的 `gross_margin_quota` 为 `user_charge_quota` 减去登记支出 `actual_cost_quota`，`estimate_variance_quota` 为登记支出减去 `estimated_cost_quota`。以返回的实际区间为准。实际区间早于 `detail_from` 或所选渠道、全局存在未解决的采集缺口时，无法完成对账。缺价时保留客户扣费和已登记支出，估算费用及估算差额不可用。
