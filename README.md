# imagor-style

**通过网页管理图片处理样式，用稳定的 URL 提供图片转换服务。**

imagor-style 为 [imagor](https://github.com/cshum/imagor) 提供管理控制台和图片代理网关。你可以在后台配置头像、缩略图、水印等样式，预览后发布；业务只需引用样式名称，更新处理规则无需修改图片链接。

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26.0-00ADD8?logo=go&logoColor=white)](go.mod)
[![React](https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white)](web/package.json)

[快速开始](#快速开始) · [使用文档](docs/README.md) · [部署指南](docs/deployment.md) · [处理参数](docs/processing.md) · [参与贡献](CONTRIBUTING.md)

## 功能

- **网页控制台**：管理源站、图片样式、可选分组和全局远程来源白名单。
- **可视化编辑**：8 类参数 Tab、48 种滤镜，支持步骤排序、文字水印和嵌套图片合成。
- **发布管理**：草稿预览、发布历史、历史恢复和样式启停；草稿修改不影响已发布版本。
- **稳定图片链接**：图片路径通过 `?style=` 选择样式，已有完整图片地址通过 `/fetch/` 访问；公开 URL 不包含发布版本。
- **受控回源**：HTTP(S) 源站、远程来源白名单、内部签名回源、跳转检查和默认私网阻断。
- **持久化**：单机默认 SQLite，可使用 PostgreSQL；首次启动自动生成管理员和随机密码。
- **单应用镜像**：控制台与后端一起打包，由 Go 在 `/console/` 提供静态文件；无需额外前端容器。
- **容器部署**：配套启动 imagor，提供 Bash / PowerShell 启停、更新和备份脚本，也可连接已有 imagor。

图片转换由 imagor 执行。本项目负责配置、发布和代理，不托管上传文件；原图继续保存在已有 OSS、CDN 或 HTTP 服务中。可用编码格式、字体和检测插件取决于部署的 imagor 镜像。

## 快速开始

准备好 Docker Engine 或 Docker Desktop，以及支持 `--wait` 的 Docker Compose v2。在源码目录执行：

```bash
git clone https://github.com/nekoimi/imagor-style.git
cd imagor-style

bash scripts/deploy.sh up
bash scripts/deploy.sh credentials
```

Windows 使用 PowerShell：

```powershell
./scripts/deploy.ps1 up
./scripts/deploy.ps1 credentials
```

首次构建需要联网下载镜像和依赖，无需在宿主机安装 Go 或 Node.js。

| 入口       | 默认地址                         |
| ---------- | -------------------------------- |
| 管理控制台 | `http://localhost:8080/console/` |
| 图片入口   | `http://localhost:8080/`         |

根地址 `/` 展示公开的项目简介和使用方法。图片请求失败时显示精简的中文原因、处理建议及错误标识；首页和异常页均不展示后台入口。

远程部署时将 `localhost` 换成服务器地址。使用 `admin` 和 `credentials` 输出的初始密码登录。已有账号不会在重启时被重置。

首次执行会生成 `.env.deploy`，用于保存随机密钥和部署设置。端口已被占用时，先运行 `init`，在该文件中调整 `CONSOLE_PORT`，再执行 `up`。数据库保存在 Docker 持久卷中。控制台静态文件、API 和网关打包在同一镜像中，由 Go 服务直接提供；完整部署另带一个 imagor 处理器容器。

域名、HTTPS、更新、备份和恢复见 [部署指南](docs/deployment.md)。

### 使用 GHCR 发布镜像

Linux 服务器可直接使用独立的 [`docker-compose.linux.yml`](docker-compose.linux.yml)，只需复制这份配置并生成 `.env.deploy`，不需要上传源码。初始化、启动、更新和备份命令见 [Linux Compose 部署](docs/deployment.md#linux-服务器直接使用-compose发布镜像)。

已有发布镜像时，也可在完整项目目录初始化设置后拉取并启动：

```bash
bash scripts/deploy.sh init
docker compose --env-file .env.deploy -f docker-compose.deploy.yml -f deploy/compose.ghcr.yml pull app imagor
docker compose --env-file .env.deploy -f docker-compose.deploy.yml -f deploy/compose.ghcr.yml up --no-build -d --remove-orphans --wait --wait-timeout 180
```

Windows 将初始化命令换成 `./scripts/deploy.ps1 init`，其余 Docker 命令相同。应用镜像为 `ghcr.io/nekoimi/imagor-style:latest`，同时包含控制台、API 和网关；不需要额外的 `-console` 镜像。固定版本及私有包拉取见 [镜像发布与部署](docs/publishing.md)。

## 使用示例

1. 在「源站设置」添加源站，例如 `https://assets.example.com/media/`，源站标识填写 `assets`。
2. 在「图片样式」创建 `avatar`，在可选设置中选择 `assets`，设置为 100 × 100 裁剪填充，输出 WebP。
3. 保存草稿，使用 `uploads/a.jpg` 预览，然后发布。
4. 使用图片地址：

```text
http://localhost:8080/uploads/a.jpg?style=avatar
```

这会读取 `https://assets.example.com/media/uploads/a.jpg` 并应用 `avatar`。控制台位于 `/console/`，图片直接使用根路径。

已有完整原图 URL 时，在「网关设置」将其目录加入远程来源白名单，再构造 fetch 地址：

```js
const originalUrl = "https://assets.example.com/media/uploads/a.jpg";
const query = new URLSearchParams({ url: originalUrl });
const imageUrl = `http://localhost:8080/fetch/avatar?${query}`;
```

同一原图可配合不同样式用于头像、列表缩略图等场景，无需重新上传。发布新的 `avatar` 版本后，以上链接保持不变。CDN 应遵循网关缓存响应，并将 `style` 纳入缓存键。

## 文档

| 文档                                | 内容                                      |
| ----------------------------------- | ----------------------------------------- |
| [控制台使用](docs/management.md)    | 源站、样式编辑、预览、发布和历史恢复      |
| [部署与运维](docs/deployment.md)    | 完整容器部署、域名、更新、持久化与备份    |
| [图片 URL 与网关](docs/gateway.md)  | 路径和 fetch、编码、缓存、独立 YAML 模式  |
| [图片处理参数](docs/processing.md)  | 基础几何参数、48 种滤镜、合成和 JSON 输出 |
| [配置参考](docs/configuration.md)   | 配置文件、环境变量和运行模式              |
| [管理 API](docs/api.md)             | 登录、修订号、管理接口和请求示例          |
| [本地开发](docs/development.md)     | 工具版本、SQLite / PostgreSQL、构建与测试 |
| [常见问题](docs/troubleshooting.md) | 登录、回源、预览、缓存和部署排查          |

## 工作方式

管理控制台将草稿和发布记录保存到数据库。发布时固定处理参数与源站目录，图片请求自动使用最新发布版本：

```text
浏览器 → Go 网关 → imagor → Go 签名回源接口 → 原图源站
```

完整部署使用 `docker-compose.deploy.yml`。也可通过 `cmd/gateway` 使用无需数据库的 [独立 YAML 网关](docs/gateway.md#独立-yaml-网关)，该模式不包含在线控制台。

| 部署方式     | 运行内容                                                         |
| ------------ | ---------------------------------------------------------------- |
| 默认 Compose | `app`（控制台 + API + 网关 + SQLite）与 `imagor`，共两个常驻容器 |
| 已有 imagor  | 只部署一个 `imagor-style` 应用容器，连接现有图片处理器           |

控制台、API、图片共用一个应用端口，分别使用 `/console/`、`/v1/` 和图片根路径。

## 开发与贡献

GitHub Actions 仅提供一个手动的 [Docker 镜像发布工作流](docs/publishing.md)，自动生成版本标签并更新 GHCR 的 `latest`，一份镜像包含后端和 `/console/` 控制台，无需填写 tag。

开发需要 Go 1.26.0、Node.js 22.22.2、pnpm 10.30.3。项目使用 React、TypeScript、Vite 和 shadcn/ui 构建前端。

欢迎提交问题、文档改进和 Pull Request。开始前请阅读 [贡献指南](CONTRIBUTING.md) 和 [开发文档](docs/development.md)。

## 致谢与许可证

- [imagor](https://github.com/cshum/imagor)：图片处理引擎。
- [shadcn-admin](https://github.com/satnaing/shadcn-admin)：管理前端基础。
- Go 项目模板：保留其 [版权声明](licenses/go-project-template.LICENSE)。

本项目使用 [MIT License](LICENSE)，前端上游版权声明见 [web/LICENSE](web/LICENSE)。各依赖的许可证以各自项目为准。
