通过 CC Switch 一键导入，或使用 Gemini CLI 官方支持的 API Key、模型和自定义 Base URL 配置文件手动接入。

## 1. 准备 API Key 和模型 {#prepare}

1. 在 [API Key 页面](/keys) 创建或复制密钥。
2. 在 [模型定价页面](/pricing) 复制一个支持 Gemini 原生接口的准确模型 ID。
3. 确保 Gemini CLI 为较新版本，自定义 Base URL 是当前版本的正式配置项。

配置核验

Gemini CLI 仅在 gemini-api-key 认证方式下使用 GOOGLE_GEMINI_BASE_URL。本文配置不适用于 Google 登录或 Vertex AI 认证。

## 2. 使用 CC Switch 一键导入 {#cc-switch}

1. 从 [CC Switch 发布页](https://github.com/farion1231/cc-switch/releases) 安装并打开 CC Switch。

   [![CC Switch 发布页安装包列表](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)

   在发布页选择适合自己设备的安装包。
2. 在 [API Key 页面](/keys) 打开密钥操作菜单，选择 CC Switch 导入。

   [![打开 CC Switch 导入入口](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)

   创建密钥后打开 CC Switch 导入入口。
3. 客户端选择 Gemini，再选择支持 Gemini 接口的模型。

   [![打开 CC Switch 导入对话框](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)

   允许浏览器打开 ccswitch:// 链接后查看导入对话框。
4. 保留服务根地址 `__NEW_API_SERVER_ADDRESS__`，不要添加 /v1 或 /v1beta；完整流程可查看 [CC Switch 详细步骤](/docs/tools/cc-switch)。

   [![确认 CC Switch 导入信息](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)

   导入前检查服务商、模型和端点信息。
5. 保存并启用服务商，完全退出并重新打开 Gemini CLI。

   [![启用导入后的 CC Switch 配置](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)

   导入成功后启用配置并重启 Agent。

## 3. 手动配置 {#manual}

### 3.1 将 API Key 写入 Gemini CLI 的用户 .env 配置文件

| 系统 | 用户配置文件 |
| --- | --- |
| Windows | `%USERPROFILE%\.gemini\.env` |
| macOS / Linux | `~/.gemini/.env` |

.env

```
GEMINI_API_KEY=此处替换为 API Key
GOOGLE_GEMINI_BASE_URL=__NEW_API_SERVER_ADDRESS__
GEMINI_MODEL=此处替换为准确的模型 ID
```

Gemini CLI 从当前目录向上查找 .env，再读取用户级 ~/.gemini/.env，并使用找到的第一份配置文件，而不是合并所有文件。写入用户级 .env 后，关闭终端不会清除密钥；请将该文件视为私密配置，不要提交到 Git。如果项目目录已有 .env，请确认它没有覆盖或遗漏上述配置项。

### 3.2 Base URL 和认证头说明

- GOOGLE_GEMINI_BASE_URL 使用服务根地址，不带 /v1 或 /v1beta；Google Gen AI SDK 会自行拼接 API 版本和模型路径。
- 默认按 Gemini 原生方式发送 x-goog-api-key。
- 只有网关明确要求 Authorization: Bearer 时，才额外设置下面的认证机制。

.env

```
GEMINI_API_KEY_AUTH_MECHANISM=bearer
```

如需使用该认证机制，请将这一行也写入同一个用户级 .env 配置文件，不要只在当前终端临时设置。

不要在没有认证错误的情况下随意切换认证头。

## 4. 启动并验证 {#verify}

1. 运行 gemini。
2. 首次提示认证方式时选择 Use Gemini API key，不要选择 Google 登录或 Vertex AI。
3. 发送一个简短提示并等待完整响应。
4. 打开 [使用日志](/usage-logs)，确认请求使用预期的 Gemini 模型。

临时覆盖模型

```
gemini --model "此处替换为准确的模型 ID"
```

模型选择优先级为：--model、GEMINI_MODEL、settings.json 中的 model.name、默认模型。

## 5. 常见问题 {#troubleshooting}

### Gemini CLI 仍使用 Google 登录

重启 CLI 并选择 Use Gemini API key；确认用户级 ~/.gemini/.env（Windows 为 %USERPROFILE%\.gemini\.env）中写入了 GEMINI_API_KEY，且项目 .env 没有抢先覆盖用户文件。

### 401 或 Invalid API key

- 确认密钥、分组和模型权限有效。
- 默认先使用 x-goog-api-key；如果使用日志或网关说明明确要求 Bearer Token，再设置 GEMINI_API_KEY_AUTH_MECHANISM=bearer。
- 不要同时用 GOOGLE_API_KEY 配置 Vertex AI，这会改变认证路径。

### 404 Not Found

- GOOGLE_GEMINI_BASE_URL 不要带 API 版本路径。
- 模型必须支持 Gemini 原生接口；OpenAI 兼容模型不能只靠修改模型 ID 在 Gemini CLI 中使用。

### 自定义地址被拒绝

Gemini CLI 要求远程 Base URL 使用 HTTPS。只有 localhost、127.0.0.1 和 [::1] 可以使用 HTTP。

## 6. 官方参考 {#references}

- [Gemini CLI 认证设置](https://geminicli.com/docs/get-started/authentication/)
- [Gemini CLI 配置参考](https://geminicli.com/docs/reference/configuration/)
- [Gemini CLI 模型路由](https://geminicli.com/docs/cli/model-routing/)
- [Gemini CLI 官方仓库](https://github.com/google-gemini/gemini-cli)
