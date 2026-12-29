# Subsonic Car

面向 Tesla 车机浏览器的个人音乐播放器，连接 Navidrome 0.65+。Vue 页面与 Go 网关使用同一 HTTPS 来源，音乐库密钥只留在服务器。当前是 M0 验证版，提供设备配对、三曲试听、转码定位、本机续播和脱敏诊断。完整歌单浏览尚未实现，不提交测试收听统计。请在停车状态下操作，桌面浏览器的结果不能证明车机后台播放可用。

## 本地开发

使用 Go 1.23+、Node.js 22.12+ LTS 和桌面 Chrome 或 Playwright Chromium，不依赖 Docker。

```sh
make setup
make check           # Go、代理、浏览器、类型与嵌入构建；仅使用合成曲库
make demo            # 桌面可见演示，自动关闭
```

没有本机 Chrome 时，先执行 `(cd web && npx playwright install chromium)`。真实试听使用 `make preview`，配置方法见 [本地交接](TODO.md#本地交接)。不要把密钥、真实域名、Cookie 或媒体链接加入仓库或问题报告。

## GitHub Actions 与发布开关

[交付工作流](.github/workflows/delivery.yml) 在 PR、推送 `main`、推送 `v*` 标签或手动触发时检查工程，在公开仓库的 Linux amd64 / arm64 原生 runner 上分别构建和试跑容器。测试仅用一次性密钥和临时卷，不读取个人曲库。**未设置仓库 Actions 变量 `SC_PUBLISH=true` 时不发布**。PR 和手动运行即使开关开启也不发布。

确认公开范围、许可证、仓库与发布权限后，由维护者在 Settings → Secrets and variables → Actions → Variables 设置该变量。只给发布 job 的 `GITHUB_TOKEN` 授予 `packages: write`，无需个人 Token。建议先保护 main 和版本标签，禁止不受信任的推送。开启后下一次对应 push 的检查通过才会发布到 `ghcr.io/<小写 owner>/<小写仓库名>`：

| 触发 | 镜像标签 |
|---|---|
| `main` | `edge`、`sha-` 加提交前 12 位 |
| `v0.1.0-alpha.1` 等预发布 | 仅对应预发布标签 |
| `v1.0.0` 等正式版本 | 对应版本标签和 `latest` |

不要用重新推送旧正式标签的方式回退，避免覆盖 `latest`。发布会生成双架构索引、SBOM 和来源信息；运行摘要记录可固定部署的 digest。首次 GHCR 包可能仍为私有，源码公开不代表包公开。维护者确认后在包设置中改为 Public（公开不可逆），若匿名拉取失败，重新运行失败的 `anonymous` 作业验证同一摘要。该作业用全新 Docker 配置匿名拉取，分别验证两种架构的实际发布产物。发布后检查失败不表示镜像未推送；验收通过前不要部署新标签。

## Linux 单机部署

以下为 **镜像发布后** 的步骤，占位地址不表示已有可拉取版本。使用 Docker Engine 28+、Compose v2.24+，由宿主机 Nginx 或 Caddy 终止 HTTPS。只运行一个播放器容器，不需要在播放器主机安装 Node、Go 或 FFmpeg。准备可访问 Navidrome 的 HTTPS 网络、独立播放器域名及 DNS 记录。在 Navidrome 中为普通账号创建专用 API Key，检查关联播放器的转码配置为 MP3、最大码率 128 kbps；返回 FLAC 原档时网关会拒绝转发。

1. 在服务器的私有部署目录放置 [compose.yaml](compose.yaml)，复制 [配置模板](deploy/compose.env.example) 为同目录 `.env`，权限 `0600`。填写实际镜像地址（建议固定摘要）、宿主端口、浏览器实际访问的 HTTPS 来源和音乐库地址。`PUBLIC_ORIGIN` 不带末尾斜线或路径；音乐库地址允许路径前缀，不带 `/app`、`/rest`、查询串或账号。不要复用 Mac 上的 `.local/env`。
2. 在该目录创建 `secrets/`（`0700`）。用安全的本地编辑器把密钥单独存成 `secrets/navidrome_api_key`，仅一行。容器以 `10001:10001` 运行，文件必须对容器 UID 10001 可读且禁止组和其他用户访问。标准 rootful Docker 可由服务器管理员执行 `chown 10001:10001 secrets/navidrome_api_key` 和 `chmod 0400 secrets/navidrome_api_key`。rootless 或 user namespace 映射需改用对应宿主 UID，不能用放宽为 `0644` 解决。轮换密钥后重建容器；旧队列失效。
3. 检查并启动：

```sh
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
curl -fsS http://127.0.0.1:18080/readyz
docker compose exec -T player /subsonic-car check-library
```

`/healthz` 仅验证进程，`/readyz` 检查本地会话库，不依赖 Navidrome；最后一个命令才检查上游。仅向宿主回环发布端口，改端口时同步修改反代。不要使用 host 网络或直接公开 8080。容器根文件系统只读，`sessions` 命名卷挂载 `/data`，仅 `/data/state` 保存设备库和运行时管理 Socket。不要多实例共用同一卷。

4. 选用 [Nginx 示例](deploy/nginx.conf.example) 或 [Caddy 示例](deploy/Caddyfile.example)，替换域名、端口和证书路径。检查配置后由服务器管理员加载。确保外部只通过 HTTPS 访问，保留 Origin、Cookie、Range 和响应状态，不缓存、压缩或缓冲媒体。检查上下游代理、访问与错误日志，不记录请求参数、凭据、曲目信息或完整 URL。Caddy 自动证书需要满足其域名验证条件；如有集中日志需另行过滤请求字段。
5. 打开播放器的 HTTPS 根地址，在私人终端运行下列第一条命令并于 5 分钟内输入单次码。刷新确认授权保留，再点「检查音乐库」。不要分享终端输出。管理命令只走容器内本地 Socket，不需要开放管理端口。

```sh
docker compose exec -T player /subsonic-car pair
docker compose exec -T player /subsonic-car devices
# 仅在需要时执行，替换为指定设备 ID：
docker compose exec -T player /subsonic-car revoke DEVICE_ID
# 紧急情况下撤销全部授权及待用码：
docker compose exec -T player /subsonic-car revoke all
```

## 升级、回退与验收

先记录当前 `SC_IMAGE` 摘要、Compose 项目名与卷名（`docker compose ls` 和 `docker volume ls`），安全备份 `.env`、密钥。停止容器 `docker compose stop player` 后使用服务器的卷快照工具备份整个 `sessions` 卷，保留 UID 和权限；禁止把备份放入源码目录。更新 `.env` 的 `SC_IMAGE`，执行 `docker compose pull && docker compose up -d --wait`。验证健康、原书签授权、播放和撤销。回退时恢复旧摘要并重复上述命令；若数据不兼容，先停机再还原对应卷快照。还原旧快照可能恢复已撤销的授权，必要时先隔离公网并执行 `revoke all`。不要用 `docker compose down -v` 升级。换项目名或目录可能创建新的空卷。

授权丢失先检查 HTTPS 来源和卷是否一致；不健康先检查数据目录与密钥权限；媒体报错先检查上游转码、反代 Range 与缓存。更多说明见 [架构](docs/ARCHITECTURE.md)、[实车验证单](docs/tesla-pilot.md) 和 [验收进度](TODO.md)。
