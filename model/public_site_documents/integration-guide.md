将 IKUN LOVE API 接入 Claude Code、Codex、Cursor、Cline、Kilo Code 等常用 Agent 工具。

IKUN LOVE API 同时提供 OpenAI 兼容、Anthropic Claude Messages 兼容和 Gemini 兼容接口。大多数 Agent、IDE 插件和桌面客户端只要能自定义 Base URL、API Key 和 Model ID，就可以接入。

## 开始前准备 {#prepare}

在配置任何工具之前，先准备好以下信息：

1. 在 IKUN LOVE API 工作台创建 API Key。
2. 从模型列表获取准确的 Model ID。
3. 确认工具支持的协议类型：OpenAI Compatible、OpenAI Responses、Anthropic Claude Messages 或 Gemini Compatible。

建议把密钥保存到客户端的私有配置文件或凭据存储中。文档中的 API Key 只是占位示例，不要将真实密钥写入项目共享配置。

## Agent 客户端 {#agent-clients}

在 [API Key 页面](/keys) 点击密钥旁的「快速接入」，选择客户端和默认模型。点击「更多」可选择其他客户端。

- 已安装 CC Switch 时，点击「使用 CC Switch 一键导入」，在应用中确认并启用配置。
- 自己配置时，点击「查看教程」打开客户端的手动配置章节。没有专属教程的客户端会打开本页的通用指南。
- 交给 Agent 配置时，点击「复制指令」，将包含服务地址、协议、模型和文档链接的指令粘贴给 Agent。请在本地输入密钥，避免将密钥发送到聊天中。

![](./images/integrations/cc-switch-logo.png)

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
