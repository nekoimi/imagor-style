# 发布 Docker 镜像

[文档首页](README.md) · [部署指南](deployment.md) · [本地开发](development.md)

## 手动发布

仓库仅保留 `.github/workflows/release.yml` 一个工作流，名称为 **Publish Docker image**。

1. 在 GitHub 仓库打开 **Actions → Publish Docker image**。
2. 点击 **Run workflow**，选择需要发布的分支，直接运行。
3. 等待 **Publish app with console** 完成，在任务 Summary 查看镜像地址、版本和 digest。

无需填写 tag、创建 Git tag 或 GitHub Release。push、Pull Request 和 Git tag 不自动触发。工作流需先存在于默认分支，GitHub 才显示手动入口。

## 镜像与标签

只发布一份镜像，包含 Go 后端、图片网关和由 Go 在 `/console/` 提供的构建后静态控制台。无需单独的前端镜像或 Nginx 容器。

镜像默认命令为 `server --config config/config.deploy.yaml`，使用 SQLite 和 `web/dist`。imagor 不包含在该镜像中，可使用 Compose 配套启动或连接已有服务。运行环境要求与连接方式见 [部署指南](deployment.md)。

镜像名称按实际仓库路径自动生成并转为小写。对于 `nekoimi/imagor-style`：

```text
ghcr.io/nekoimi/imagor-style:latest
ghcr.io/nekoimi/imagor-style:20261205-083015-a1b2c3d-123456789-1
```

自动版本格式为 `UTC日期-时间-提交短SHA-运行ID-重试次数`。重试生成新版本，旧标签保留；`latest` 指向最近一次成功发布，可以来自手动选择的任意分支。并行的发布运行被串行化，避免较旧运行晚完成后覆盖新结果。

平台为 `linux/amd64`。构建会编译前后端，但不运行完整测试套件；发布前按 [测试说明](development.md#测试) 自行检查。

## GHCR 权限

使用 GitHub 提供的 `GITHUB_TOKEN`，权限为 `contents: read` 与 `packages: write`，不需要 Docker Hub 或额外发布 Token。

首次发布后，需要匿名拉取时在 GitHub **Packages → Package settings** 中将包设为 Public。私有包需使用具有 `read:packages` 权限的凭据：

```bash
printf '%s' "$GHCR_TOKEN" | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin
```

`GHCR_TOKEN` 由可信运维环境提供。组织若限制包发布，需允许该仓库写入；已有包要确保当前仓库有写入权限。

## 部署已发布镜像

初始化并按需编辑 `.env.deploy`：

```bash
bash scripts/deploy.sh init
```

Windows 对应 `./scripts/deploy.ps1 init`。拉取应用与 imagor 镜像并启动：

```bash
docker compose --env-file .env.deploy -f docker-compose.deploy.yml -f deploy/compose.ghcr.yml pull app imagor
docker compose --env-file .env.deploy -f docker-compose.deploy.yml -f deploy/compose.ghcr.yml up --no-build -d --remove-orphans --wait --wait-timeout 180
```

控制台地址为 `http://服务器IP:8080/console/`，图片直接使用同一端口的根路径。初始登录密码通过 `credentials` 命令查看。

fork 仓库时设置 `GHCR_IMAGE=ghcr.io/你的用户名/你的仓库名`；固定版本设置 `IMAGE_TAG=实际发布标签`，默认使用 `latest`。

`--no-build` 避免从源码重新构建。更新镜像前执行 `backup`，再重复 pull 和 up，保留 `.env.deploy` 与数据卷。普通部署脚本的 `up/update` 仍为源码构建模式。

从旧的后端 / 前端双镜像部署升级时，参考 [拆分容器升级说明](deployment.md#从拆分容器升级)，无需迁移到新的数据库卷。

已有独立 imagor 时，可以只运行应用容器，见 [单应用容器部署](deployment.md#已有-imagor-时仅部署应用容器)。
