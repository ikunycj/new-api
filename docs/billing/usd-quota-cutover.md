# 从人民币额度切换到美元额度

本页保留历史切换与旧备份恢复流程。日常发布和空库初始化无需执行这些脚本。两份 SQL 可从引入 USD 记账的提交 `daa37e1be043b9b9551f19fa2f22a67f10c9a152` 取回。

新尺度为 500,000 quota = 1 USD。若原站点的 500,000 quota = 1 CNY，维护窗口内按确认的切换汇率 R 折算存量，`新 quota = round(旧 quota / R)`。例如 R = 7 时，3,500,000 旧 quota 迁移成 500,000 新 quota，切换当日仍等值 ¥7。普通额度四舍五入到整数，有限订阅的总额最小为 1 quota，保留 0 的不限额含义。

1. 先在备份库演练。确认旧余额按人民币记账，并确定切换汇率。切换汇率为 7 时，旧 ¥68 的 34,000,000 quota 迁移为 4,857,143 quota，显示约 ¥68.00 或 $9.71。当前版本空库直接采用美元记账。一直按美元记账的历史库仅在离线核对时确认其单位，跳过人民币折算。若库已有新旧口径混记，先按上线时间、订单和流水重建应迁移的额度，整库脚本仅适用于尚未切换的库。
2. 进入维护窗口，暂停新模型请求、任务和支付下单。完成运行中的请求和任务，以及待支付订单和退款对账。等待批量扣费落库，停止所有写入主库、日志库和额度缓存的应用节点及维护任务，再备份两库和支付配置。停写期间的新模型请求不扣额度。待支付订单必须按各网关的实际状态处理，迁移脚本会拦截仍未完成的订单和任务。
3. 从历史提交提取两份脚本，然后连接对应的 PostgreSQL 数据库执行。复用主库的部署在同一个库执行两份脚本。两次执行使用同一个切换汇率。执行日志脚本时，PostgreSQL 会话时区使用应用的本地时区，以便匹配渠道日汇总。

```sh
cutover_commit=daa37e1be043b9b9551f19fa2f22a67f10c9a152
git show "$cutover_commit:bin/migration_cny_to_usd_quota.sql" > migration_cny_to_usd_quota.sql
git show "$cutover_commit:bin/migration_cny_to_usd_log_quota.sql" > migration_cny_to_usd_log_quota.sql

psql -v ON_ERROR_STOP=1 -v cutover_rate="$CUTOVER_RATE" -f migration_cny_to_usd_quota.sql
PGOPTIONS="-c timezone=$APP_TIMEZONE" psql -v ON_ERROR_STOP=1 -v cutover_rate="$CUTOVER_RATE" -f migration_cny_to_usd_log_quota.sql
```

4. 核对用户和令牌余额、订阅剩余额度、返佣余额、看板消费总额，以及历史日志原始扣费。历史支付金额及已记录的币种保留原值，到账额度按新基准换算。日志逐条保留原始 quota。显示及对账优先读历史汇率，缺少历史汇率时使用切换汇率。两库都核对通过后再继续。
5. 核对各网关充值单位、最低金额、预设档位、折扣和订阅售价。Pancake 的 `WaffoPancakeUnitPrice` 表示每 1 USD 到账额度的折前美元单价。钱包按选定币种提交面值，实付金额按分组倍率和折扣计算，到账额度按面值和单价计算。人民币面值先按 `USDExchangeRate` 折合美元。其他网关继续使用各自的价格和结算币种，维护者按该网关的实际扣款币种重配。同步核对存量兑换码、Creem 商品额度及代码默认发放额度的业务面值。
6. 清除该实例的用户、令牌及订阅缓存，刷新应用状态。重启后核对 `/api/status` 显示 `quota_per_unit=500000` 和确认的 `usd_exchange_rate`。分别验收模型预扣和结算、两种币种的 Pancake 报价与到账、余额展示和历史对账。

主库迁移会写入 `QuotaAccountingBasis=USD` 和 `QuotaAccountingCutoverRate`。日志迁移会在实际日志库的 `quota_log_accounting_basis` 中登记同一个切换汇率。这两项只供旧备份的离线核对使用。若历史单位无法确认，或两库切换汇率不一致，应在离线导入阶段停止并核实。当前服务不读取这些标记，空库初始化也不创建它们。主库脚本拒绝重复换算，日志脚本可用原切换汇率重跑。`USDExchangeRate` 是切换后可配置的汇率，切换标记用于验收和历史记录。恢复写入前可回退到配套的两库备份和原版本，清理旧缓存。已产生新交易时先保全并核对新增流水。详细步骤见[数据库初始化与用量架构](../design/database-usage-design.md)。
