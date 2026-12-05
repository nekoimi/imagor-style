# imagor-style 管理前端

React + TypeScript + Vite + shadcn/ui 管理后台，已对接真实后端。

- 使用启动时生成的管理员账号登录、退出与会话恢复。
- 独立管理源站，在样式中选择源站，在网关设置中维护全局远程来源白名单。
- 独立页面新建 / 编辑样式，按八类 Tab 配置几何和有序滤镜，切换保留参数；支持分组、草稿、不可变发布版本、历史查看和恢复。
- 预览已保存草稿或已发布版本，复制稳定的图片样式链接。

## 本地运行

按 [开发文档](../docs/development.md) 启动 API 服务，然后从项目根目录运行：

```sh
fnm use
pnpm --dir web install --frozen-lockfile
pnpm --dir web dev
```

打开 <http://127.0.0.1:5173/console/>，使用首次启动控制台显示的 `admin` 和随机密码登录。数据保存在后端数据库，不使用模拟登录或浏览器假数据。

Vite 将 `/v1` 等 API 路径转发到本机 8080。线上建议使用独立图片域名并设置 `gateway.public_url`。管理 API 必须与页面同源或由部署反向代理；预览需要可用的 imagor。

## 验证

```sh
pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web knip
pnpm --dir web test
pnpm --dir web test:e2e
pnpm --dir web test:e2e:console
pnpm --dir web build
```

`test:e2e` 需要 Go 和 Playwright Chromium，自动构建真实 API、建立临时 SQLite 数据库并验证完整浏览器管理流程。仅图片处理器和测试原图使用本地模拟服务，不依赖 Docker，临时测试数据不会写入本地使用的数据库。

## 部署

完整 Docker 部署自动构建本目录并与后端打包在同一镜像，由 Go 在 `/console/` 提供静态文件和 SPA 页面回退，无需在服务器运行 Vite。入口及配置见 [部署指南](../docs/deployment.md)。管理 API 使用同源 `/v1`，图片预览通过鉴权请求获取内容。

只测试本地静态托管时，从项目根目录运行：

```sh
pnpm --dir web build
go run ./cmd/server --config config/config.local.yaml
```

打开 <http://127.0.0.1:8080/console/>。前端构建 base 和客户端路由 basepath 都为 `/console/`，图标与资源也位于此前缀下。部署时保留整个 `web/dist/` 目录；需要调整静态目录时使用 `SERVER_CONSOLE_DIR`，不需要修改前端 base。`test:e2e:console` 会验证这一托管方式下的完整管理流程。

首次安装浏览器：`pnpm --dir web test:browser:install`。构建输出为 `web/dist/`。

[MIT 版权声明](LICENSE)。
