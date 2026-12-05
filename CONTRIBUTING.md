# 参与贡献

欢迎提交 Bug 报告、功能建议、文档改进和 Pull Request。

## 提交问题

请提供运行版本或提交号、部署方式、复现步骤、期望结果和实际结果。图片处理问题还需提供 imagor 镜像版本、样式参数和可公开的最小图片样例。

日志和配置中请隐去管理员密码、JWT / imagor 密钥、访问令牌和原图签名 query。私有业务图片可替换为能够复现问题的公开样例。

## 本地开发

按 [开发文档](docs/development.md) 准备 Go、Node.js 和 pnpm。本地开发可使用独立 SQLite 数据库，不需要连接生产数据库。

从默认分支创建工作分支。提交前保持改动聚焦，并更新受影响的使用文档；新增行为或修复缺陷时，补充能够验证该行为的测试。

## 项目约定

- Go 模块为 `github.com/nekoimi/imagor-style`，使用 `gofmt`。
- 前端使用项目现有的 React / shadcn/ui 组件。弹窗和二次确认使用 shadcn，不使用原生 `alert`、`confirm`、`prompt`。
- 滤镜定义在 `shared/imagor-filters.json`，由前后端共同使用。修改参数时同时核对校验、编译和文档。
- 草稿与发布快照保持隔离。公开图片 URL 不包含发布版本，发布更新通过稳定链接生效。
- 全局远程来源白名单和内部签名回源适用于远程水印及嵌套合成，新增功能也应遵守这些边界。
- 不提交 `.env`、`.env.deploy`、本地配置、数据库、备份、生成的前端构建产物和依赖目录。
- 修改管理 API 数据结构后，更新 Swagger 产物；不要手动修改前端生成的路由文件。
- 控制台使用 `/console/` 子路径，静态资源及客户端路由保持相同 base；管理 API 仍使用根路径 `/v1`，图片仍使用根路径。涉及路由、静态托管或部署的改动应执行 `pnpm --dir web test:e2e:console`。
- 公开首页集中说明项目与接入方法，异常页只展示诊断信息。两者均不展示后台入口或管理路径；错误响应不回显原图签名 URL 或上游原始错误正文。

## 提交前检查

按改动范围执行相关检查：

```bash
go test -timeout 5m ./...
go vet ./...
go build ./...

pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web knip
pnpm --dir web test
pnpm --dir web build
```

管理页面或发布流程有变化时运行 `pnpm --dir web test:e2e`。首次运行浏览器测试需安装 Playwright Chromium，详见 [测试说明](docs/development.md#测试)。

PostgreSQL 集成测试会重建专用测试库的表，请只在独立测试环境运行。部署修改可使用仓库的真实 imagor smoke 脚本在隔离环境验证，不应在生产实例执行。GitHub Actions 仅保留手动镜像发布，需在发布前自行完成相关检查。

## Pull Request

说明解决的问题、修改后的行为、验证方式以及对配置、数据或部署的影响。界面变化可附上不包含敏感数据的截图。如果某项检查因环境限制未执行，请直接注明。

改动应遵守 [MIT License](LICENSE)，并保留依赖及模板已有的版权声明。
