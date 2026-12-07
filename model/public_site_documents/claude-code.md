可通过 CC Switch 一键导入，或使用 Claude Code 用户级 settings.json 配置文件手动接入。

配置核验

本文根据 Claude Code 官方的 LLM Gateway 与模型配置文档核验。IKUN LOVE API 使用 Bearer Token，因此手动配置使用`ANTHROPIC_AUTH_TOKEN`。

## 1. 准备 API Key 和模型 {#prepare}

1. 在 [API Key 页面](/keys) 创建或复制密钥。
2. 在 [模型定价页面](/pricing) 复制一个支持 Anthropic Messages 接口的准确模型 ID。
3. 更新 Claude Code，避免旧版本缺少网关或模型配置能力。

终端

```
claude update
```

## 2. 使用 CC Switch 一键导入 {#cc-switch-import}

1. 从 [CC Switch 发布页](https://github.com/farion1231/cc-switch/releases) 安装并打开 CC Switch。

   [![CC Switch 发布页安装包列表](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)

   在发布页选择适合自己设备的安装包。
2. 在 [API Key 页面](/keys) 打开密钥的操作菜单，选择 CC Switch 导入。

   [![打开 CC Switch 导入入口](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)

   创建密钥后打开 CC Switch 导入入口。
3. 客户端选择 Claude，模型选择刚才确认的 Claude 模型。

   [![打开 CC Switch 导入对话框](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)

   允许浏览器打开 ccswitch:// 链接后查看导入对话框。
4. 保留生成的服务根地址 `__NEW_API_SERVER_ADDRESS__`，不要手动添加 /v1；详细说明可查看 [CC Switch 一键导入指南](/docs/tools/cc-switch)。

   [![确认 CC Switch 导入信息](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)

   导入前检查服务商、模型和端点信息。
5. 在 CC Switch 中保存并启用服务商，然后完全退出并重新打开 Claude Code。

   [![启用导入后的 CC Switch 配置](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)

   导入成功后启用配置并重启 Agent。

## 3. 手动配置 {#manual-configuration}

### 3.1 在用户 settings.json 中直接保存密钥

用户配置对所有项目生效，也能被 Claude Code 的后台 Agent 读取。不同系统的用户配置文件路径如下：

Windows

```
%USERPROFILE%\.claude\settings.json
```

macOS / Linux

```
~/.claude/settings.json
```

将以下字段合并到现有 JSON 中，不要删除原有的权限、插件或 MCP 配置：

settings.json

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "__NEW_API_SERVER_ADDRESS__",
    "ANTHROPIC_AUTH_TOKEN": "此处替换为 API Key"
  },
  "model": "此处替换为准确的模型 ID"
}
```

这里的 `env` 是 Claude Code 配置文件中的字段；保存后由 Claude Code 在新会话中加载，不需要再在终端里手动设置这些配置项。

不要提交密钥

不要把密钥写入项目共享的`.claude/settings.json`。如需项目级配置，应使用已加入`.gitignore`的`.claude/settings.local.json`。

### 3.2 为什么 Base URL 不带 /v1

Claude Code 会在`ANTHROPIC_BASE_URL`后请求`/v1/messages`。如果 Base URL 已经包含 /v1，最终可能形成重复路径并返回 404。

Claude Code 配置文件中的凭据字段与请求头对应关系如下：

| 配置字段 | 请求头 | 适用场景 |
| --- | --- | --- |
| `ANTHROPIC_AUTH_TOKEN` | `Authorization: Bearer ...` | IKUN LOVE API、Bearer Token 网关 |
| `ANTHROPIC_API_KEY` | `x-api-key: ...` | 明确要求 Anthropic x-api-key 的网关 |

不要同时配置两个凭据字段

本站使用 ANTHROPIC_AUTH_TOKEN。不要同时设置 ANTHROPIC_AUTH_TOKEN 和 ANTHROPIC_API_KEY，以免出现认证来源冲突。

## 4. 启动并验证 {#verify}

1. 启动 claude；用户级配置会对新会话生效，不依赖特定终端。
2. 如果出现登录页，说明网关凭据没有被读取；不要选择 Claude 订阅登录，先检查配置文件路径和 JSON 格式。
3. 进入会话后运行 /status，核对服务地址、认证字段和当前模型。
4. 发送一个简短测试请求，再到 [使用日志](/usage-logs) 确认请求模型和状态。

在`/status`中应确认以下内容：

- Anthropic base URL 为 `__NEW_API_SERVER_ADDRESS__`；
- Auth token or API key 显示`ANTHROPIC_AUTH_TOKEN`；
- 当前模型为预期的准确模型 ID。

也可以在启动时临时指定模型：

终端

```
claude --model "此处替换为准确的模型 ID"
```

## 5. 常见问题 {#troubleshooting}

### 启动后仍要求登录

- 确认配置写在 `~/.claude/settings.json`，而不是其他同名文件。
- 确认 `env` 位于 JSON 顶层。
- 运行 `/logout` 可清除与网关凭据冲突的历史登录状态。

### 401、Unauthorized 或 Incorrect API key

- 确认密钥没有多余空格或引号。
- IKUN LOVE API 应使用 `ANTHROPIC_AUTH_TOKEN`，不要误用只发送 `x-api-key` 的`ANTHROPIC_API_KEY`。
- 确认密钥未过期，并在[API Key 页面](/keys) 检查其分组和模型权限。

### 404 Not Found

- `ANTHROPIC_BASE_URL` 应为 `__NEW_API_SERVER_ADDRESS__`，不要带 /v1 或 /v1/messages。
- 所选模型必须支持 Anthropic Messages 接口。

### 模型不可用

- 使用[模型定价页面](/pricing) 显示的完整模型 ID，不要使用展示名称。
- 可用 `claude --model <模型ID>`排除已保存模型选择的影响。
- 自定义网关只保证其声明支持的接口；部分 Beta、文件上传或远程功能可能无法透传。

## 6. 官方参考 {#references}

- [连接 Claude Code 到 LLM Gateway](https://code.claude.com/docs/en/llm-gateway-connect)
- [Claude Code 模型配置](https://code.claude.com/docs/en/model-config)
- [Claude Code 设置文件](https://code.claude.com/docs/en/settings)
