# 图片代理网关

[文档首页](README.md) · [完整控制台部署](deployment.md) · [处理参数](processing.md)

支持两种公开 URL：

```text
GET|HEAD /{image-path}?style={style}
GET|HEAD /fetch/{style}?url={encoded-absolute-source-url}
```

路径入口只接受一个非空 `style` 参数；任意 `w`、`h` 或滤镜参数不能覆盖已发布样式。样式公开标识全局唯一，URL 不携带源站标识或发布版本。

完整部署与直接运行 Go 服务均使用图片根路径，例如 `http://localhost:8080/a.jpg?style=avatar`；控制台使用独立子路径 `/console/`。

## 独立 YAML 网关

`cmd/gateway` 使用 YAML 独立配置，无需数据库，不提供管理控制台。需要网页管理时使用 [完整部署](deployment.md) 或 [本地管理服务](development.md)。`cmd/server` 的图片网关从数据库读取已发布样式。

### Docker Compose

在根目录 `.env` 设置一个随机密钥：

```dotenv
IMAGOR_SECRET=replace-with-your-random-secret
```

然后运行：

```sh
docker compose -f docker-compose.gateway.yml up --build -d
```

默认 Compose 启动 gateway 和 imagor，使用签名模式（`gateway.imagor_unsafe: false`）。imagor 仅在容器网络内可访问，不映射宿主机端口；该模式下两边使用同一密钥和 HMAC-SHA256 签名。示例采用 `shumc/imagor:latest`，实际部署可替换为验证过的固定版本。

访问：

```text
http://localhost:8080/gopher.png?style=thumbnail
```

示例保存了两个内部发布版本：`v1` 等比缩放到 300×300 内，`v2` 按顶部裁剪到 400×400。公开地址自动选择最新的 `v2`，业务无需拼接版本。

### 复用已有 unsafe imagor

已有处理器启用了 `IMAGOR_UNSAFE=true` 时，在 `.env` 中设置以下变量，地址替换为实际可达地址：

```dotenv
IMAGOR_URL=https://imagor.internal.example.com
GATEWAY_IMAGOR_UNSAFE=true
IMAGOR_SECRET=replace-with-your-random-app-secret
GATEWAY_SOURCE_BASE_URL=https://gateway.internal.example.com
```

`IMAGOR_URL` 指向已有 unsafe 服务；`GATEWAY_SOURCE_BASE_URL` 是该处理器可访问的网关地址，必须保留 `/_source/`。应用的 `IMAGOR_SECRET` 仍必填，用于内部回源签名；无需修改已有处理器的密钥或 sha256 设置。其 HTTP loader 必须能访问并允许该回源主机和端口。

只构建并启动 gateway，显式跳过 `depends_on` 中的 imagor：

```sh
docker compose --env-file .env -f docker-compose.gateway.yml up --build -d --no-deps gateway
```

后续重建或更新也使用该命令；不指定服务或省略 `--no-deps` 会按默认 Compose 依赖启动 imagor。该开关只控制网关发往已有处理器的 `/unsafe/` 请求，不会替处理器启用 unsafe 模式。

### 本机 Go + Docker imagor

在 PowerShell 的第一个终端运行 imagor：

```powershell
docker run --rm -p 127.0.0.1:8000:8000 `
  -e IMAGOR_SECRET=local-development-only `
  -e IMAGOR_SIGNER_TYPE=sha256 `
  -e HTTP_LOADER_ALLOWED_SOURCES=host.docker.internal:8080 `
  shumc/imagor:latest
```

第二个终端从仓库根目录启动 Go 网关：

```powershell
go run ./cmd/gateway --config config/config.gateway.yaml
```

示例配置使用 Docker Desktop 的 `host.docker.internal` 让 imagor 回连宿主机 Go 服务。Linux Docker 需要在 `docker run` 增加 `--add-host=host.docker.internal:host-gateway`，或改用上面的 Compose 方式。若 imagor 也运行在宿主机，可把 `source_base_url` 设置为 `http://localhost:8080`。

`GET /health` 提供存活检查，不表示 imagor 或源站已就绪。

## 配置

完整示例见 `config/config.gateway.yaml`。内部 `styles.thumbnail.v1/v2` 是发布记录，不是公开路由片段：

```yaml
gateway:
  enabled: true
  imagor_url: "http://localhost:8000"
  imagor_secret: "local-development-only"
  imagor_unsafe: false
  source_base_url: "http://host.docker.internal:8080"
  # 可选：不带 style 时直接返回该目录中的原图，不经过 imagor
  default_source_url: "https://assets.example.com/media/"
  request_timeout: 30s
  allow_private_sources: false
  fetch_allowed_sources:
    - "https://partner.example.com/images/"
  styles:
    thumbnail:
      v1:
        source_url: "https://assets.example.com/media/"
        width: 300
        height: 300
        fit: contain
        quality: 80
        format: webp
      v2:
        source_url: "https://assets.example.com/media/"
        width: 400
        height: 400
        fit: cover
        position: top
        quality: 85
        format: webp
```

`/products/a.jpg?style=thumbnail` 对应 `https://assets.example.com/media/products/a.jpg`。

| 配置                    | 说明                                                                                                                                       |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `imagor_url`            | Go 网关访问 imagor 的地址                                                                                                                  |
| `source_base_url`       | imagor 访问 Go 网关的内部地址；不要指向会丢失内部路径的 CDN                                                                                |
| `imagor_secret`         | 必填，用于签名 `/_source/`；默认签名模式下与 imagor 共用，处理器使用 `IMAGOR_SIGNER_TYPE=sha256`                                           |
| `imagor_unsafe`         | 布尔值，默认 `false`；设为 `true` 时向已有 `IMAGOR_UNSAFE=true` 处理器发送 `/unsafe/` 请求，无需修改其密钥或 sha256 设置                   |
| `default_source_url`    | 独立 YAML 模式的不带 style 请求使用的原图目录；省略则返回 404。在线模式仅在首次创建 catalog 时导入为初始默认源站，控制台不提供默认源站编辑 |
| `source_url`            | 每个发布快照的 HTTP(S) 源站目录；省略时该快照仅支持 fetch，不允许凭据、query 或 fragment                                                   |
| `fetch_allowed_sources` | `/fetch` 可访问的源站目录列表，精确匹配协议、域名和端口，并限制路径前缀；空列表禁用 fetch                                                  |
| `width` / `height`      | 0..8192；`original` 可保留原尺寸；`cover` 必须同时指定两项                                                                                 |
| `fit`                   | `contain`、`cover`、`stretch`、`full-fit-in`、`adaptive-fit-in`、`adaptive-full-fit-in`、`original`                                        |
| `position`              | `center`（默认）、`top`、`bottom`、`left`、`right`、`smart`，用于裁剪定位                                                                  |
| `quality`               | 1..100，省略或 0 使用 80                                                                                                                   |
| `format`                | `jpeg/png/webp/avif/gif/heif/jxl/tiff/jp2/svg`，具体可用编码器取决于 imagor 构建                                                           |

`source_url` 的末尾 `/` 可省略，始终按目录处理。`fetch_allowed_sources` 同样按目录边界匹配：`/images/` 不会匹配 `/images-other/`。样式内部版本使用 `v1`、`v2` 等正整数编号，网关按数字选择最大版本。每个版本保存独立的处理参数与原图目录，公开 URL 不含版本。路径整体是原图相对路径，样式全局唯一。独立 YAML 模式每个版本显式填写 `source_url`，留空表示只使用 fetch；在线模式通常在样式中选择源站，发布时固定实际目录。

环境变量覆盖：`IMAGOR_URL`、`IMAGOR_SECRET`、`GATEWAY_IMAGOR_UNSAFE`、`GATEWAY_SOURCE_BASE_URL`、`GATEWAY_PUBLIC_URL`、`GATEWAY_DEFAULT_SOURCE_URL`、`GATEWAY_ENABLED`、`GATEWAY_REQUEST_TIMEOUT`、`GATEWAY_ALLOW_PRIVATE_SOURCES`。Go 命令不会自动加载 `.env`；Compose 会将配置中声明的环境变量传入容器。详见 [配置参考](configuration.md)。

在完整 API 服务中使用时，把 gateway 配置段复制到 `config.dev.yaml` 或自己的部署配置中并启用，`cmd/server` 会注册相同的图片入口；现有 `/v1`、健康检查等路由保留。

## 文件名和远程 URL

主入口只需对文件名做正常 URL 编码，不需要编码整个源站地址。例：文件名 `猫 a#%.jpg` 在路径中写成 `%E7%8C%AB%20a%23%25.jpg`。不接受点目录、反斜杠、连续斜杠或多层编码后的路径穿越。

远程 URL 用标准 query 构造器编码一次：

```js
const query = new URLSearchParams({ url: originalUrl });
const imageUrl = `/fetch/thumbnail?${query}`;
```

`url` 必须为完整 HTTP(S) 地址；`/fetch/thumbnail?url=/uploads/a.jpg` 这种相对地址会返回 400。

解出 `url` 后，网关保留原图 query 的顺序、`+`、百分号编码等内容，适用于带源站签名的地址。不接受额外参数、重复 `url`、用户名密码或 fragment。原图 query 不会变成 imagor 的 query 参数。

## 不带样式的原图

`/products/a.jpg` 不带查询参数时，直接从默认源站读取原图，不调用 imagor。没有默认源站或默认源站已暂停时返回 404；不会自动选择第一个源站。路径检查、来源目录和每次跳转校验、私网阻断以及图片大小限制仍然生效。原图使用 `public, no-cache, must-revalidate`，ETag 与源站地址绑定。

`console`、`fetch` 和 `_source` 为保留路径前缀。与管理 API 共用域名时，已有 `/v1`、`/health`、`/ready` 和 `/swagger` 路由优先，原图文件路径应避开这些端点。

## 错误提示

直接打开无查询参数的根地址 `/` 时，返回 HTTP 200 项目介绍页，说明 imagor-style 的用途、style 路径和 fetch 的接入方法，不展示后台入口。HEAD 返回相同状态与响应头，不返回正文。

浏览器直接打开失败的图片地址时，网关返回中文提示页，只展示原因、处理建议、HTTP 状态码和错误标识。使用方法和 URL 示例集中在首页，异常页不重复展示，也不展示后台入口或管理路径。携带 style 却没有具体文件路径等无效图片请求仍按错误处理。

错误响应保留实际 HTTP 状态码并设置 `Cache-Control: no-store`。请求明确接受 `text/html` 时返回提示页；接受 `application/json` 时返回包含 `status`、`code`、`title`、`message`、`hints` 和 `error` 的 JSON；其他请求返回中文纯文本。后台预览使用 JSON 错误原因，HEAD 不返回正文。

错误提示不回显用户原图 URL、签名参数或处理器原始错误正文。首页示例中的 `avatar` 是占位样式，需要先配置并发布。

常见错误标识：

| 标识                       | 说明                                     |
| -------------------------- | ---------------------------------------- |
| `invalid_image_path`       | 未指定具体图片文件，或路径格式不正确     |
| `invalid_style_parameter`  | style 缺失、为空、重复或包含额外查询参数 |
| `invalid_source_url`       | fetch 地址或完整原图 URL 格式不正确      |
| `style_unavailable`        | 样式不存在、未发布或已暂停               |
| `style_source_unavailable` | 发布版本没有可用源站或源站已暂停         |
| `source_not_allowed`       | 远程来源不在允许访问的目录内             |
| `image_not_found`          | 源站或处理器没有找到图片                 |
| `image_processing_failed`  | 原图读取或处理服务返回异常               |
| `image_timeout`            | 原图读取或图片处理超时                   |

错误标识用于区分失败类型，具体原因以响应消息与服务日志为准。JSON 中的 `status` 保留响应的 HTTP 状态码，`error` 汇总中文原因和建议，供预览等客户端直接显示。公开首页返回 200 仅表示介绍页可访问，不代替 `/ready` 的数据库就绪检查或实际图片处理验证。

## 回源、缓存与限制

请求链路为：浏览器 → Go 网关 → imagor → Go 签名回源接口 → 原图源站。内部 `/_source/...` 地址由网关生成并签名，不作为用户入口。原图在网关与 imagor 之间通过流传输，不上传到本项目存储。

网关校验源站和每次重定向（最多 4 次），并在实际建连前解析、检查 IP，然后直接连接检查过的地址。默认阻止私网、环回、链路本地及常见保留网段。仅在可信的内网部署中按需设置 `allow_private_sources: true`；域名和目录限制仍然有效。原图大小上限为 32 MiB。图像需返回 `image/*`；内部签名回源也允许 `application/pdf` 交给 imagor 渲染，无样式原图透传仍仅允许图像内容。

客户端 Cookie、Authorization 等凭据不会传给 imagor 或原图源站。支持 GET、HEAD、ETag/304、Range 透传；实际范围与条件响应由 imagor 决定。imagor 的重定向不转给客户端，错误正文替换为通用消息，避免暴露内部地址。访问日志隐藏 fetch 的原图 query 和内部回源 token。

路径入口使用 `Cache-Control: public, no-cache, must-revalidate`，浏览器/CDN 可以存储图片，但再次使用前必须向网关校验。CDN 缓存键必须包含 `style` 查询参数；忽略该参数会混用不同样式的图片。网关移除上游长期缓存的 `Expires` 和不能区分样式版本的 `Last-Modified`，并把 ETag 绑定到实际生效的处理版本。客户端旧版 ETag 不会转给新版处理结果，日期条件请求也不会导致旧图错误返回 304。

发布版本号只在内部签名回源地址和缓存键中使用，公开地址保持不变。参数变化或发布版本变化会产生不同的 imagor 处理缓存键。fetch 仍强制 `private, no-store`。如果外部 CDN 设置了强制缓存、忽略源站缓存头，仍需关闭该覆盖规则或在 CDN 侧刷新；已经按旧缓存策略保存的图片也需清理一次。

不提供面向图片访问者的用户鉴权。样式可使用 `expire` 设置固定的 Unix 毫秒截止时间，到期后网关拒绝请求；它不等同于按请求生成的业务访问令牌。imagor 自身缓存及源站签名过期仍需按业务配置。

在线管理以 style 为独立资源，在样式中选择源站，或留空作为 fetch 专用样式；实例已有默认源站时会沿用该值。可选分组仅用于筛选。源站设置和全局 fetch 白名单独立管理。

在线发布保存参数、实际源站目录和发布时间。修改草稿、默认源站或源站目录不改变现有发布；发布下一个版本才切换。历史可以预览或恢复到草稿，再发布生效。暂停样式立即停止公开样式入口，暂停源站只关闭对应路径回源，fetch 继续受全局白名单限制。

独立 YAML 模式仍在启动时复制快照，不能阻止人工编辑旧版本；它不会读取在线管理的数据库。使用在线管理发布的链接，应指向 `cmd/server` 的网关入口。

样式发布版本与原图版本分开。原图被覆盖后的 imagor 原图缓存仍需按源站缓存策略刷新；公开 URL 不设置 `immutable`。

完整分类参数、全部滤镜与嵌套图像合成见 [处理参数](processing.md)。当前不提供 S3 凭据回源或 `!style` 快捷别名；图片转换由独立 imagor 执行。

## 验证

```sh
go test -timeout 2m ./internal/gateway ./internal/modules/gateway ./internal/config
go test -timeout 5m ./...
go build ./...
go vet ./...
```

Go 测试使用本地模拟 imagor 与原图服务，覆盖 URL 解析、拒绝相对 fetch、默认原图回源、全局样式唯一、签名、版本选择、特殊字符、带签名的原图 query、HTTP 响应与错误、超时、源站跳转限制、私网阻断和完整流式请求链路。可手动运行的完整部署测试脚本另外验证真实 imagor 的基础转换与回源，不代表所有编码器和插件均被覆盖。
