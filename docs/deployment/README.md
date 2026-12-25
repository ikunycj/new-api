# 开发、构建与部署

本文说明当前仓库的开发和发布入口。环境和配置约束以 [AGENTS.md](../../AGENTS.md) 为准；既有服务器发布步骤以 [部署技能](../../.agents/skills/deploy-new-api/SKILL.md) 及其配套脚本为准。

## 本地开发

工具版本以 [go.mod](../../go.mod)、[前端 package.json](../../web/default/package.json) 和锁文件为准。前端使用 Bun，日常联调使用 PostgreSQL 和 Redis。

根目录 `.env` 是受保护的本地开发配置，启动前确认已配置正确的测试数据服务。普通开发、构建、启动和部署不得覆盖它。首次配置以及后续修改都需要环境和字段范围明确的授权；示例文件只用于了解变量，不应直接覆盖已有文件。

首次构建前端嵌入资源：

```bash
cd web
bun install --frozen-lockfile
cd default
bun run build
```

确认 PostgreSQL 可用后，从仓库根目录启动后端。单机首次启动会[自动初始化空库](#空库初始化与发布检查)。

```bash
go run main.go
```

从 `web/default/` 启动前端：

```bash
bun run dev
```

后端使用 `http://127.0.0.1:3000`；当前约定的前端端口为 `http://localhost:5173`，保持 `strictPort: true`。启动前检查分支约定和端口归属，健康的本工作区服务可复用。遇到其他进程占用时先报告，不自动终止进程或改端口。只做测试、类型检查、格式检查或构建时不启动前端服务。

### 本地和测试数据服务

本地开发统一复用 `3000` 上的后端。主库、日志库和 Redis 使用本机服务，与 `aliyun` 的测试数据独立。

`aliyun` 测试环境使用自己的 PostgreSQL 和 Redis，数据服务须与生产环境物理隔离。测试主机的 New API 和 OpenResty 默认保持运行。部署后核对测试库的 schema 和测试数据。`CHANNEL_UPDATE_FREQUENCY` 默认保持未设置。

### 空库初始化与发布检查

配置 PostgreSQL 主库 `SQL_DSN` 和业务时区 `TZ`。默认复用主库保存日志，分库时另设 `LOG_SQL_DSN`。

- **单机**直接启动。主节点在当前 schema 内没有普通表时自动建表、建索引，写入默认用户组、定价分组、调度策略、内置角色、权限和统计起点。首个管理员通过站点设置创建。新站点的文档目录为空，管理员可在后台[发布文档和图片](../development/frontend-docs.md)。
- **多实例**先启动主节点，确认 `/api/status` 正常后，再启动共享同一套库的从节点（`NODE_TYPE=slave`）。从节点取得迁移锁后只校验结构。若从节点先取得锁且数据库尚未就绪，启动会失败，主节点完成后重启该从节点。
- **主库和日志库分开配置**时，只有两个目标 schema 都没有普通表才会自动初始化。仅一边为空时服务拒绝启动，请先核对目标库和 schema。省略 `LOG_SQL_DSN` 时共用一个事务。显式配置时先提交日志库，再提交主库，部分失败后需核对两边。

需要分离建库和运行权限时，可由所有者提前执行 `go run ./cmd/db-init` 或镜像中的 `/db-init`。命令只读取进程环境，不加载本地 `.env`，只接受全新空库，重复执行会报错。

主节点对主库和日志库分别检查当前 schema 的 `CREATE` 权限。具备该权限的账号沿用自动迁移，还需有改表、建索引权限。无此权限时，由所有者在停写并验证可恢复备份后离线升级，给运行账号授予业务表读写及所需的序列权限。启动时保留离线切换检查，核对模型列可见性、主键、声明的索引、唯一约束和检查约束，缺项即停止。字段类型、默认值、索引具体表达式和实际写入权限仍须在发布演练中核对。

部署前核对实际目标库、schema、表和索引。已有环境需确认日志库的 `logs`、`usage_progress`、`usage_5m`、`usage_1h`、`usage_1d` 和主库的 `usage_incidents` 齐全。旧版定价配置转换按[存量环境切换流程](../design/database-usage-design.md)离线处理。若仍有 `usage_events`，须先按[存量环境一次性切换](../design/database-usage-design.md#存量环境一次性切换)停写、备份、验证恢复，再用 `db-usage-migrate` 演练并提交。部署后检查发布截止时间、[控制台与渠道用量](../design/admin-console-statistics.md)和详情清理保护。不要手动重置进度或输出连接凭证。

## 配置边界

| 配置或入口 | 用途与约束 |
| --- | --- |
| [`.env.example`](../../.env.example) | 变量参考，不存放真实凭证 |
| 根目录 `.env` | 本地开发配置，不能作为部署制品 |
| 服务器端配置 | 由目标服务器独立维护，普通发布不得替换 |
| [docker-compose.dev.yml](../../docker-compose.dev.yml) | 独立容器开发栈，不应用于重建既有服务器数据服务 |
| [docker-compose.yml](../../docker-compose.yml) | 从当前分支构建 New API，同时启动 PostgreSQL 和 Redis |

任何 `.env` 修改都需要指定环境的逐字段授权；前后只记录文件元数据和 SHA-256 指纹，不输出秘密值或配置 diff。不要在本地和服务器配置之间复制、同步或互相覆盖。`SESSION_SECRET` 与 `CRYPTO_SECRET` 应按环境稳定维护。

## 全新部署

部署官方发行版时，使用上游仓库的 `docker-compose.yml`，配置 PostgreSQL 和 Redis 密码及 `SESSION_SECRET` 后执行 `docker compose up -d`。官方模板同时启动 New API、PostgreSQL 和 Redis，生产环境应从官方 Releases 选定镜像版本。[New API 官方 Docker Compose 指南](https://docs.newapi.ai/en/docs/installation/deployment-methods/docker-compose-installation)

在本地运行当前分支时，从本仓库根目录执行 `docker compose up -d --build`。Compose 等待 PostgreSQL 就绪后启动应用，主节点自动初始化空库。根目录的 `docker-compose.yml` 和 `docker-compose.dev.yml` 均支持通过 `GENERATE_DEFAULT_TOKEN=true` 为账号密码注册的新用户创建初始 API 密钥。[README 的 Compose 步骤](../../README.md#docker-compose完整本地服务)

在「系统管理 → 计费与支付 → 用户初始值」中，可以通过「默认 API 分组」为自动创建的初始密钥添加多个定价分组，并调整优先顺序。默认选项为「跟随用户分组」。

## 既有服务器发布

每次发布都要明确目标分支和服务器（SSH 别名或 IP），缺少时先询问。读取[部署流程](../../.agents/skills/deploy-new-api/references/deployment-playbook.md)与[目标发现清单](../../.agents/skills/deploy-new-api/references/target-discovery.md)，只读检查服务现状后再确定发布方式。既有 New API 服务仅更新时，沿用已配置的域名和主从角色，不重复询问；新建服务时，只询问尚未明确的域名和主从角色。

1. 检查工作区并保留无关修改，核对指定分支的本地、已获取远端和实时远端 SHA。
2. 核实 SSH 目标、服务管理器、应用和数据服务归属；如发布依赖公网域名，核实实时 DNS。未经明确授权不得修改 DNS。
3. 在工作站的干净工作树中安装锁定依赖、构建前端并交叉编译 Linux 二进制，生成摘要和归档；上传前核对提交和制品摘要。
4. 按目标服务器现有服务管理方式发布。Compose 部署沿用已核实的 Compose 文件、项目、数据容器、镜像和网络，只更新应用服务；其他服务管理方式需保留现有启动配置和依赖，不为套用 Compose 脚本而改造服务器。
5. 按当前部署方式核对二进制摘要、应用健康、依赖状态、本机及公网状态接口，再验证受影响页面或最小业务请求。
6. 成功后记录版本和回滚信息，清理本次临时制品；失败时只回滚应用服务并复核健康状态。

目标服务器禁止执行前端、Go 或多阶段 Docker 源码构建。不要在普通发布中新增或重建 PostgreSQL、Redis。aliyun 测试主机内存有限，禁止运行 docker system df。

## 按改动选择验证

- 后端改动运行直接相关包或回归场景，跨公共契约或高风险数据变更时再扩大范围。
- 前端改动按需执行目标文件 lint、`bun run typecheck` 和 `bun run build`；公开文档构建还应通过随构建执行的预算检查。
- Markdown 整理检查本地链接、资源引用、文档路径和 `git diff --check`，不因此启动服务或运行全仓测试。
- 检查通过后审阅 diff，只提交任务相关文件；Pull Request 使用 [项目模板](../../.github/PULL_REQUEST_TEMPLATE.md)。

任何构建、静态检查或本地测试结果都不代表生产已部署或真实支付已验收。发布说明分别记录已验证内容和未验证内容。
