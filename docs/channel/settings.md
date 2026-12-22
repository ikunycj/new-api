# 渠道设置

渠道的 `setting` 保存格式化、思考内容转换、代理等通用设置。`settings` 保存厂商特定选项、可选请求字段的透传策略和上游模型同步设置。两者是不同的 JSON 字段，不能混用。

字段定义见 [ChannelSettings / ChannelOtherSettings](../../relaykit/dto/channel_settings.go)，持久化入口见 [渠道模型](../../model/channel.go)。

## 常用通用设置

| 字段 | 类型 | 用途 |
| --- | --- | --- |
| `force_format` | 布尔值 | 在 OpenAI 兼容响应处理路径中按网关结构重新序列化响应；不代表任意协议都能自动转换为 OpenAI |
| `thinking_to_content` | 布尔值 | 在支持该选项的 OpenAI 兼容流式处理路径中，将 `reasoning_content` 以 `<think>` 标签拼接到正文 |
| `proxy` | 字符串 | 该渠道请求使用的代理地址；支持 `http`、`https`、`socks5`、`socks5h` |

例如，下面的内容应写入渠道的 `setting`：

```json
{
  "force_format": true,
  "thinking_to_content": true,
  "proxy": "socks5://proxy.example.com:1080"
}
```

这些选项的实际适用范围由具体适配器决定。响应处理见 [OpenAI 响应处理](../../relay/channel/openai/relay-openai.go)，流式转换见 [流式格式处理](../../relay/channel/openai/helper.go)，代理支持见 [HTTP 客户端](../../service/http_client.go)。

## 其他设置

`settings` 中包括 `azure_responses_version`、`vertex_key_type`、`aws_key_type`、`allow_service_tier`、`disable_store` 和上游模型同步选项等。按对应渠道类型和管理界面填写，完整字段以 DTO 为准。

可选字段的过滤与透传见 [Relay 请求字段处理](../../relay/common/relay_info.go)。自动探测使用独立的路由策略设置，见 [自动探测](probes.md)。

### 自动同步上游模型

在「编辑渠道 → 高级设置 → 检测上游模型设置」中同时开启检测和自动同步后，定时任务会逐个测试待新增的模型。已在渠道中、已由模型映射覆盖或已忽略的模型会跳过。每个模型每轮先测试 1 次，失败后最多重试 3 次，成功即停止。只有通过的模型会加入渠道并启用路由。失败的模型留在待处理列表，下轮检测时仍符合条件就会重新测试。

测试会调用上游接口，可能产生费用。识别为生图模型时会请求生成一张图片，收到图片链接或图片数据才算成功。未配置价格的新模型使用系统已有的估算规则记录测试用量。测试结果不更新渠道健康探测样本。手动检测仍只列出变更，手动应用和移除模型的流程保持不变。

## 协议转换与提示词缓存

网关为发送到 Claude Messages 的请求默认添加顶层 `cache_control: {"type":"ephemeral"}`，使用 5 分钟有效期。该规则覆盖 Anthropic 官方 API、Vertex AI 和第三方 Claude 兼容端点，适用于原生 Messages 透传以及从 Chat Completions 和 Responses 转换的请求。网关在参数覆盖后检查最终请求，已有的 Claude 顶层设置或显式内容块断点优先。OpenAI 的 `prompt_cache_options.mode="explicit"` 控制 OpenAI 自身的缓存。请求转成 Claude Messages 后仍按 Claude 的缓存规则处理。 [Claude 提示词缓存](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)

Amazon Bedrock Runtime 的 Claude 模型支持提示词缓存时，网关用内容块断点启用缓存，并保留已有的块级控制。第三方端点是否识别请求的缓存控制取决于其实现。Vertex AI 项目如果关闭了 Claude 提示词缓存，上游会拒绝带缓存控制的请求。网关根据上游返回的缓存读写量结算。 [Amazon Bedrock 提示词缓存](https://docs.aws.amazon.com/bedrock/latest/userguide/prompt-caching.html) [Vertex Claude 提示词缓存](https://cloud.google.com/vertex-ai/generative-ai/docs/partner-models/claude/prompt-caching)

Chat Completions 与 Responses 互转时传递 `prompt_cache_key`、`prompt_cache_retention`、`prompt_cache_options` 和两种协议都支持的显式断点。Chat 转 GPT-6.2 的 Responses 请求时，系统和开发者消息保留在有序的 `input` 中，使它们仍可参与前缀缓存。OpenAI 缓存有效期与 Claude 缓存有效期由各自的上游管理。Claude Messages 转 OpenRouter 的 Claude Chat 时，也会传递顶层 `cache_control`。 [OpenAI 提示词缓存](https://developers.openai.com/api/docs/guides/prompt-caching) [OpenRouter 提示词缓存](https://openrouter.ai/docs/guides/best-practices/prompt-caching)

Gemini 上游自行处理隐式缓存。`cachedContent` 是 Gemini 专用的显式缓存资源引用，请使用 Gemini 原生路由发送，或在需要转换协议时直接提供完整上下文。 [Gemini 上下文缓存](https://aistudio.google.com/docs/caching?generate-content=true)
