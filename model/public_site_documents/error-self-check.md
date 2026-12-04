## 模型官方错误 {#model-official-errors}

### 模型容量不足 {#model-capacity-insufficient}

**错误信息**

```text
Selected model is at capacity. Please try a different model.
```

**原因**

OpenAI 及其他官方厂商暂时缺乏足够的算力。

**解决方法**

1. 如果希望保留缓存命中率，请持续重试请求，等待 OpenAI 通过排队分配算力。
2. 切换到新对话或新分组，让后台有机会选择其他账号。不同账号可能位于不同区域，各区域的算力紧张程度可能不同，这样做可能会有所好转，也可能仍会遇到同样的算力不足。

### OpenAI {#openai-server-overloaded}

**错误信息**

```text
stream disconnected before completion: Our servers are currently overloaded. Please try again later.
```

**原因**

OpenAI 等模型厂商的服务器过载。

**解决方法**

1. 重试

### OpenAI官方异常错误 {#openai-processing-error}

**错误信息**

```text
stream disconnected before completion: An error occurred while processing your request. You can retry your request, or contact us through our help center at help.openai.com if the error persists.
```

**原因**

可能是 OpenAI 等模型供应商服务器超载，也可能是 OpenAI 内部的临时 Bug。

**解决方法**

1. 重试

## 用户客户端错误 {#user-client-errors}

### 401 认证失败 {#client-authentication-failed}

**错误信息**

```text
Unauthorized
```

**原因**

API Key 或鉴权请求头缺失、已过期或无效。

**解决方法**

1. 确认 API Key 处于启用状态、复制时没有多余空格，并且有权使用所选模型。
2. 按接口要求的鉴权格式发送密钥，例如 `Authorization: Bearer <API_KEY>`。
3. 检查客户端 Base URL，确保指向本服务，并使用所选协议要求的路径。

### 401 提供的API密钥不正确，密钥无效 {#client-invalid-api-key}

**错误信息**

```text
unexpected status 401 Unauthorized: Incorrect API key provided

auth error: 401, auth error code: invalid_api_key
```

**原因**

密钥错误，或者请求的网站错误（例如直接请求 OpenAI 官网）

**解决方法**

1. 重新通过 CC Switch 导入（最简单）
2. 确认密钥和网址（Base URL 是否对应）

### 402 一直重连，等待网络 {#client-network-reconnecting}

**错误信息**

```text
Reconnegting...waiting network
```

**原因**

用户网络故障

**解决方法**

1. 检查网络是否连通

## 中转站错误 {#relay-errors}

### 流式输出中断，请求太多 {#relay-stream-too-many-pending-requests}

**错误信息**

```text
stream disconnected before completion: Too many pending requests, please retry later
```

**原因**

真正原因是上游渠道的排队请求数达到上限，大概号池不足，小概率OpenAI算力不足

**解决方法**

1. 多重试，或者避开使用高峰
2. 如果长时间不行，点击上方“关于”，联系管理员询问

## 其他错误 {#other-errors}

### 响应流中断 {#relay-stream-interrupted}

**错误信息**

```text
stream disconnected before completion: stream closed before response.completed
```

**原因**

上游连接或中转链路在响应完成前关闭。

**解决方法**

1. 重试请求；临时性的上游断开可能在稍后重试时恢复。
2. 如果持续出现，请尝试其他可用模型或分组，并检查渠道健康状态和使用日志。
