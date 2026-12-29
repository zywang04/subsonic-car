# 开发任务 · Subsonic Car

[工作约定](AGENTS.md) · [需求 FR](docs/PRD.md) · [架构](docs/ARCHITECTURE.md) · [界面](docs/DESIGN.md) · [实车用例 P](docs/tesla-pilot.md)

**当前阶段：M0，目标预发布 `v0.1.0-alpha.1`。** 本地 `main` 已初始化。M0-01 至 M0-06 已通过本地验证，**M0-07 可部署验证版** 已通过双架构容器 CI，已获 GHCR 公开预发布授权，等待发布与部署验收。维护者已在桌面预览中确认真实音乐出声、手动切歌和自然连续播放正常。尚未发布镜像或实车验证。

## M0 · 先验证车机能否可靠连续听歌

- [x] **M0-01 本地诊断页**：Vue 3 + TypeScript + Vite 最小工程；可启动、类型检查和构建。显示实际视口、像素比、前后台状态和浏览器能力，变化后更新。无需凭据，不请求音乐库。对应 P01 的本地准备。
- [x] **M0-02 原生 Go 服务与 Vite 联调**（依赖 01）：不需要 Docker。为 FR-013 准备可独立运行的程序。
  - 初始化 Go 模块和回环监听，提供 `/healthz`、`/readyz`。开发模式无需预先构建前端。
  - 为 Vite 配置 `/api`、`/media` 代理；前后端分开启动。提供 Makefile 目标 `dev-web`、`dev-api`、`build`、`test`，其中 `dev-api` 由维护者执行。
  - `make build` 先构建 Vue，再用 `go:embed` 生成本机单文件程序。验证静态资源、探针、404 和 API 路径不回退到 HTML。`make test` 不依赖常驻后端或 Docker。
- [x] **M0-03 配对与撤销**（依赖 02）：配置、可配置的本地持久化目录、CLI、短码单次消费、会话校验与解绑。覆盖并发配对、过期、撤销和重启；未授权不可使用任何曲库与媒体接口。FR-011，P01/P11。
- [x] **M0-04 上游适配**（依赖 03）：Navidrome API Key、连通与扩展检查、脱敏错误、选择三首可用测试曲目。使用本地伪上游覆盖前缀、空集、认证失败与 HTTP 200 错误体。FR-014。
- [x] **M0-05 音频与定位**（依赖 04）：单音频元素、手动和自然切歌、暂停恢复、转码流与偏移处理、取消旧请求。模拟 206/416、不可定位及冷/热缓存；禁用测试统计。FR-007/012，P02–P04/P06/P10。
- [x] **M0-06 续播与观测**（依赖 05）：最小队列快照、刷新后一次继续、Media Session 逐项检测、脱敏事件时间线和报告。前台跨曲、拒播、状态不同步与清理数据均可复现。FR-001/006/007，P05–P11。
- [ ] **M0-07 可部署验证版**（依赖 06）：GitHub Actions 构建 `linux/amd64` 和 `linux/arm64` 镜像，验证非 root 容器启动、健康检查及持久卷重建后保留授权。提供 Compose 和 HTTPS 示例，发布至公开 GHCR 后检查匿名拉取、配对与撤销。发布前由维护者确认 GitHub 目标及发布权限。FR-013。
- [ ] **M0-08 停车实测和决策**（依赖 07）：运行 [P01–P11](docs/tesla-pilot.md)，另存脱敏记录，明确通过、失败和未测。不能把前台播放当作后台跨曲通过。

**进入 M1 的门槛**：实车可配对并重新打开、播出 FLAC/OGG、前后台自然跨曲、冷/热定位和刷新后一次续播正确。若后台只播完当前曲或声音位置错误，先定位复测，再决定是否请用户调整范围。方向盘切歌和原生封面不单独阻塞，隔次用车未测要列明。

## 后续里程碑（按顺序，未开始）

- [ ] **M1 · 核心引擎**：正式队列与快照迁移、顺序/洗牌/循环、随心听去重、弱网恢复、快速操作竞态；通过 FR-001/004–007/012 的状态与异常回归。
- [ ] **M2 · 车机交互**：双栏首页、歌单、收藏、搜索、设置、主题、统计；按 FR-002/003/008–010 验证小窗及键盘、红心写回和播放计数，并复核 M1 的首页触达。
- [ ] **M3 · 正式交付**：传统协议令牌模式、兼容夹具、完整实车回归、GHCR 双架构、升级回退演练及使用说明。FR-011/013/014 与全量首版验收；完成后再考虑正式标签。

## 本地交接

在仓库根目录运行 `make help` 查看命令。建议使用 Go 1.23+ 和 Node 22.12+ 的 LTS 版本。首次拉取或前端锁文件变化后执行 `make setup`。本机已安装前端依赖。

| 场景 | 命令和检查方法 |
|---|---|
| 原生联调 | 维护者在终端 A 执行 `make dev-api`，终端 B 执行 `make dev-web`。打开 `http://localhost:5173/` 看诊断页；`http://localhost:5173/readyz` 经代理应返回 `{"status":"ready"}`。 |
| 仅后端 | `http://127.0.0.1:8080/healthz` 返回 `{"status":"ok"}`。开发模式未嵌入页面，直接访问后端 `/` 返回 404 属正常现象。 |
| 单文件验证 | `make build` 生成 `bin/subsonic-car`。由维护者先停掉占用同一端口的开发后端，再执行 `./bin/subsonic-car`，打开 `http://127.0.0.1:8080/`。此时不需要 Vite。 |
| 手动试听 | 在仓库根目录执行 `source .local/env && make preview`。临时 HTTPS 窗口连接真实音乐库，手动配对、选曲与播放；不自动截图。 |
| 可视化演示 | `make demo` 在可见的浏览器窗口中慢速演示配对、模拟音乐库与静音 MP3 播放，关键步骤停留约 2.5 秒，截图保存在 `web/test-results/demo/`，后续测试可覆盖或清理。`SC_DEMO=1 make check` 会让完整回归也显示窗口。 |
| 自动化检查 | `make test` 运行 Go、代理和桌面浏览器测试；`make check` 另检查格式、vet、类型、单文件构建、实际嵌入资源和 HTTPS 浏览器配对。无需常驻后端。 |

端口冲突时，在两个终端都设置同一个 `API_PORT` 环境变量（见 [.env.example](.env.example)）。macOS 检测到桌面 Chrome 时优先使用；没有 Chrome 可执行 `(cd web && npx playwright install chromium)` 后再用 `make test`。Playwright 自行启停 `127.0.0.1:4173`，Vite 不对公网开放。

### 设备授权联调

普通 HTTP 页面只显示诊断信息。没有现成的受信任证书时，用 `make check` 验证配对即可。测试只在临时浏览器中信任测试服务的公钥，不安装系统证书，不接触日常开发数据。

如已有浏览器信任且覆盖 `localhost` 的证书，维护者可在仓库根目录运行以下命令（替换占位路径，私钥权限 `0600` 或 `0400`）。先停止使用同一端口或数据目录的旧后端。若已有 HTTPS 反代，不设置两项 `TLS_*`，将 `PUBLIC_ORIGIN` 改为浏览器实际访问的来源，不含末尾斜线。

```sh
make build
PUBLIC_ORIGIN=https://localhost:8080 \
TLS_CERT_FILE=/private/path/localhost.pem \
TLS_KEY_FILE=/private/path/localhost-key.pem \
./bin/subsonic-car
```

1. 打开 `https://localhost:8080/`，确认无证书提示。另开终端进入仓库根目录，执行 `make pair`，在页面输入 8 位码。不要将码贴到聊天、工单或截图中。
2. 刷新后应显示同一设备 ID。`make devices` 查看有效设备，`make revoke ID=设备ID` 撤销其中一台，刷新后应要求重新配对。重新生成配对码也可测试页面上的「解绑本机」。
3. `make revoke-all` **撤销所有设备并作废待用配对码**，仅在确需全部撤销时使用。管理命令通过本机 socket 连接正在运行的后端。自定义 `DATA_DIR` 时两个终端要指向同一目录，默认 `.local/data`。无需另装服务。

M0-03 检查：`make check`、`go test -count=1 -race ./...`、`go mod verify` 通过。桌面 Chrome 经临时 HTTPS 服务验证换码、配对、刷新、撤销、解绑、断连重试；独立临时目录中实测单文件程序重启保留授权，撤销后再次重启仍失效。曲库和媒体的授权边界使用测试路由验证；未验证实车 Cookie 留存和真实媒体访问。

### 音乐库只读联调

未配置时，授权、诊断和探针仍可使用。`make check` 自动使用独立的 HTTPS 模拟上游，不读取真实曲库。需要手动验证 Navidrome 0.65+ 时：

1. 使用专用 API Key。在仓库根目录创建私有目录 `mkdir -p -m 700 .local/secrets`，用本地编辑器将密钥单独存为 `.local/secrets/navidrome_api_key`，权限 `0600` 或 `0400`。不要把原值写在命令行、`.env`、`VITE_*`、日志或聊天里。
2. 在启动 Go 的终端设置下列变量（替换示例地址，保留可选路径前缀，不带 `/rest`）。程序只在启动时读取配置。地址和密钥文件缺一、文件权限过宽或配置错误时会拒绝启动。

```sh
export SUBSONIC_BASE_URL=https://music.example.org/navidrome
export SUBSONIC_AUTH=apiKey
export SUBSONIC_API_KEY_FILE="$PWD/.local/secrets/navidrome_api_key"
```

3. 如果已将上述三行保存在私有的 `.local/env`，在根目录执行 `source .local/env && make check-library`；已手动导出时直接执行 `make check-library`。该命令只访问指定的上游，不启动常驻程序，不依赖本地 HTTPS 或设备配对。输出仅含认证结果、扩展声明与入选数量。认证失败或本批不足三首会以非零状态退出。
4. 可选的浏览器联调：由维护者按上方「设备授权联调」重启带 HTTPS 的单文件程序或使用已有 HTTPS 反代，完成设备配对。点击「检查音乐库」，查看认证结果、扩展声明和最多三首样本。可点「重新选曲」更换候选。检查本身只取元数据，点击曲目或播放键才会请求音频。

M0-04 检查：`make check`、`go test -count=1 -race ./...`、`go mod verify` 及带竞态检测的嵌入版 Chrome 测试通过。浏览器经 Go 网关访问本地 HTTPS 模拟上游，覆盖成功选曲、HTTP 200 携带错误 44、空批次、设备失效及解绑清理。另测地址前缀、字段筛选、私有文件权限、扩展缺失、重复/无效条目、禁止重定向和异常响应。真实联调：`make check-library` 已验证 API Key 认证通过，`transcodeOffset` 与 `transcoding` 均声明支持，选出 3/3 首元数据样本。`SC_DEMO=1 make check` 使用模拟上游通过可视化回归；截图不展示真实曲库。未验证实际转码、定位、解码和车机播放。

### 本机临时预览

先按上节准备私有配置。使用已有 Chrome 和前端依赖，在仓库根目录执行：

```sh
source .local/env && make preview
```

命令构建最新前端，使用独立随机回环端口和临时设备库，不需要启动或停止 `make dev-api`。窗口打开后，5 分钟内点「配对」提交已经预填的临时码，再点「检查音乐库」，手动点曲目试听。只有检查和试听会访问真实上游。真实预览不自动点击、不截图、不提交播放统计。不要分享带私人曲目的画面。

关闭预览标签页或在启动终端按 Ctrl+C 退出。临时授权不保留，码过期、输入框被刷新清空或手动解绑后请退出并重新运行。预览不适合验证隔次用车的授权持久性。配置问题可单独用 `make check-library` 排查；不需要安装系统证书。

播放失败时查看启动终端的 `[试听]` 行。预览仅输出网关状态、固定错误类别和浏览器媒体事件，不输出地址、曲名或响应正文。若出现「请求 MP3，音乐库返回 FLAC」，检查 Navidrome 中与专用密钥关联的播放器是否有转码覆盖、MP3 转码配置及码率上限，确认服务端可用 FFmpeg。不要为绕过错误而开启原档回退。

### M0-05 音频验证

- `make demo` 使用临时 HTTPS、合成曲目和 48 kHz / 128 kbps 的静音 MP3 帧，运行时不需要 FFmpeg 或真实曲库。截图 `web/test-results/demo/07-playing.png`、`08-paused.png`、`09-natural.png` 分别对应偏移播放、快速切歌后暂停和自然进入第二首。
- 已跑 `SC_DEMO=1 make check`、`go test -count=1 -race ./...`、`go vet -tags embedui ./...` 和 `go mod verify`。Chrome 验证单元素解码、暂停继续、90→60→90 秒模拟冷/热定位、拖动预览和取消、暂停定位、快速换曲、手动重试、三次自然结束、末尾停止与列表循环、原生定位和不可定位提示。Go 另测 206/416、拒绝原档和错误体、流量上限及上游取消。
- 首次真实试听：维护者可见三首歌曲，但播放失败。经许可单次检查首包（最多 1 KiB），`stream` 请求 MP3 128 kbps，实际收到上游 HTTP 206、`audio/flac` 和 FLAC 文件标识。新增回归覆盖 206 FLAC 拦截与预览网关 409 分类。
- 桌面真实试听复测：维护者将 Navidrome 播放器的转码配置从 FLAC 改为 MP3，最大码率保持 128 kbps，随后播放成功。点击后听感几乎无延迟，手动切歌和自然连续播放正常，定位未察觉明显偏差，音质可接受。未量化起播延迟、实际码率或定位误差，未区分冷/热缓存；不作为 Tesla 后台跨曲证据。
- 真实联调由维护者运行 `make preview` 或按上面步骤启动带 HTTPS 的新版程序；停车或桌面上检查音乐库，再手动点 A/B/C，按 [P02–P04、P06、P10](docs/tesla-pilot.md) 对照声音和绝对时间。确认实际输出格式、码率、定位误差及是否真的命中缓存，未确认时不要记为通过。测试页不提交收听统计。刷新续播、事件时间线和 Media Session 控制见下节。

### M0-06 续播与观测

- 维护者桌面真实试听（Mac，1200×755）：A 在 71 秒暂停，刷新后恢复 71 秒，点击继续至 `playing` 约 0.6 秒，听感正常，未量化声音误差。手动定位到 214 秒后切入后台，A 在 223 秒自然结束，约 0.7 秒后 B 在后台触发 `playing`，返回前台时已播放 19 秒。确认一次真实后台跨曲，不等同于 Tesla 连续两次自然跨曲。Mac 媒体键另经手动确认正常；本段报告未捕获系统动作，不能据此判定逐键回调。

- 真实试听：执行 `source .local/env && make preview`，选一首熟悉的长曲，在约 1:10 暂停，记住声音位置。用 ⌘R **刷新同一标签页**，确认队列、位置和循环设置保留，不自动播放。不要点「重新选曲」，点一次「继续」，对比实际声音（目标误差 ≤2 秒）。关闭整个临时预览会清理数据；隔次用车要在稳定 HTTPS 来源上另测。
- 展开「播放事件与系统控制」，区分已注册与收到的动作。测试隐藏期间自然跨曲后返回，点击「复制脱敏报告」。重置队列会停止播放并清除本地样本和时间线，不撤销设备授权。
- `SC_DEMO=1 GOFLAGS=-p=1 make check`、`go test -count=1 -race ./...`、`go vet -tags embedui ./...`、`go mod verify` 通过。桌面 Chrome 使用静音样本验证 B 曲暂停刷新、无自动媒体请求、一次继续（界面绝对秒数差 ≤2 秒）、另开标签页恢复、原生定位、重置与解绑清理。注入拒播、缺少存储或部分控制、丢失暂停事件和剪贴板替身，验证降级、状态校准与报告字段。Go 测试以新客户端模拟重启，验证相同配置可恢复、不同配置或篡改样本不可恢复。
- 可见演示额外验证：桌面 Chrome 真正切到另一标签页，隐藏期间三首短样本依次触发 `ended → playing → ended → playing → ended`，返回前队列已结束。演示截图 `web/test-results/demo/10-restored.png`、`11-timeline.png`、`12-background.png`。Playwright 默认强制页面焦点，预览与演示用版本相关的 CDP 会话关闭该模拟；升级 Playwright 时需复核。此检查不代表 Tesla 实车或真实声音位置通过。P05–P11 仍待实车验证。

### M0-07 双架构 CI 通过（未发布）

- 已选个人公开源码仓库、Linux Compose 与宿主 Nginx / Caddy。见 [部署说明](README.md)、[镜像](Dockerfile)、[Compose](compose.yaml) 和 [交付工作流](.github/workflows/delivery.yml)。默认不发布。维护者已确认公开仓库 [zywang04/subsonic-car](https://github.com/zywang04/subsonic-car)、Apache-2.0 许可证和首次推送范围。确认镜像发布后才启用 `SC_PUBLISH=true`。
- 已通过 `SC_DEMO=1 GOFLAGS=-p=1 make check`、`go test -count=1 -race ./...`、容器标签测试与 vet、`go mod verify`、`python3 -B -m unittest discover -s deploy`、actionlint v1.7.9、Compose YAML 静态检查。临时精简源码目录中使用本机工具链交叉编译出 Linux amd64 与 arm64 静态 ELF。另用一次性脚本复用 [smoke.py](deploy/smoke.py) 的 HTTPS 校验逻辑，在隔离目录中启动原生程序三次，验证配对、重启保留及撤销后重启仍失效。
- [GitHub Actions · be4ab9e](https://github.com/zywang04/subsonic-car/actions/runs/52461865156) 通过工程回归、Compose 解析、amd64 / arm64 原生镜像构建与容器测试：非 root、只读根文件系统、健康检查、临时 HTTPS 配对、保留命名卷重建及撤销后再重建。本机未运行 Docker。前两轮 CI 暴露刷新时序问题，测试现先确认 IndexedDB 提交再刷新，不保证立即刷新时未完成的写入不会丢失。
- 发布及匿名检查按预期跳过。已授权发布 `v0.1.0-alpha.1`，发布后需确认包公开、匿名拉取两架构并按摘要复测配对撤销；服务器实测反代、密钥挂载、音频及升级回退。

### 历史检查

M0-02 检查：无 `web/dist` 时 Go 可独立编译；干净副本中 `make setup`、`make check`、`go test -race ./...` 均通过。临时上游测试覆盖代理路径、404、Range 与 206。探针和真实构建资源用 `httptest` 验证，未启停维护者的常驻后端。

M0-02 本机联调：桌面 Chrome（960×540）通过临时 Vite 加载诊断页，访问维护者启动的 Go 后端。`/healthz`、`/readyz` 返回预期的 200 JSON，`/api/missing`、`/media/missing` 返回纯文本 404，均与直连结果一致。此次未连接 Navidrome，未验证真实音频流。

M0-01 检查：`npm run build` 通过，桌面 Chrome 3 个测试通过，覆盖四种窗口宽高、模拟页面隐藏与恢复、缺少可选接口的降级。只检测接口存在和格式提示，不证明媒体解码、持久存储、后台切歌或车机适配通过。

- 已确认 Homebrew 安装的 Go 可用（`/opt/homebrew/bin/go`，`go1.27.5 darwin/arm64`）。本地开发、构建和测试无需 Docker 或 OrbStack。
- 实车验证前由维护者准备 HTTPS 域名、可达的 Navidrome、播放器密钥和有权使用的 FLAC/OGG 样本。真实配置只保留在部署环境，不发到聊天或仓库。
- 已完成：需求访谈、协议调研、五份文档与本地 Git 初始化。原计划保留为[历史快照](docs/archive/initial-plan.md)。
