同一个 API Key 和网关地址，支持客户端使用三种主流文本请求格式；对于已配置且兼容的上游，new-api 会在服务端完成协议转换。

## 支持的三种请求格式 {#supported-formats}

客户端可以使用下面任意一种格式发起请求。客户端协议与上游协议不同时，new-api 会按模型和渠道配置转换请求、响应以及流式事件。

| 请求格式 | 请求路径 | 核心请求字段 | 官方接口文档 | 常见客户端 |
| --- | --- | --- | --- | --- |
| OpenAI Chat Completions | `POST /v1/chat/completions` | `messages` | [OpenAI Chat Completions API Reference](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) | OpenAI SDK、DeepSeek 兼容客户端及其他 OpenAI Chat 客户端 |
| OpenAI Responses | `POST /v1/responses` | `input` | [OpenAI Responses API Reference](https://developers.openai.com/api/reference/resources/responses/methods/create) | Codex 及使用 OpenAI Responses API 的客户端 |
| Anthropic Messages | `POST /v1/messages` | `messages`、`max_tokens` | [Anthropic Messages API Reference](https://docs.anthropic.com/en/api/messages) | Claude Code、Anthropic SDK 及兼容客户端 |

客户端不需要关心上游协议

例如，Codex 可以继续发送 Responses 请求调用 Claude 或 OpenAI Chat 模型；Claude Code 也可以继续发送 Messages 请求调用 OpenAI Chat 模型。转换能力取决于当前模型和渠道是否支持并配置了对应路由，不代表每个上游模型都支持全部格式。

## 标准请求示例 {#request-examples}

### 1. OpenAI Chat Completions

使用 `messages` 表示对话历史。

cURL

```bash
curl "__NEW_API_SERVER_ADDRESS__/v1/chat/completions" \
  -H "Authorization: Bearer sk-your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model-id",
    "messages": [
      {"role": "user", "content": "你好"}
    ]
  }'
```

### 2. OpenAI Responses

使用 `input` 表示用户输入，Codex 默认使用这一类接口。

cURL

```bash
curl "__NEW_API_SERVER_ADDRESS__/v1/responses" \
  -H "Authorization: Bearer sk-your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model-id",
    "input": "你好"
  }'
```

### 3. Anthropic Messages

使用 `messages` 和 `max_tokens`，并携带 `anthropic-version` 请求头。

cURL

```bash
curl "__NEW_API_SERVER_ADDRESS__/v1/messages" \
  -H "x-api-key: sk-your-api-key" \
  -H "anthropic-version: 2023-06-01" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "your-model-id",
    "max_tokens": 1024,
    "messages": [
      {"role": "user", "content": "你好"}
    ]
  }'
```

将示例中的 `sk-your-api-key` 和 `your-model-id` 替换为实际 API Key 与模型 ID。模型 ID 以当前密钥请求 `GET /v1/models` 返回的列表为准。
