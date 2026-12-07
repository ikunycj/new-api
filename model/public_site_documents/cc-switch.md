cc switch是一款主流AI客户端的配置管理软件，帮助您一键配置AI客户端

## 1. 下载 CC Switch {#download}

1. 打开 [CC Switch 发布页](https://github.com/farion1231/cc-switch/releases)，选择最新版本。

   [![CC Switch 发布页安装包列表](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)](/migration-doc-images/cc-switch/step-01-1520.f704c73a6eb1.webp)

   在发布页选择适合自己设备的安装包。
2. 在页面底部的安装包列表中选择与操作系统和 CPU 架构匹配的文件；也可以查看 [官方安装指南](https://ccswitch.io/zh/docs?section=getting-started&item=installation) 确认安装方式。

## 2. 使用和导入 {#usage}

使用前可以先阅读 [CC Switch 官方文档](https://ccswitch.io/zh/docs) 和 [官方快速上手文档](https://ccswitch.io/zh/docs?section=getting-started&item=quickstart)。

### 2.1 一键导入 CC Switch 配置 {#one-click-import}

一键导入支持 CC Switch v4.0.39 的全部 16 个供应商配置目标。

1. 登录本站，进入 [API Key 页面](/keys) 并创建密钥。

   [![创建 API Key](/migration-doc-images/cc-switch/step-02-1520.ebee24073ddb.webp)](/migration-doc-images/cc-switch/step-02-1520.ebee24073ddb.webp)

   在 API Key 页面创建用于导入的密钥。
2. 填写密钥名称，选择分组后保存密钥；分组的计费方式可查看 [模型定价说明](/docs/model-pricing)。

   [![填写 API Key 名称和分组](/migration-doc-images/cc-switch/step-03-1520.5e3bd8e9b8b5.webp)](/migration-doc-images/cc-switch/step-03-1520.5e3bd8e9b8b5.webp)

   填写密钥名称并选择分组。
3. 点击密钥行的「一键导入」，选择要配置的客户端。

   [![打开 CC Switch 导入入口](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)](/migration-doc-images/cc-switch/step-04-1520.03c352daa9ff.webp)

   创建密钥后打开 CC Switch 导入入口。
4. 确认配置后，点击弹窗中的「一键导入」，并允许浏览器唤起应用。若应用未打开，可 [前往 CC Switch 官网下载](https://ccswitch.io) 并安装，完成后回到导入弹窗重试。

   [![打开 CC Switch 导入对话框](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)](/migration-doc-images/cc-switch/step-05-1520.0d6281dc4d60.webp)

   允许浏览器打开 ccswitch:// 链接后查看导入对话框。
5. 在 CC Switch 中确认并启用导入的供应商，然后重启对应 Agent 客户端使配置生效。

   [![确认 CC Switch 导入信息](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)](/migration-doc-images/cc-switch/step-06-1520.f89c84dae388.webp)

   导入前检查服务商、模型和端点信息。

   [![启用导入后的 CC Switch 配置](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)](/migration-doc-images/cc-switch/step-07-1520.24a51ac729c8.webp)

   导入成功后启用配置并重启 Agent。

### 2.2 手动配置 CC Switch {#manual-config}

1. 打开 CC Switch，点击右上角加号添加模型供应商。

   [![在 CC Switch 中添加供应商](/migration-doc-images/cc-switch/step-08-1520.e53705f90a86.webp)](/migration-doc-images/cc-switch/step-08-1520.e53705f90a86.webp)

   点击加号添加模型供应商。
2. 选择统一供应商或 Codex 供应商，自定义配置，然后下滑填写具体配置。

   [![选择 CC Switch 供应商类型](/migration-doc-images/cc-switch/step-09-1520.786f116444c5.webp)](/migration-doc-images/cc-switch/step-09-1520.786f116444c5.webp)

   选择与目标客户端匹配的供应商类型。
3. 按照图示填写信息，红框标注项为必填；需要 API Key 时可直接前往 [API Key 页面](/keys) 创建密钥，完成后点击添加。

   [![填写 CC Switch 模型配置](/migration-doc-images/cc-switch/step-10-1520.ba6f0311bcdd.webp)](/migration-doc-images/cc-switch/step-10-1520.ba6f0311bcdd.webp)

   填写红框标注的必需配置。
4. 点击启用，并重启对应的 Agent 客户端。

   [![启用 CC Switch 模型配置](/migration-doc-images/cc-switch/step-11-1520.0283546e75b8.webp)](/migration-doc-images/cc-switch/step-11-1520.0283546e75b8.webp)

   保存后启用配置并重启客户端。

## 高级用法 {#advanced}

### [在 Claude Code 中使用 ChatGPT](https://ccswitch.io/zh/tutorials/claude-codex-routing-guide)

### [在 Codex 中使用 Claude 模型](https://ccswitch.io/zh/tutorials/codex-claude-routing-guide)

### [更多高级用法请见 CC Switch 官网](https://ccswitch.io/zh/tutorials)
