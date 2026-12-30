# 数据库初始化与用量架构

项目使用 PostgreSQL。单机或主节点在启动时初始化空库或升级已有结构。从节点只校验结构。旧表转换和历史换算仍需离线完成。表粒度、接口与成本口径见[控制台与渠道用量统计](admin-console-statistics.md)。

## 当前数据库边界

| 范围 | 结构与职责 |
| --- | --- |
| [主库](../../model/schema.go) | 63 张表。账户与鉴权、配置与站点、路由与渠道、业务任务、交易和订阅、返佣、监控、采集异常。余额、订单和财务流水各自保留原有业务语义 |
| [日志库](../../model/usage_schema.go) | 5 张表。`logs` 保存用量及诊断明细，`usage_progress` 保存进度，`usage_5m`、`usage_1h`、`usage_1d` 逐级汇总。清理日志不删除汇总 |
| 缓存 | 存放可重建的读取结果。切换时隔离实例缓存，避免把旧数据当成新版本结果 |

服务通过 [连接入口](../../model/main.go) 打开主库 `SQL_DSN`。`LOG_SQL_DSN` 为空时复用主库连接池，新库共 68 张表。配置独立日志库时，主库和日志库分别使用自己的连接池。应用不做跨库 SQL 联表，两边的事务快照和提交相互独立。同库图表和对账复用当前读取事务。分库概览读完账户和钱包后释放主库连接，再等待日志库，避免与图表和对账争用连接时互相等待。

渠道累计用量和累计成本已停止计算。新库不再创建 `usage_channel_total`，旧库切换时一并移除该表。

## 新环境

1. 准备 PostgreSQL 数据库或独立 schema。配置 `SQL_DSN`、可选的 `LOG_SQL_DSN` 和一致的业务时区 `TZ`。确保运行账号有 schema 使用和建表权限。
2. 直接启动单机或主节点。[启动迁移](../../model/migrations.go)在锁内检查各连接的当前 schema。只有全部目标都没有表（以 `pg_tables` 为准）才自动初始化。若分库时仅一方为空，启动会失败，请先核对库名、schema 和恢复记录，避免为已有站点创建新的统计起点。
3. 初始化自动创建表、索引、默认用户组、定价分组、调度策略、内置角色和权限。站点文档表和图片表初始为空。统计起点为初始化所在 5 分钟区间的开始时间，完整明细起点和发布上界初始均与它相同。通过站点首次设置创建管理员。

如果运行账号没有建表权限，可由所有者在仓库根目录执行一次 `go run ./cmd/db-init` 或运行镜像中的 `/db-init`。该命令只读取进程环境，在空库上执行相同的初始化流程，非空库会报错。随后授予运行账号 schema 使用、业务表读写和所需的序列权限。角色种子只在建库时写入，后续权限变更需显式维护。

## 日常启动迁移

单机、主节点和从节点启动时都按主库、日志库的顺序获取 PostgreSQL 事务级 advisory lock。未配置 `LOG_SQL_DSN` 时，初始化或升级共用一个事务。配置独立日志库时，两个事务先提交日志库，再提交主库。若主库提交失败，日志库的提交不会自动撤销，须核对两边。

已有库通过旧结构检查后，主节点分别检查各 schema 的 `CREATE` 权限。有权限时通过 GORM `AutoMigrate` 补齐普通表、列、约束和索引，账号还需具备相应改表、建索引权限。无 `CREATE` 权限时只检查结构，缺项由所有者离线升级。已有库不会重新写入初始化数据。

多实例先启动主节点，检查 `/api/status`，再启动共享同一套库的从节点（`NODE_TYPE=slave`）。从节点即使有建表权限，也只校验结构和统计进度。主节点使用排他锁，从节点使用共享锁，多个从节点可并行校验。若主节点正在迁移，从节点等锁释放后检查。若从节点先取得锁且库尚未就绪，则会启动失败，待主节点完成后重启从节点。

定价分组转换、历史用量切换等涉及数据语义的操作继续按独立脚本和恢复副本流程执行。已有日志库仍有 `usage_events` 或缺少 `usage_progress.detail_from` 时，须先完成[存量环境一次性切换](#存量环境一次性切换)。五张当前表缺失任何一张都会阻止启动，须核查升级情况或恢复备份。

启动时还会校验已有日志库的 `usage_progress` 中 ID 为 1 的记录。可信起点和发布上界须对齐 5 分钟，完整明细起点须位于二者之间。已有发布区间必须保留可解析的 PostgreSQL 事务快照，避免重启后重复累计留存日志。校验失败时核对升级记录和可恢复备份，不得手工重置进度或补造快照。

## 渠道成本额度迁移

新库初始化时直接创建额度字段。旧日志库若仍有 `usage_events.base_usd`，启动迁移会提示先执行[离线脚本](../../scripts/migrate-usage-cost-quota.sql)。需要同时升级前后端。已迁移的库不要重跑。

1. 先在可恢复的副本演练。正式执行前停止所有写入和统计发布，排空在途请求，验证备份可恢复，预留表重写和 WAL 空间。核实主库与日志库归属、服务业务时区 `TZ`、切换时生效的 `USDExchangeRate` 和渠道采购配置。保留原集群的事务号与发布快照。切勿将逻辑导入后新产生的事务号与旧快照混用。
2. 在仓库根目录用 `psql -X -v ON_ERROR_STOP=1` 连接目标库。以下命令在同一个日志库会话执行。**同库直接跳到第 3 步**。分库时先在主库会话导出四个采购字段，核对行数与渠道 ID。将文件放在限制访问的工作目录，仅供此次迁移使用。

```sql
\copy (SELECT id, price_multiplier_mode, price_multiplier, price_per_request_cny FROM channels ORDER BY id) TO 'channel-prices.csv' WITH (FORMAT csv)
```

分库时在日志库会话导入刚才的快照。临时表只在当前连接内可见。

```sql
CREATE TEMP TABLE migration_channel_prices (
    id bigint, price_multiplier_mode text,
    price_multiplier double precision, price_per_request_cny double precision
);
\copy migration_channel_prices FROM 'channel-prices.csv' WITH (FORMAT csv)
```

3. 以下汇率和时区仅为示例，执行前替换为实际值。同库脚本直接读取 `channels`，分库使用上一步的临时表。

```sql
SET migration.usd_exchange_rate = '7.3';
SET migration.business_timezone = 'Asia/Shanghai';
\i scripts/migrate-usage-cost-quota.sql
```

4. 脚本按[采购公式](admin-console-statistics.md#渠道采购成本)逐条回算历史消费。缺价留空，有效结果标记为历史估算。原始扣费、退款、余额、采购登记、日志详情与发布进度保持不变。只将原发布快照内的事件计入已发布刻钟和自然日。迟到事件在下一轮发布时生效。脚本核对各渠道刻钟和自然日的消费额度与成功次数，校验失败时事务回滚。提交成功后移除事件的 `exchange_rate` 以及事件和两张渠道汇总表的 `base_usd`、`base_cny`。
5. 核对输出的已估算事件数、缺价数和已估算成本小计，按渠道抽查缺价原因与历史标记。保持停写，继续完成三级汇总切换。需要撤销已提交的迁移时，在恢复写入前恢复备份及原服务版本。

## 从旧版定价配置升级

[主库迁移脚本](../../scripts/migrate-pricing-groups.sql) 将旧版 `options` 中的定价分组和调度策略一次性迁移至 `pricing_groups` 和 `pricing_group_strategies`，并升级订阅相关字段。已有分组按普通分组迁移。脚本按分组名将 `PricingGroupLogoType` 中的渠道类型编号写入 `pricing_groups.logo_type`，未配置或值为 0 时使用 58（高级自定义）。已完成分组切换的库会在启动迁移时补齐该列。图标只用于展示，不参与分组计费或路由。旧套餐需要管理员根据实际业务绑定订阅专属组，未绑定的套餐无法销售或消费。

先对恢复副本运行 `psql -X -v ON_ERROR_STOP=1 -f scripts/migrate-pricing-groups.sql`，通过环境指定目标主库。按 `sort_order, id` 核对分组名、倍率、启用状态、显示名称、备注、模型白名单、重试规则及策略。检查用户和订阅余额、旧套餐绑定安排，尤其是尚未到期的订阅。正式执行前停止写入、清理在途请求，确认备份可恢复。脚本在事务中创建新表、校验并删除原配置，失败会回滚。切换后在接入流量前完成套餐绑定并核对授权。需要回退时，在恢复写入前同时恢复原库和旧服务版本。

## 订阅套餐绑定与额度窗口

每个套餐通过 `subscription_plans.pricing_group_id` 绑定一个订阅专属定价分组，唯一索引阻止其他套餐占用同一个组。旧的未绑定套餐在绑定前无法销售。更换分组时，已有订阅跟随套餐切换，旧组可重新分配。已选旧组的 API Key 需要用户重新选择分组。关闭分组只停止销售，已购用户仍可使用。

空库由单机或主节点首次启动时建表。已有主库需先完成定价分组 ID、单分组绑定和下述套餐价格升级，启动迁移会补齐厂商、模型限额与预扣记录字段。

套餐售价用 `subscription_plans.price_quota` 存储整数 Quota。创建和编辑套餐必须提交 `plan.price_quota`，免费套餐显式填 0。余额购买精确扣除该值，`total_amount` 单独决定套餐总额度。站内按当前显示币种折算，Waffo 产品和收银台按每美元 500,000 Quota 换算，四舍五入到美分。换算后为零的价格不能发起在线支付。

若主库仍有 `subscription_plans.price_amount`，先在恢复副本试跑[套餐价格迁移脚本](../../scripts/migrate-subscription-price-quota.sql)。正式切换时停止写入，核实备份可恢复，再在目标主库执行 `psql -X -v ON_ERROR_STOP=1 -f scripts/migrate-subscription-price-quota.sql`。脚本按旧余额购买规则将美元金额乘 500,000 并向上取整，移除原价格和币种列。存在非美元价格或超出 0 至 9999 美元范围的记录时事务会回滚。核对各套餐价格和绑定分组后同步更新前后端。

只有使用过多分组中间版本、存在 `subscription_plan_groups` 的主库需要执行[恢复单分组脚本](../../scripts/migrate-subscription-single-group.sql)。先在恢复副本演练，正式切换前停止写入、清空在途请求并核实可恢复备份。先查出多组套餐，再在同一数据库连接中指定每个套餐要保留的分组。下面示例表示套餐 1 保留分组 4，执行前按实际结果替换。

```sql
SELECT plan_id, array_agg(pricing_group_id ORDER BY pricing_group_id)
FROM subscription_plan_groups GROUP BY plan_id HAVING count(*) > 1;
SET migration.subscription_groups = '{"1":4}';
\i scripts/migrate-subscription-single-group.sql
```

用 `psql -X -v ON_ERROR_STOP=1` 执行。单组自动保留，未指定或所选分组不属于该套餐会回滚。原有分组限额中仅保留选中组的限制，与套餐对应窗口取较小的非零上限。套餐已有窗口用量继续计入，原套餐窗口不限时沿用所选组的窗口用量。核对套餐绑定、已购权益、累计用量、刷新时间和模型规则后再接入流量。

套餐、厂商和模型可分别配置 5 小时和 7 天的整数 Quota 上限，0 表示该窗口不限。独立规则至少一个窗口需大于 0。一次请求只按当前分组倍率扣费一次，同时累计命中的限额。额度不足时停止，不自动转扣其他订阅或钱包。已购订阅保留开通时的额度规则，结算和退款按原预扣记录调整。

## 存量环境一次性切换

[离线命令](../../cmd/db-usage-migrate/main.go)只处理保留 `usage_events`、`usage_progress` 和七张旧汇总表的日志库。新库直接初始化，已升级的库无需再运行。更早版本缺失事件或发布快照时，先从可核实的历史记录恢复，不能用日总数补造分维度数据。

1. 核实日志库、schema、业务时区、数据库所有者和旧表版本。记录日志数、事件数、原发布区间和版本、分渠道消费与退款、成本和缺价数。停掉所有写入节点、发布和清理任务，排空在途请求、结算及异步回调。备份受影响的库，在隔离实例实际恢复并核对。
2. 先在恢复副本完成以下流程，再对停写的目标库重复。若仍有 `usage_events.base_usd`，先按[渠道成本额度迁移](#渠道成本额度迁移)执行。已有 `cost_quota` 时跳过回算。若需统一旧分组编码，须在移除旧表前按[定价分组历史用量迁移](admin-console-statistics.md#定价分组历史用量迁移)完成。前置脚本各自提交，离线命令的演练回滚不撤销这些操作。
3. 用所有者账号向进程注入 `LOG_SQL_DSN`，为空时取 `SQL_DSN`。命令不加载本地 `.env`。下例时区须与应用一致。默认执行完整转换和检查后回滚，仍会获取排他锁、重写数据并产生 WAL，需预留空间。镜像内可使用 `/db-usage-migrate`。

```sh
TZ=Asia/Shanghai go run ./cmd/db-usage-migrate
```

4. 核对输出中的 `committed=false`、`from`、`until`、`detail_from`、保留及过期事件数和各级行数。确认演练结果及目标后，保持停写，显式提交。

```sh
TZ=Asia/Shanghai go run ./cmd/db-usage-migrate -apply
```

5. 确认 `committed=true`。核对日志总数与保留事件数、进度、索引、主键和业务表余额。按六个维度和时间核对各级的成功、失败、输入输出 Token、消费、客户扣费、退款、缺价及成本。仅比较已结束的周期。日志已过期的范围对照停写备份中的事件，原快照之后的迟到增量须单独计入。
6. 以新版本启动，检查发布推进、控制台、渠道统计和对账。禁止新旧节点混跑。切换失败时，未提交的事务自动回滚。已提交且仍停写时，可恢复停写备份及配套旧版本。恢复写入后须先保全新增交易和日志、核对增量，直接覆盖会丢失新数据。验收后清理临时副本并妥善保留备份。

[转换事务](../../model/usage_migration.go)保留原 `[from_at, until_at)`。将现存事件的来源、分组、金额、计价快照和路径等字段合入对应日志。已过期的明细只参与汇总，完整明细起点取可信起点与最后一条缺失事件的下一秒两者中的较晚值。可信起点之前的留存日志可查，不扩展统计覆盖。

程序先按旧快照重建 5 分钟数据，合并到旧刻钟逐渠道校验，通过后补入原范围内的迟到事件，再逐级生成小时表和日表。更新版本与快照、验证表结构后，在同一事务删除 `usage_events`、七张旧汇总表及可能遗留的 `usage_channel_total`。业务查询只读新结构。

PostgreSQL 的事务号和快照属于各自集群。旧库逻辑恢复演练须成对保留旧事件的 `ingest_xid` 和旧进度的 `snapshot` 用于核验。升级时程序使用目标集群已提交的事务号标记导入的用量日志并生成目标快照。已升级的库若再次跨集群逻辑导入，须另行核实并重建快照与写入事务号的关系，不能直接沿用旧进度发布。

## 验证入口

- [数据库初始化命令](../../cmd/db-init/main.go)和[布局、计价、乱序提交测试](../../model/console_rollup_test.go)
- [迟到记录与回滚](../../model/console_analytics_postgres_test.go)、[留存保护](../../model/console_retention_test.go)、[钱包与账户快照](../../model/console_wallet_test.go)
- [旧库转换与回滚演练](../../model/usage_cost_migration_test.go)、[各周期发布](../../model/usage_publish_test.go)
- [渠道健康样本](../../model/channel_ttft_metrics_test.go)、[采购基数](../../model/channel_usage_metrics_test.go)、[对账](../../model/channel_reconciliation_test.go)

PostgreSQL 测试使用单独的 `TEST_POSTGRES_DSN`，缺少该变量时相关用例会跳过。本地合成数据只能验证实现和已覆盖的转换规则，实际差额和切换时间以目标环境恢复副本的演练为准。

## 分组监控展示

新库通过 `CreateMainSchema` 初始化，使用 `channel_monitors.enabled` 同时控制定时测试和用户控制台展示。旧主库如有 `channel_monitors.visible`，请先停止写入、验证备份可恢复，并核对原本启用但隐藏的监控。执行 [移除监控展示开关](../../scripts/remove-channel-monitor-visible.sql) 后，这些监控会对有权访问相应分组的用户显示。原本停用的监控不再展示，配置和历史保留。日志库无需执行此脚本。

控制台的红绿条展示最近 30 次分组可用性测试。每条记录在测试开始时记下分组请求的模型名，成功和失败结果都通过 `GET /api/group-status/` 的 `recent_results[].test_model` 返回。之后修改监控配置不会改变历史模型名。

新库初始化和已有主库启动迁移共用 `ChannelMonitorHistory` 定义，新增可空列 `channel_monitor_histories.test_model`。升级前的记录没有模型名，接口省略该字段，控制台显示“未知”。仅有运行权限的数据库账号需要由所有者先完成结构升级。

### 默认智商记录与个人结果

分组创建和编辑提供“默认智商记录”开关，初始关闭。管理员在抽屉中选择本组可用模型进行鹈鹕或指纹测试，最后一次返回的结果成为待保存记录。保存分组后发布，取消编辑不改变已发布记录。关闭展示保留选择。新组须先保存并关联启用渠道，才能发起真实路由测试。控制台仍要求该组启用定时测试并有访问权限。

`pricing_groups.show_default_iq_test` 控制共享默认结果的展示，`default_iq_test_id` 指向管理员保存的测试。管理员测试使用 `channel_iq_test_runs.source=group_default`，并通过 `pricing_group_id` 绑定分组。保存分组时校验来源与所属组，用户记录和其他组的结果不能成为默认值。渠道及其结果删除时，默认结果引用通过外键置空。

管理端 `GET /api/option/pricing-groups/:id/iq-test` 返回本组可用于智商测试的模型 `test_models` 和已保存的默认记录 `result`，关闭展示仍可读取。相同路径的 `POST` 接收 `engine` 和 `test_model`，执行并返回尚未发布的记录。两个接口沿用分组配置的超级管理员权限。用户端 `GET /api/group-status/` 的 `latest_iq_test` 和 `GET /api/group-status/:id/iq-test/latest` 只返回开启展示的已发布管理员记录。

用户端 `POST /api/group-status/:id/iq-test` 仍由服务器执行真实测试，结果仅通过响应返回，`id=0`，不写入智商测试历史，也不更新渠道共享健康样本。浏览器按当前登录用户和监控 ID 保存最后一次完整结果，包括动画和分析，自完成时间起保留 30 天。有效个人记录优先于默认结果，到期、清除或损坏后回退默认值。关闭默认展示不影响有效个人记录。浏览器存储失败会提示，并在当前页面保留结果。用量与计费日志、共享测试冷却继续沿用现有机制。

新库初始化和已有库增量升级共用模型定义。主节点启动时由 `MigrateMainSchema` 增加以上字段和外键，现有分组初始关闭默认展示。仅有运行权限的数据库账号需要所有者先完成结构升级。升级不会把历史 `source=group_status` 用户记录提升为默认值，也不删除已有记录或日志。

## 定价分组 ID 升级

新库由 `CreateMainSchema` 和 `SeedMainDatabase` 初始化。已有独立分组表的主库须先停止所有写入、验证备份可恢复，再用 `psql -v ON_ERROR_STOP=1` 执行 [分组 ID 迁移](../../scripts/migrate-pricing-group-identities.sql)，再执行[移除分组编码](../../scripts/migrate-pricing-group-selectors.sql)。已经有 `code` 和 `deleted_at` 的中间版本只执行第二个脚本。仍使用 options 的旧库先完成上面的独立表迁移。不要在日志库单独执行主库脚本。启动前核对分组数、令牌固定分组与候选顺序、渠道成员、能力、监控和路由。失败时回滚事务。提交后如需回退，停写并从备份恢复主库，再启用原版本。

定价分组只用数据库生成的 `id` 标识。管理接口的 `id` 为数字，新增时省略 ID，修改和删除时在路径中指定 ID。排序单独提交全部未删除分组的 ID，仅更新 `sort_order`。令牌 `group`、`group_candidates`、渠道逗号列表、监控和权限中的具体分组使用十进制 ID 字符串。自动选择 `auto`、授权通配符 `*` 沿用各自原有语义。上线前检查未绑定定价分组的有效令牌，这类令牌需显式选择分组后才能调用，用户组名不能作为计费分组 ID。名称 `name` 和描述 `description` 可以修改。软删除后重新创建同名分组会获得新 ID。

第一步会为令牌、渠道、能力、监控或路由仍引用的缺失编码创建已禁用、已软删除的分组。执行第二步前，导出下面第一条查询的结果供外部调用方更新配置，用第二条查询核对未删除令牌受影响的范围。候选列表中的退役引用与固定绑定分别统计，每个令牌只计一次。迁移不会自动改绑。

```sql
SELECT id, code, name, enabled, deleted_at FROM pricing_groups ORDER BY id;

SELECT t.auto_group, count(*) AS affected_tokens
FROM tokens t
WHERE t.deleted_at IS NULL AND EXISTS (
    SELECT 1 FROM pricing_groups p
    WHERE p.deleted_at IS NOT NULL
      AND (p.id = t.pricing_group_id
           OR t.pricing_group_candidates::jsonb @> jsonb_build_array(p.id))
)
GROUP BY t.auto_group;
```

第二步转换用户组权限、默认令牌分组、限流和任务引用，最后删除 `code`。提前检查 `ModelRequestRateLimitGroup`，脚本将与旧定价分组编码匹配的键替换为 ID，保留其他键。用户组与旧编码同名时需先确认限流对象。转换后键冲突或权限、默认分组、任务引用无法解析时，第二步会回滚。两步各自提交，核对后只重试未提交的步骤。

切换前更新外部调用方，停用旧版本，不能混跑新旧节点。新版本使用独立的 `token:v4:` 缓存前缀，旧缓存按原有效期过期。旧日志和聚合表保留原值，新请求记录分组 ID。
