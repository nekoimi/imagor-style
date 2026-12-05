# 管理 API

[文档首页](README.md) · [控制台使用](management.md) · [配置参考](configuration.md)

## 地址与鉴权

完整部署通过控制台域名的 `/v1` 访问管理 API，例如 `http://localhost:8080/v1`，控制台页面位于 `/console/`。直接运行 Go 后端时也使用 `/v1`。

不要将 API 拼到 `/console/v1` 下。`/console/` 提供公开的静态页面文件，登录与配置权限由 `/v1` API 的 JWT 校验控制；页面是否能够下载不代表可以读取或修改后台配置。

登录请求：

```http
POST /v1/auth/login
Content-Type: application/json

{"account":"admin","password":"your-password"}
```

`account` 接受用户名或邮箱，兼容 `email` 字段。成功响应中的 `data.token` 为 JWT，后续管理请求携带：

```http
Authorization: Bearer <token>
```

普通 JSON 接口以 `{code,msg,data,error}` 为响应信封，成功时 `code` 为 `0`。预览成功返回图片或 JSON 内容本身，不使用该信封。当前所有账号都有管理权限。

Go 服务（包括完整容器部署）提供 `/swagger/index.html`，也可查看仓库的 [OpenAPI JSON](swagger.json) 或 [YAML](swagger.yaml)。

## 接口列表

下表路径均相对于 `/v1`。除登录外，业务接口均需鉴权。

| 方法         | 路径                                           | 行为                                    |
| ------------ | ---------------------------------------------- | --------------------------------------- |
| POST         | `/auth/login`                                  | 登录                                    |
| GET          | `/users/profile`                               | 当前账号资料                            |
| GET          | `/management/catalog`                          | 获取完整 catalog 与修订号               |
| GET          | `/management/status`                           | 网关启用状态、imagor 连接状态和公开地址 |
| PUT          | `/management/settings`                         | 保存全局白名单和底层默认源站字段        |
| POST         | `/management/sources`                          | 添加源站                                |
| PUT / DELETE | `/management/sources/{source}`                 | 更新或删除源站                          |
| POST         | `/management/styles`                           | 创建样式草稿                            |
| PUT          | `/management/styles/{style}`                   | 保存参数、显示名称、分组和源站          |
| PUT          | `/management/styles/{style}/enabled`           | 暂停或启用样式                          |
| POST         | `/management/styles/{style}/publish`           | 发布当前草稿为新版本                    |
| POST         | `/management/styles/{style}/restore/{version}` | 将历史版本恢复到草稿                    |
| DELETE       | `/management/styles/{style}`                   | 删除未发布的草稿                        |
| POST         | `/management/preview`                          | 预览已保存草稿或历史版本                |

`GET /health` 为进程存活检查，`GET /ready` 为数据库就绪检查，不要求 JWT；二者不代表 imagor 及所有业务源站可用。

## 修订号与发布版本

每次写入前读取 `GET /management/catalog` 的 `data.revision`，在写入请求中携带 `revision`。成功后返回新的 catalog 和递增修订号。

过期修订号返回 HTTP 409，不覆盖他人修改；失败写入不增加修订号。不要固定复用下面示例中的编号，需以实际响应为准。

catalog 修订号是全局整数，例如 `12`；样式发布版本是内部记录，例如 `v1`，公开图片 URL 不携带它。

## 请求示例

### 添加源站

```json
{
  "revision": 1,
  "name": "assets",
  "label": "商品图片",
  "source_url": "https://assets.example.com/media/",
  "enabled": true
}
```

POST 到 `/management/sources`。名称为 1–63 个字符，以小写英文字母开头，其余仅小写字母、数字、下划线或连字符。

### 保存网关设置

```json
{
  "revision": 2,
  "default_source": "",
  "fetch_allowed_sources": ["https://partner.example.com/images/"]
}
```

PUT 到 `/management/settings`。这是完整替换请求，始终携带当前 `default_source`；省略会将其设为空。控制台只编辑白名单并保留该字段，普通使用无需配置默认源站。

### 创建样式

```json
{
  "revision": 3,
  "name": "avatar",
  "label": "用户头像",
  "group": "用户",
  "source": "assets",
  "parameters": {
    "width": 100,
    "height": 100,
    "fit": "cover",
    "quality": 80,
    "format": "webp",
    "filters": [{ "name": "round_corner", "args": ["12"] }]
  }
}
```

POST 到 `/management/styles`。保存已有草稿时 PUT 到 `/management/styles/avatar`，并携带最新 `revision`、`label`、`group`、`source` 和完整 `parameters`。PUT 不是局部 patch，省略的普通字段会使用空值。

### 发布、恢复、启停与删除

发布 `POST /management/styles/avatar/publish`、恢复 `POST /management/styles/avatar/restore/v1`、删除 `DELETE /management/styles/avatar` 均携带最新修订号：

```json
{ "revision": 4 }
```

已发布样式不能删除；恢复仅写入草稿。源站目录、样式状态或重复发布等冲突可能返回 409。

暂停通过 PUT `/management/styles/avatar/enabled`：

```json
{ "revision": 5, "enabled": false }
```

### 预览

POST `/management/preview`，预览已保存草稿：

```json
{ "style": "avatar", "image_path": "uploads/a.jpg", "version": "draft" }
```

历史版本使用 `"version": "v1"`。完整原图 URL 使用 `source_url` 替代 `image_path`：

```json
{
  "style": "avatar",
  "source_url": "https://partner.example.com/images/a.jpg",
  "version": "draft"
}
```

两种来源只能选一个。`image_path` 可带单个开头 `/`；`source_url` 必须是完整 HTTP(S) URL 且在全局白名单内。预览不写入配置，不需要 `revision`，响应始终 `private, no-store`。

输出类型取决于样式：默认 `image/*`，`output: meta` / `params` 为 `application/json`。调用方按 Content-Type 读取，不要默认将所有成功响应解析为信封 JSON。

## 常见错误

| HTTP 状态 | 含义                                                    |
| --------- | ------------------------------------------------------- |
| 401       | 未登录、令牌无效或过期                                  |
| 409       | 修订冲突、重复资源、源站状态冲突或发布 / 删除条件不满足 |
| 422       | 字段、标识或处理参数校验失败                            |
| 502 / 504 | 图片处理或回源链路不可用 / 超时；结合服务日志排查       |

管理 API 与公开图片网关的错误状态、响应格式可能不同。公开图片使用方式见 [网关文档](gateway.md)。
