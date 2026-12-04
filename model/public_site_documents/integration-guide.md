将 IKUN LOVE API 接入 Claude Code、Codex、Cursor、Cline、Kilo Code 等常用 Agent 工具。

IKUN LOVE API 同时提供 OpenAI 兼容、Anthropic Claude Messages 兼容和 Gemini 兼容接口。大多数 Agent、IDE 插件和桌面客户端只要能自定义 Base URL、API Key 和 Model ID，就可以接入。

## 开始前准备 {#prepare}

在配置任何工具之前，先准备好以下信息：

1. 在 IKUN LOVE API 工作台创建 API Key。
2. 从模型列表获取准确的 Model ID。
3. 确认工具支持的协议类型：OpenAI Compatible、OpenAI Responses、Anthropic Claude Messages 或 Gemini Compatible。

建议把密钥保存到客户端的私有配置文件或凭据存储中。文档中的 API Key 只是占位示例，不要将真实密钥写入项目共享配置。

## Agent 客户端 {#agent-clients}

推荐使用 CC Switch 管理 Agent 客户端配置。本站 API Key 页面支持为 Claude Code、Codex 和 Gemini CLI 发起一键导入，其他已收录客户端可按对应指南手动配置。

![](/migration-doc-images/integrations/cc-switch-logo.png)

CC Switch

统一管理多个 Agent 客户端和服务商配置。

[查看接入指南](/docs/tools/cc-switch) [官网](https://ccswitch.io/zh/)

Claude Code

在终端中使用 Claude 进行编码和项目协作。

[查看接入指南](/docs/tools/claude-code) [官网](https://code.claude.com/)

Codex

连接 OpenAI Codex，执行代码任务和工作流。

[查看接入指南](/docs/tools/codex) [官网](https://openai.com/codex/)

Gemini CLI

通过命令行使用 Gemini 模型完成开发任务。

[查看接入指南](/docs/tools/gemini) [官网](https://geminicli.com/)

Hermes Agent

使用 Hermes Agent 连接统一 API 服务。

[查看接入指南](/docs/tools/hermes) [官网](https://hermes-agent.nousresearch.com/)

OpenClaw

为 OpenClaw 配置自定义模型服务商和接口。

[查看接入指南](/docs/tools/openclaw) [官网](https://docs.openclaw.ai/)

OpenCode

在终端工作流中接入 OpenCode 模型服务商。

[查看接入指南](/docs/tools/opencode) [官网](https://opencode.ai/)

Cursor

为 Cursor 配置兼容接口、API Key 和模型。

[查看接入指南](/docs/api/integration) [官网](https://cursor.com/)

Cline

在 Cline 中接入自定义 OpenAI 兼容服务。

[查看接入指南](/docs/api/integration) [官网](https://cline.bot/)

Kilo Code

使用自定义 Base URL 连接 Kilo Code。

[查看接入指南](/docs/api/integration) [官网](https://kilocode.ai/)

## AI 客户端 {#ai-clients}

AI 客户端需要根据自身支持的协议填写 Base URL、API Key 和 Model ID。 请先查看 API 模型接口，再按客户端的配置说明接入。

统一 API 模型接口

查看鉴权、Base URL、协议和请求示例。

[查看接口文档](/docs/api/integration)
