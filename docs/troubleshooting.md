# 常见问题

[文档首页](README.md) · [部署指南](deployment.md) · [配置参考](configuration.md)

## 控制台打不开

先确认 Docker 引擎和容器状态：

```bash
docker info
bash scripts/deploy.sh status
bash scripts/deploy.sh logs
```

Windows 使用 `./scripts/deploy.ps1 status` 和 `./scripts/deploy.ps1 logs`。

默认控制台地址为 `http://服务器IP:8080/console/`，图片与 API 共用 8080 端口。若端口冲突，修改 `.env.deploy` 中的 `CONSOLE_PORT` 后执行 `up`。使用服务器公网地址时检查端口映射与防火墙。`BIND_ADDRESS=127.0.0.1` 仅允许本机访问，需经服务器上的外层反向代理进入。

## 初始密码找不到

```bash
bash scripts/deploy.sh credentials
```

该命令读取第一次创建账号时的容器日志，不生成或重置密码。已有数据库、日志轮转或容器重建后，可能已找不到最初那次输出。

如果还有登录凭据，继续使用现有账号。需要额外管理员时，可在可信的运维终端使用 `tool user create`，先通过环境变量提供独立的新账号信息，再运行：

```bash
docker compose --env-file .env.deploy -f docker-compose.deploy.yml exec \
  -e APP_USER_USERNAME -e APP_USER_EMAIL -e APP_USER_PASSWORD \
  app /app/bin/tool user create --config config/config.deploy.yaml
```

三个变量分别为新用户名、邮箱和密码，用户名 / 邮箱不能重复；密码长度为 6–50 个字符。不要通过删除数据库恢复登录，这会丢失样式和发布历史。

## 登录接口 401 或页面提示会话过期

重新登录。重启时改变 `JWT_SECRET` 会使旧令牌失效；部署脚本生成的 `.env.deploy` 应持续保留。

前端固定通过当前域名的 `/v1` 访问 API，外层代理需要保留路径。仅上传 `web/dist` 而未配置 API 转发会导致登录失败。

## 控制台静态文件不可用

控制台入口为 `/console/`，不是根路径 `/`。直接运行 Go 二进制并收到 503 `console files unavailable` 时，检查是否已构建前端，以及运行工作目录是否包含 `web/dist/index.html`：

```bash
pnpm --dir web build
go run ./cmd/server --config config/config.local.yaml
```

静态文件放在其他目录时设置 `SERVER_CONSOLE_DIR`。Docker 应用镜像已包含构建结果，无需另外挂载前端文件；自定义挂载不要覆盖 `/app/web/dist`。

如果页面能打开，但刷新 `/console/styles/avatar` 失败，确认外层代理将整个 `/console/` 路径原样转给 Go，而不是去掉此前缀。JS / CSS 应从 `/console/assets/` 加载；使用了旧页面、旧镜像或缓存规则时，先确认部署版本和资源地址。资源不存在应返回 404，不应返回图片或入口 HTML。

## `/ready` 正常，但图片仍不可用

`/ready` 检查数据库，`/health` 检查进程存活，均不保证 imagor 或业务源站可用。检查控制台中的 imagor 连接状态，并查看 app / imagor 日志。

## 图片返回 404

直接在浏览器打开失败的图片链接，可查看包含错误原因和建议的中文提示页。服务根地址 `/` 是 HTTP 200 的项目介绍与使用说明页，使用方法和示例集中在首页，异常页不重复展示。公开介绍页与错误提示页均不展示后台入口；首页示例样式需要先发布。

按顺序确认：

1. 样式已发布且未暂停。仅保存草稿不会开放公开图片入口。
2. 路径访问时已为样式选择启用的源站，且选择源站后重新发布。
3. 原图路径相对于源站目录，原图实际存在。
4. 图片地址是否使用了正确入口：根路径 `/...`，控制台的 `/console/` 不加入图片 URL。

仅使用 fetch 的样式可以没有源站，此时路径入口返回 404。没有配置默认原图目录时，不带 `style` 的请求也返回 404。

## fetch 返回 400 或 403

fetch 只接受完整 HTTP(S) 原图地址，使用 `URLSearchParams` 编码一次：

```js
const query = new URLSearchParams({
  url: "https://assets.example.com/images/a.jpg",
});
const url = `https://img.example.com/fetch/avatar?${query}`;
```

`/fetch/avatar?url=/uploads/a.jpg` 不受支持。不要加 `w`、`h` 等额外参数。

403 通常表示来源不在白名单、跳转到未经允许的目录、目标属于默认阻止的私网，或样式中的 `expire` 时间已到。白名单按协议、域名、端口和目录边界匹配；`https://assets.example.com/images/` 不包含 HTTP、另一端口或 `/images-other/`。

仅在需要访问可信内网原图时设置 `GATEWAY_ALLOW_PRIVATE_SOURCES=true`，然后执行 `up`。该设置不会自动添加来源白名单。

## 预览提示路径和完整 URL 只能选择一个

先选择正确的「图片地址类型」，再输入对应内容。路径模式填写 `uploads/a.jpg` 或 `/uploads/a.jpg`；完整 URL 模式填写 `https://...`。API 调用中只发送 `image_path` 或 `source_url` 其中一个。

## 图片返回 502 / 504

检查以下实际链路：

```text
app → imagor → app 内部签名回源接口 → 原图源站
```

- `IMAGOR_URL` 必须能从 app 访问。
- 默认签名模式（`GATEWAY_IMAGOR_UNSAFE=false`）下，imagor 和 app 的 `IMAGOR_SECRET` 一致，imagor 使用 `IMAGOR_SIGNER_TYPE=sha256`。
- 复用已有 `IMAGOR_UNSAFE=true` 服务时，确认 `IMAGOR_URL` 指向它并在应用设置 `GATEWAY_IMAGOR_UNSAFE=true`（YAML 为 `gateway.imagor_unsafe: true`）。无需修改已有处理器的密钥或 sha256 设置；app 的 `IMAGOR_SECRET` 仍必填，用于签名 `/_source/`。
- `GATEWAY_SOURCE_BASE_URL` 必须能从 imagor 访问，不应指向屏蔽 `/_source/` 的公开图片入口。
- imagor 的 `HTTP_LOADER_ALLOWED_SOURCES` 包含内部回源主机和端口。
- 原图服务可访问，响应内容类型正确，单张原图不超过 32 MiB。

默认完整部署已经设置内部地址。自定义网络部署时，容器内的 `localhost` 指向该容器自身；连接已有处理器时，`GATEWAY_SOURCE_BASE_URL` 必须从该处理器可达，不能继续使用仅默认 Compose 网络内有效的 `http://app:8080` 或 `http://gateway:8080`。504 也可能来自业务源站响应慢或处理超时。

Compose 会显式透传 `GATEWAY_IMAGOR_UNSAFE`、`IMAGOR_URL` 和 `GATEWAY_SOURCE_BASE_URL`；Go 命令则不会自动加载 `.env`。已有处理器部署只启动 `app` / `gateway`，并添加 `--no-deps` 跳过默认 imagor 依赖，可复制命令见 [仅部署应用](deployment.md#已有-imagor-时仅部署应用容器) 和 [独立网关](gateway.md#复用已有-unsafe-imagor)。

## 某种格式、水印或检测不生效

参数可保存不代表镜像已提供对应编码器、中文字体或检测插件。确认 imagor 镜像版本、libvips 能力和所需字体 / 插件，先使用 JPEG / PNG 和简单缩放验证链路，再逐项加处理步骤。

`blurhash`、`thumbhash`、`avgcolor` 需要「元数据 JSON」输出。SVG 透传要求保留原尺寸，宽、高、质量均为 0，并且不组合普通图像滤镜。详见 [处理参数](processing.md)。

## 发布后仍看到旧图片

先确认修改已发布，不只是保存草稿。公开 URL 保持不变，但内部处理版本会变化。

路径图片要求浏览器 / CDN 遵循 `no-cache, must-revalidate`，缓存键包含 `style`。若 CDN 强制长期缓存或忽略 query，需调整规则并刷新旧缓存。`max_age` 滤镜不会覆盖外层稳定链接的重新校验策略。

原图内容被同路径覆盖与样式发布是不同情况：原图自己的缓存仍需按 imagor / 原图源站策略刷新，必要时使用带内容版本的文件名。

## 保存时提示冲突

其他页面或管理员更新了 catalog。刷新后确认最新内容再保存；API 客户端重新读取 `revision`，不要直接覆盖。历史恢复时还可能因引用的源站目录改变而冲突，需要先确认回源设置。

## 重建后数据好像消失

默认数据卷为 `imagor-style-console_app-data`。不同 Compose 项目名或不同 Docker 引擎会使用不同的卷；本机开发 SQLite 和部署卷也不是同一份数据。

先检查当前部署的项目名和数据卷，确认是否连接了原实例。`down` 保留卷，删除数据卷会丢失数据。恢复说明见 [备份与恢复](deployment.md#启停更新和备份)。

## 提交问题前

记录运行版本、imagor 镜像、复现步骤和必要日志，移除密码、令牌、密钥及原图签名参数。贡献要求见 [CONTRIBUTING.md](../CONTRIBUTING.md)。
