将本服务注册为 OpenClaw 的自定义模型服务商，再把默认 Agent 指向该服务商。

配置核验

OpenClaw 当前使用 ~/.openclaw/openclaw.json，格式为 JSON5。自定义服务商配置位于 models.providers，默认模型位于 agents.defaults.model.primary。

## 1. 准备 API Key 和模型 {#prepare}

1. 在 [API Key 页面](/keys) 创建密钥。
2. 在 [模型定价页面](/pricing) 复制准确的模型 ID。
3. 根据模型支持的接口选择 OpenClaw api 值和 Base URL，不要只根据模型名称猜测接口。

| 模型接口 | OpenClaw api 值 | Base URL |
| --- | --- | --- |
| `/v1/responses` | `openai-responses` | `__NEW_API_SERVER_ADDRESS__/v1` |
| `/v1/chat/completions` | `openai-completions` | `__NEW_API_SERVER_ADDRESS__/v1` |
| `/v1/messages` | `anthropic-messages` | `__NEW_API_SERVER_ADDRESS__` |

## 2. 在 openclaw.json 中直接保存 API Key {#save-key}

OpenClaw 的主配置文件为 ~/.openclaw/openclaw.json（Windows 对应 %USERPROFILE%\.openclaw\openclaw.json），格式为 JSON5。将 API Key 直接写入该用户级配置文件，关闭终端后仍然有效。不要把含有明文密钥的项目配置提交到 Git。

## 3. 编辑 openclaw.json {#config}

先运行下面的命令查看当前实际生效的配置文件，再把示例合并到该文件。示例按 Responses 接口编写；如果所选模型只支持 Chat Completions，请把 api 改为 openai-completions。

终端

```
openclaw config file
```

openclaw.json

```json
{
  models: {
    mode: "merge",
    providers: {
      alltokenapi: {
        baseUrl: "__NEW_API_SERVER_ADDRESS__/v1",
        apiKey: "此处替换为 API Key",
        api: "openai-responses",
        models: [
          {
            id: "此处替换为准确的模型 ID",
            name: "此处替换为准确的模型 ID",
          },
        ],
      },
    },
  },
  agents: {
    defaults: {
      model: {
        primary: "alltokenapi/此处替换为准确的模型 ID",
      },
    },
  },
}
```

需要替换三处模型 ID，且大小写必须一致。models.mode 默认为 merge，显式写出是为了避免误用 replace 后隐藏内置模型目录。

JSON5 与密钥

OpenClaw 允许注释、未加引号的键和尾随逗号。请确认 apiKey 已替换为真实密钥，并限制配置文件的访问权限。

## 4. 验证配置 {#verify}

先执行只读检查，确认配置、服务商模型和默认模型都已生效。

只读检查

```
openclaw config validate
openclaw models list --provider alltokenapi
openclaw models status
```

- config validate 成功。
- 模型列表中出现 alltokenapi/模型ID。
- models status 的默认模型与认证状态正确。

需要真实发起一次最小模型请求时，可以运行以下探测命令。它会消耗少量 Token 并可能触发限流。

真实请求探测

```
openclaw models status --probe --probe-provider alltokenapi
```

完成后启动一个简短 Agent 任务，并在[使用日志](/usage-logs) 中确认请求模型、接口和状态。

## 5. 配置何时生效 {#reload}

OpenClaw 默认使用 gateway.reload.mode: hybrid。models 和 agents 的修改可热加载，通常不需要手动重启 Gateway。

如果已将热加载设为 off，或运行中的会话仍保留旧模型，请按当前部署方式重启 Gateway。已有会话可能继续使用创建时的模型，新会话会读取新默认值。

## 6. 常见问题 {#troubleshooting}

### Invalid config 或 Gateway 拒绝启动

诊断命令

```
openclaw config validate
openclaw doctor
```

- 检查 JSON5 层级和逗号。
- 检查 models.providers.alltokenapi.apiKey 是否已填写有效密钥。
- 不要添加文档中不存在的字段；OpenClaw 会拒绝未知字段。

### 404 或请求路径错误

- Responses 与 Chat Completions 的 Base URL 都以 /v1 结尾。
- anthropic-messages 使用不带 /v1 的服务根地址。
- 自定义 OpenAI 兼容服务商未填写 api 时默认走 openai-completions，不会自动改用 Responses。

### 模型显示但无法调用

- 检查 models.providers.alltokenapi.models[].id 与默认模型中的 ID 是否完全一致。
- 确认模型支持工具调用；能普通对话不代表能完成 Agent 工具循环。
- 运行 openclaw models status --probe --probe-provider alltokenapi，区分认证、格式和模型错误。

### 不确定 contextWindow 或 maxTokens

不要猜测这些值。未确认时省略 reasoning、input、cost、contextWindow、contextTokens 和 maxTokens，让服务端限制请求；只有拿到准确模型元数据后再补充。

## 7. 官方参考 {#references}

- [OpenClaw 配置指南](https://docs.openclaw.ai/gateway/configuration)
- [自定义服务商与 Base URL](https://docs.openclaw.ai/gateway/config-tools#custom-providers-and-base-urls)
- [OpenClaw config 命令](https://docs.openclaw.ai/cli/config)
- [OpenClaw models 命令](https://docs.openclaw.ai/cli/models)
