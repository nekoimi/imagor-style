# 本地开发

[文档首页](README.md) · [贡献指南](../CONTRIBUTING.md) · [配置参考](configuration.md)

## 环境

| 工具    | 版本                                         |
| ------- | -------------------------------------------- |
| Go      | 1.26.0，见 `go.mod`                          |
| Node.js | 22.22.2，见根目录 `.node-version`            |
| pnpm    | 10.30.3，见 `web/package.json`               |
| Docker  | 运行 imagor、PostgreSQL 或完整部署测试时需要 |

安装依赖：

```bash
fnm use
go mod download
pnpm --dir web install --frozen-lockfile
```

未安装对应 Node 版本时先运行 `fnm install`。项目不要求 Redis、对象存储或消息队列。

## SQLite 开发环境

复制配置一次，已有文件时不要覆盖：

```bash
cp config/config.local.example.yaml config/config.local.yaml
```

PowerShell 使用 `Copy-Item config/config.local.example.yaml config/config.local.yaml`。将 `jwt.secret` 与 `gateway.imagor_secret` 分别替换为两个随机密钥；Linux / macOS 可用 `openssl rand -hex 32` 生成，或通过进程环境变量 `JWT_SECRET`、`IMAGOR_SECRET` 提供。

启动后端：

```bash
go run ./cmd/server --config config/config.local.yaml
```

另一个终端从项目根目录启动前端：

```bash
fnm use
pnpm --dir web dev
```

打开 <http://127.0.0.1:5173/console/>，使用后端首次启动输出的账号密码登录。SQLite 自动建表，数据保存在 `data/imagor-style.db`；本地配置与数据不会提交到 Git。

Vite 将 `/v1`、`/health`、`/ready` 和 `/swagger` 转发到本机 8080。Swagger 地址为 <http://127.0.0.1:8080/swagger/index.html>。

## 连接 imagor

保存和发布管理配置不要求 imagor 正在运行；图片转换、图片预览及元数据需要它。

默认签名模式（`gateway.imagor_unsafe: false`）的 Docker Desktop 示例，`IMAGOR_SECRET` 必须与本地配置一致，处理器使用 sha256：

```bash
docker run --rm --name imagor-style-dev-imagor \
  -p 127.0.0.1:8000:8000 \
  -e IMAGOR_SECRET=your-local-imagor-secret \
  -e IMAGOR_SIGNER_TYPE=sha256 \
  -e HTTP_LOADER_ALLOWED_SOURCES=host.docker.internal:8080 \
  shumc/imagor:1.10.6
```

上述多行使用 Bash 续行符，PowerShell 可改成单行运行。

imagor 通过 `http://host.docker.internal:8080` 回连本地网关。本地配置默认绑定 `127.0.0.1`；若 Docker 无法回连，将 `server.host` 调整为 `0.0.0.0` 并检查防火墙。Linux Docker 还需 `--add-host=host.docker.internal:host-gateway`。同机直接运行 imagor 时，可将 `source_base_url` 改成 `http://127.0.0.1:8080`。

已有 `IMAGOR_UNSAFE=true` 处理器时，无需再启动上面的容器。将本地 `gateway.imagor_url`（或 `IMAGOR_URL`）指向该服务，并设 `gateway.imagor_unsafe: true`（或 `GATEWAY_IMAGOR_UNSAFE=true`）。无需改动已有处理器的密钥或 sha256 设置；应用仍必须设置 `IMAGOR_SECRET` / `gateway.imagor_secret` 用于签名 `/_source/`。`GATEWAY_SOURCE_BASE_URL` / `source_base_url` 必须是该处理器实际能访问并允许回源的应用地址。

Go 命令不自动加载 `.env`；通过进程环境变量或本地 YAML 提供上述设置。使用 Compose 复用已有处理器时，只启动应用且加 `--no-deps`，可复制命令见 [仅部署应用](deployment.md#已有-imagor-时仅部署应用容器) 或 [独立 gateway](gateway.md#复用已有-unsafe-imagor)。

不想处理跨宿主机网络时，使用 [完整 Compose 部署](deployment.md)，默认启动的应用与 imagor 两个服务通过内部网络通信。

## PostgreSQL

默认开发数据库启动与迁移：

```bash
docker compose up -d postgres
go run ./cmd/migrate --config config/config.dev.yaml up
go run ./cmd/server --config config/config.dev.yaml
```

`config.dev.yaml` 的图片网关默认关闭。若需管理发布与图片代理，请在自己的配置中启用 `gateway`，设置 imagor 地址、应用签名密钥和内部回源地址；默认签名模式需与处理器共用密钥，已有 unsafe 服务则按上节启用 `imagor_unsafe`。

SQLite 使用 `database.auto_migrate: true` 初始化结构；`cmd/migrate` 用于 PostgreSQL。容器入口的 `AUTO_MIGRATE=true` 也是运行 PostgreSQL 迁移，不用于 SQLite 部署。

## 构建

不需要前端热更新时，可以直接测试与容器相同的 Go 静态托管方式：

```bash
pnpm --dir web build
go run ./cmd/server --config config/config.local.yaml
```

打开 <http://127.0.0.1:8080/console/>。不需要启动 Vite，图片 URL 直接使用 8080 的根路径。修改前端后重新构建，浏览器刷新即可加载新的资源。

```bash
go build -o bin/server ./cmd/server
go build -o bin/gateway ./cmd/gateway
go build -o bin/migrate ./cmd/migrate
go build -o bin/tool ./cmd/tool
go build -o bin/version ./cmd/version
pnpm --dir web build
```

前端产物在 `web/dist/`。有 Make 时可使用 `make build`。Docker 只构建 `app` 最终目标，将 `web/dist/` 一起复制到镜像，由 Go 在 `/console/` 提供。只运行 Go 二进制时需保留 `web/dist/`，或通过 `SERVER_CONSOLE_DIR` 指定构建目录。

`server.console_dir` 的相对路径以进程工作目录为基准，HTTP 路径固定为 `/console/`。静态目录缺少 `index.html` 时控制台返回 503，API 和图片网关仍可按各自配置工作。浏览器静态资源缺失返回 404，不会误用 SPA 入口或回退到原图源站。

## 测试

后端：

```bash
go test -timeout 5m ./...
go test -race -timeout 5m ./...
go vet ./...
go build ./...
```

竞态检查需要平台支持以及可用的 C 编译工具链。

前端：

```bash
pnpm --dir web test:browser:install
pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web knip
pnpm --dir web test
pnpm --dir web test:e2e
pnpm --dir web test:e2e:console
pnpm --dir web build
```

`test:e2e` 自动构建真实 Go API，使用临时 SQLite、模拟 imagor 和模拟原图服务，通过 Playwright 检查登录、Tab、草稿、发布、历史恢复、启停、持久化和移动布局。测试不会写入开发数据库，也不验证真实编解码器。`test:e2e:console` 先构建前端，再直接通过 Go 的 `/console/` 运行相同浏览器流程，验证不依赖 Vite 的部署场景。

公开首页与异常页由 Go 嵌入的 `internal/gateway/home.html`、`error.html` 提供，修改后需要重新构建或重启 Go 服务；不依赖前端 `web/dist`。网关单元测试覆盖首页状态、错误格式协商、HEAD、上游错误正文隔离，以及公开响应不含后台入口和异常页不含使用示例。

PostgreSQL 集成测试默认连接独立的 `imagor_style_test` 数据库，会重建其迁移与表：

```bash
go test -tags=integration -timeout 2m ./integration
```

请预先创建这个专用测试库，不要连接业务数据库。完整部署测试脚本可在隔离环境中手动启动真实 imagor 后运行，见 [部署指南](deployment.md#验证与限制)。GitHub Actions 仅保留 [手动发布镜像](publishing.md)，发布前自行执行需要的测试。

## 生成文件

更新 Swagger：

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/server/main.go -o docs
```

`docs/docs.go`、`docs/swagger.json` 和 `docs/swagger.yaml` 由此生成。前端 `web/src/routeTree.gen.ts` 由 Vite 路由插件生成，不手动编辑。

## 目录

```text
cmd/          server、gateway、migrate、tool、version 入口
internal/     网关、管理、账号、配置和基础组件
shared/       前后端共享的滤镜目录
web/          React 控制台
config/       开发、生产、完整部署和独立网关配置
deploy/       GHCR 镜像覆盖及隔离部署测试配置
scripts/      部署与运维脚本
migrations/   PostgreSQL 数据库迁移
integration/  PostgreSQL 集成测试
docs/         使用说明与生成的 API 文档
```
