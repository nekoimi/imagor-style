# 配置参考

[文档首页](README.md) · [部署指南](deployment.md) · [本地开发](development.md)

## 选择配置文件

| 文件                               | 用途                                                                    |
| ---------------------------------- | ----------------------------------------------------------------------- |
| `config/config.deploy.yaml`        | 完整容器部署，启用网关和 SQLite 自动建表                                |
| `config/config.local.example.yaml` | 复制为 `config.local.yaml` 后用于本地 SQLite 开发                       |
| `config/config.dev.yaml`           | PostgreSQL 开发，图片网关默认关闭                                       |
| `config/config.prod.yaml`          | PostgreSQL 生产基础配置，图片网关默认关闭，需补齐实际环境变量与网关配置 |
| `config/config.gateway.yaml`       | 无数据库的独立 YAML 网关                                                |

Go 程序通过 `--config` 选择 YAML，并读取进程环境变量覆盖配置；不会自动读取 `.env` 或进行 shell `${...}` 文本展开。生产示例中的占位字段需由相应环境变量覆盖。

完整部署脚本使用 `.env.deploy`，Compose 仅将文件中在服务 `environment` 声明的变量传给容器。`.env.deploy` 变量含义及端口设置见 [部署指南](deployment.md#修改端口域名和运行设置)。

## 图片网关

| YAML 字段（`gateway` 下） | 环境变量                        | 含义                                                           |
| ------------------------- | ------------------------------- | -------------------------------------------------------------- |
| `enabled`                 | `GATEWAY_ENABLED`               | 是否启用图片网关                                               |
| `imagor_url`              | `IMAGOR_URL`                    | Go 访问 imagor 的地址                                          |
| `imagor_secret`           | `IMAGOR_SECRET`                 | 必填，签名内部 `/_source/`；默认签名模式下也与 imagor 共用       |
| `imagor_unsafe`           | `GATEWAY_IMAGOR_UNSAFE`         | 布尔值，默认 `false`；为 `true` 时向已有 unsafe imagor 发送 `/unsafe/` 请求 |
| `source_base_url`         | `GATEWAY_SOURCE_BASE_URL`       | imagor 回连 Go 内部签名回源接口的地址                          |
| `public_url`              | `GATEWAY_PUBLIC_URL`            | 控制台复制图片链接时使用的公开根地址；留空使用控制台同域根路径 |
| `request_timeout`         | `GATEWAY_REQUEST_TIMEOUT`       | 回源 / 处理请求超时，默认 `30s`，最大 `2m`                     |
| `allow_private_sources`   | `GATEWAY_ALLOW_PRIVATE_SOURCES` | 是否允许私网原图来源，默认 `false`                             |
| `default_source_url`      | `GATEWAY_DEFAULT_SOURCE_URL`    | 初始默认原图目录；独立模式用于无 style 的原图访问              |

这些地址含义不同。完整 Compose 中通常为：

```text
imagor_url      = http://imagor:8000
source_base_url = http://app:8080
public_url      = https://img.example.com
```

默认签名模式（`imagor_unsafe: false`）下，imagor 设置相同 `IMAGOR_SECRET` 和 `IMAGOR_SIGNER_TYPE=sha256`。

复用已有 `IMAGOR_UNSAFE=true` 处理器时，将 `IMAGOR_URL` 指向该服务，并设置 `gateway.imagor_unsafe: true` 或 `GATEWAY_IMAGOR_UNSAFE=true`。已有处理器的密钥和 sha256 设置均无需修改；该开关只改变应用发往处理器的 URL 签名方式，不配置或新建处理器。应用的 `IMAGOR_SECRET` 仍必填，用于签名 `/_source/` 回源地址，可以独立于该处理器的密钥。

新开关默认关闭，未配置时继续生成原有 HMAC-SHA256 签名请求，不影响现有签名部署。开启后仅将处理器请求前缀替换为 `/unsafe/`，处理参数、URL 编码、过滤器、嵌套图片和 imagor 基础路径沿用同一套逻辑。控制台鉴权、源站限制、远程来源白名单和 `/_source/` 验签继续生效。

Imagor 的 `IMAGOR_UNSAFE=true` 只允许 `/unsafe/` 请求免签，普通签名路径仍会校验签名；因此只在处理器开启 unsafe、而应用未开启此开关时，仍可能因密钥或签名算法不匹配而失败。

两种模式下，`GATEWAY_SOURCE_BASE_URL` 都必须能从 imagor 访问并保留 `/_source/` 路径，HTTP loader 也必须允许访问该主机和端口。Compose 显式透传 `IMAGOR_URL`、`GATEWAY_SOURCE_BASE_URL` 和 `GATEWAY_IMAGOR_UNSAFE`；只启动 app 或 gateway 的命令见 [已有 imagor 部署](deployment.md#已有-imagor-时仅部署应用容器) 和 [独立网关](gateway.md#复用已有-unsafe-imagor)。

在线管理模式下，源站、白名单和样式由数据库管理；`gateway.styles`、`fetch_allowed_sources` 和 `default_source_url` 仅在首次创建 catalog 时导入。之后修改 YAML 不会覆盖在线配置。运行地址、签名密钥和超时仍由启动配置管理。

网关设置页只提供远程来源白名单。样式通常显式选择源站；底层 catalog / API 仍支持 `default_source`，已有默认值会在空源站样式发布时使用。保存页面白名单会保留该值。

## 数据库

| YAML 字段（`database` 下） | 环境变量                              | 含义                                                 |
| -------------------------- | ------------------------------------- | ---------------------------------------------------- |
| `driver`                   | `DATABASE_DRIVER`                     | `sqlite` 或 `postgres`                               |
| `path`                     | `DATABASE_PATH`                       | SQLite 文件路径，相对路径以进程工作目录为准          |
| `auto_migrate`             | `DATABASE_AUTO_MIGRATE`               | SQLite 启动时建表；使用 Viper 的同名环境变量规则覆盖 |
| `host` / `port`            | `DATABASE_HOST` / `DATABASE_PORT`     | PostgreSQL 地址                                      |
| `user` / `password`        | `DATABASE_USER` / `DATABASE_PASSWORD` | PostgreSQL 凭据                                      |
| `dbname`                   | `DATABASE_NAME`                       | PostgreSQL 数据库名                                  |
| `sslmode`                  | `DATABASE_SSLMODE`                    | PostgreSQL TLS 模式                                  |
| `connect_timeout`          | `DATABASE_CONNECT_TIMEOUT`            | 连接超时，默认 `10s`                                 |

`database.auto_migrate` 与容器入口变量 `AUTO_MIGRATE` 不同。前者用于 SQLite；后者在执行 `server` 前调用 PostgreSQL 迁移命令，默认 `false`，可配合 `MIGRATE_CONFIG` 和 `MIGRATE_PATH` 指定迁移配置。

不要为默认 SQLite 完整部署额外设置 `AUTO_MIGRATE=true`。

## HTTP 与账号

控制台的 URL 前缀固定为 `/console/`。`SERVER_CONSOLE_DIR` 只修改磁盘上的静态文件目录，不修改页面 URL 或管理 API 的 `/v1` 前缀。镜像内默认目录为 `/app/web/dist`，工作目录为 `/app`。

| YAML 字段                    | 环境变量                     | 含义                                                     |
| ---------------------------- | ---------------------------- | -------------------------------------------------------- |
| `server.console_dir`         | `SERVER_CONSOLE_DIR`         | 控制台静态文件目录，默认 `web/dist`，由 `/console/` 提供 |
| `server.port`                | `SERVER_PORT`                | 后端监听端口，默认 `8080`                                |
| `server.timezone`            | `TZ`                         | 时区，默认 `Asia/Shanghai`                               |
| `server.read_timeout`        | `SERVER_READ_TIMEOUT`        | HTTP 请求读取超时                                        |
| `server.read_header_timeout` | `SERVER_READ_HEADER_TIMEOUT` | 请求头读取超时                                           |
| `server.write_timeout`       | `SERVER_WRITE_TIMEOUT`       | 响应写入超时                                             |
| `server.idle_timeout`        | `SERVER_IDLE_TIMEOUT`        | 空闲连接超时                                             |
| `jwt.secret`                 | `JWT_SECRET`                 | 登录令牌签名密钥，release 模式必须配置                   |
| `snowflake.node_id`          | `SNOWFLAKE_NODE_ID`          | ID 生成节点标识                                          |

`server.host`、`server.mode`、`server.allowed_origins`、`jwt.expire_hours` 和连接池参数可直接在 YAML 设置。`allowed_origins` 为空时不限制 Origin；如果配置列表，需包含实际管理页面 Origin（协议、域名和端口）。同源前端仍通过 `/v1` 反向代理访问 API。

修改 `JWT_SECRET` 会使已有登录令牌失效；修改应用的 `IMAGOR_SECRET` 会改变内部签名 URL，在默认签名模式下还必须同时更新 imagor 的密钥。unsafe 模式无需同步处理器密钥。部署脚本不会在更新时自动轮换这两个应用密钥。

## 在线配置与修订

catalog 的 `revision` 用于保存时的并发检查；发布版本用于固定图片规则。在线写入返回最新 catalog，其他客户端应刷新后再修改。完整字段与请求示例见 [管理 API](api.md)。
