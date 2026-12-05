# 部署与控制台管理

[文档首页](README.md) · [控制台使用](management.md) · [配置参考](configuration.md) · [镜像发布](publishing.md) · [常见问题](troubleshooting.md)

imagor-style 只需一个应用容器：Go 服务同时提供 `/console/` 静态控制台、`/v1` 管理 API 和根路径图片网关。无需单独部署前端或 Nginx。

图片转换由独立的 imagor 执行。默认 Compose 启动 `app` 与 `imagor` 两个容器；如果已有 imagor 服务，可只部署一个 imagor-style 容器并连接它。

## 首次部署

安装 Docker Engine / Docker Desktop 与支持 `up --wait`、`start --wait` 的近期 Compose。宿主机不需要 Go、Node.js 或 PostgreSQL。

```bash
git clone https://github.com/nekoimi/imagor-style.git
cd imagor-style
bash scripts/deploy.sh up
bash scripts/deploy.sh credentials
```

Windows PowerShell：

```powershell
./scripts/deploy.ps1 up
./scripts/deploy.ps1 credentials
```

首次构建需要联网下载镜像与依赖。启动命令会等待健康检查，失败时返回非零退出码。Docker 未安装或未启动时，可先用 `docker info` 排查。

| 地址                                                | 用途                                           |
| --------------------------------------------------- | ---------------------------------------------- |
| `http://服务器IP:8080/console/`                     | 网页管理控制台                                 |
| `http://服务器IP:8080/console/styles/new`           | 创建样式，可直接访问或刷新                     |
| `http://服务器IP:8080/a.jpg?style=avatar`           | 相对源站目录的图片入口                         |
| `http://服务器IP:8080/fetch/avatar?url=完整原图URL` | 完整原图 URL 入口，参数用 URLSearchParams 编码 |
| `http://服务器IP:8080/ready`                        | 数据库就绪检查                                 |

`/console` 自动跳转到 `/console/`。前端资源也位于该子路径下，缺失资源返回 404，前端页面路由回退到入口 HTML。`/console/` 为保留路径，不用作源站图片路径；图片根路径没有 `/images` 前缀。

首次初始化数据库时创建 `admin`，随机密码仅写入那次 app 启动日志。`credentials` 读取当前容器的日志，不会重置密码；日志轮转或容器重建后，需使用之前保存的密码。账号和样式在重启、重建和更新时保留。

登录后，在「源站设置」添加原图目录，在「图片样式」选择源站并保存、预览、发布。完整 URL、水印和图片合成的远程来源在「网关设置」配置白名单。

## 修改端口、域名和运行设置

首次执行 `up` 自动创建 `.env.deploy` 并生成两套随机密钥，不覆盖已有文件，也不修改开发用 `config.local.yaml` 或 `data/`。需要先调整设置时：

```bash
bash scripts/deploy.sh init
# 编辑 .env.deploy
bash scripts/deploy.sh up
```

Windows 将命令前缀换成 `./scripts/deploy.ps1`。

| 变量                            | 默认值 / 含义                                                                          |
| ------------------------------- | -------------------------------------------------------------------------------------- |
| `CONSOLE_PORT`                  | `8080`，控制台、API 和图片网关共用的宿主端口                                           |
| `BIND_ADDRESS`                  | `0.0.0.0`；仅允许宿主机上的外层代理访问时设为 `127.0.0.1`                              |
| `GATEWAY_PUBLIC_URL`            | 留空时复制的图片链接使用当前页面同域根地址；独立图片域名可填 `https://img.example.com` |
| `JWT_SECRET`                    | 自动生成，重启保留                                                                     |
| `IMAGOR_SECRET`                 | 自动生成，网关与 imagor 共用                                                           |
| `IMAGOR_IMAGE`                  | `shumc/imagor:1.10.6`；可换成带自定义字体或插件的镜像                                  |
| `GATEWAY_ALLOW_PRIVATE_SOURCES` | `false`；确需可信内网原图时才设 `true`，来源目录与签名检查仍执行                       |

端口冲突时修改 `CONSOLE_PORT`，不再需要单独的图片端口。更改设置后执行 `up`。脚本保留原 Compose 项目名 `imagor-style-console`，沿用已有数据卷；`up --remove-orphans` 会清理旧版独立前端容器，保留数据库。旧设置中的 `IMAGE_PORT` 不再使用。

部署脚本明确读取 `.env.deploy`，也支持 `DEPLOY_ENV_FILE` 指向另一份配置，相对路径以项目根目录为基准。宿主机同名环境变量仍遵循 Compose 优先级，避免残留开发变量覆盖部署设置。

直接 Compose 等效命令：

```bash
docker compose --env-file .env.deploy -f docker-compose.deploy.yml up --build -d --remove-orphans --wait --wait-timeout 180
```

使用 GHCR 已发布镜像而不从源码构建，见 [镜像部署](publishing.md#部署已发布镜像)。

## 从拆分容器升级

如果之前已经部署独立的 `console` 容器和 8081 图片端口，按以下顺序升级：

1. 在原部署目录执行 `backup`，保留 `.env.deploy`、数据库备份和当前账号密码。
2. 更新源码或准备新发布的应用镜像，继续使用原 Compose 项目名和数据卷。
3. 源码部署执行 `up`；GHCR 部署按 [镜像部署](publishing.md#部署已发布镜像) 执行 pull 和 `up --no-build --remove-orphans`。
4. 将外层代理目标统一改到应用端口（默认 8080），打开 `/console/` 并确认账号、源站和发布记录。

`--remove-orphans` 清理旧前端容器，保留 `imagor-style-console_app-data`；不要删除数据卷或重新生成密钥。旧 `IMAGE_PORT` 不再参与端口映射，旧 `-console` 镜像不再需要更新。

内部合并不会重写业务已经保存的 URL。旧地址若包含 8081 端口或 `/images/` 代理前缀，需要通过外层代理维持原公开地址，或在业务中改成当前的图片根路径。更新样式的发布版本仍不需要改变其公开样式名称。

## 已有 imagor 时仅部署应用容器

应用镜像已经包含控制台和后端。使用 Docker 部署时，先通过可信运维环境提供 `JWT_SECRET`、`IMAGOR_SECRET`、`IMAGOR_URL` 和 `GATEWAY_SOURCE_BASE_URL`，然后运行：

```bash
docker run -d --name imagor-style --restart unless-stopped \
  -p 8080:8080 \
  -v imagor-style-data:/app/data \
  -e JWT_SECRET -e IMAGOR_SECRET \
  -e IMAGOR_URL -e GATEWAY_SOURCE_BASE_URL \
  ghcr.io/nekoimi/imagor-style:latest
```

`IMAGOR_URL` 是应用能访问的 imagor 地址；`GATEWAY_SOURCE_BASE_URL` 是 imagor 能回连的应用地址，必须能访问 `/_source/`，不能指向屏蔽它的外层图片代理。imagor 配置相同密钥、`IMAGOR_SIGNER_TYPE=sha256`，并允许 HTTP loader 访问该应用主机和端口。

上例不启动 imagor，适用于已有可用处理器。镜像默认启动 SQLite 部署配置，控制台地址为 `http://服务器IP:8080/console/`，初始密码在 `docker logs imagor-style` 中查看。

## HTTPS 和域名

域名可通过外层 Nginx、Caddy、Traefik 或服务器面板代理到同一应用端口。单域名即可：

```caddyfile
images.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

控制台位于 `https://images.example.com/console/`，图片位于 `https://images.example.com/a.jpg?style=avatar`。Caddy 运行在宿主机时可使用该地址，并在域名解析、80 / 443 端口可用时自动管理 HTTPS。

如果管理与图片使用不同域名，可将两者代理到同一端口，并设置 `GATEWAY_PUBLIC_URL=https://img.example.com`。需要限制图片域名仅供图片访问时，在外层代理单独限制 `/console/`、`/v1/`、`/swagger/` 和 `/_source/`；同一个 Go 端口本身同时提供这些路由。内部 imagor 通过 Compose 服务地址回连，不依赖公开图片域名。

外层代理保留路径与 query，读取超时至少 60 秒。控制台 HTML 与 API 不设置强制长期缓存；图片应遵循网关的重新校验响应，并将 `style` 纳入 CDN 缓存键。

## 启停、更新和备份

```bash
bash scripts/deploy.sh status       # 服务状态
bash scripts/deploy.sh logs         # 跟随服务日志
bash scripts/deploy.sh check        # 校验 Compose，不打印密钥
bash scripts/deploy.sh backup       # 备份 SQLite 和部署设置
bash scripts/deploy.sh stop         # 停止服务
bash scripts/deploy.sh up           # 启动或重新构建
bash scripts/deploy.sh down         # 删除容器，保留数据卷
```

Windows 使用 `./scripts/deploy.ps1`。源码更新到需要的版本后执行 `update`，脚本先备份，再拉取指定的 imagor 镜像并构建应用。不会自动 git pull 或轮换密钥。GHCR 部署使用 [发布文档](publishing.md) 的 pull 和 up 命令。

SQLite 使用命名卷 `imagor-style-console_app-data`。备份会先拉取工具镜像，再短暂停止 app、打包数据库目录并重新启动原本运行的 app。备份失败返回非零退出码。

备份保存于项目 `backups/`：

- `catalog-时间戳.tar.gz`：数据库与伴随文件。
- `settings-时间戳.env`：对应的部署设置，包含密钥。

将这两个文件作为一组保存到服务器之外。它们被 Git 和 Docker 构建上下文忽略；Linux 脚本以仅当前用户可读写的权限创建，Windows 由目录 ACL 管理。

恢复时先停止 app、备份目标现状，再将归档恢复到同一卷，保留 app 用户的属主，并使用对应的 settings 文件启动。不要在 app 写入时覆盖数据库。更改 Compose 项目名会使用另一套数据卷。本地开发数据库不会自动导入部署卷。

## 验证与限制

`pnpm --dir web test:e2e:console` 构建静态文件，再通过真实 Go 服务的 `/console/` 执行登录、编辑、预览、发布和重启流程；图片处理器使用模拟服务。

`deploy/compose.smoke.yml` 和 `scripts/smoke-deploy.mjs` 另提供真实 imagor 的隔离部署测试，检查静态文件、鉴权、根路径 / fetch 图片、JSON 预览和持久化。测试会创建业务配置并允许私网测试来源，不应在生产实例运行。发布工作流不自动执行这些测试。

SQLite 适用于单机。多实例需改用 PostgreSQL 并执行迁移。编码器、中文字体与检测插件由 imagor 镜像提供。

`docker-compose.yml` 保留用于本地 PostgreSQL 开发，`docker-compose.gateway.yml` 为不带控制台的独立 YAML 网关。
