# 技术架构 · Subsonic Car

[需求与验收](PRD.md) · [开发任务](../TODO.md) · [实车验证](tesla-pilot.md)

这是目标架构，实际落地进度以任务表和代码为准。技术策略中的阈值为初值，按 M0 证据修订。历史调研及更多协议链接见[访谈快照](archive/initial-plan.md)。

## 1. 运行模式与信任边界

**本地开发不依赖 Docker，Docker 仅作为部署与交付方式。** 本地运行与发布镜像共用 Go 业务代码、同源 API 和认证规则，区别仅在静态资源来源、监听地址和运行配置。

### 本地开发与集成

| 场景 | 入口与数据路径 |
|---|---|
| 前端单独开发 | Vite 提供热更新。诊断页和使用模拟数据的测试不要求启动 Go 或连接真实曲库。 |
| 前后端联调 | 浏览器访问 `localhost:5173`，Vite 将相对路径 `/api/*`、`/media/*` 代理到 `127.0.0.1:8080`。维护者单独启停原生 Go 后端。代理保留媒体 Range、响应状态与流式传输。 |
| 临时预览 | `make preview` 构建前端，以 `embedui` 运行独立的 `cmd/preview`。只监听随机回环端口，使用临时设备库和内存生成的单次 TLS 密钥。仅本次 Playwright 浏览器信任对应公钥，私有管道预填一次性配对码，用户仍须正常配对。退出后清理临时数据；不运行管理 Socket。 |
| 本地集成验证 | 先构建 Vue 资源，再用 `go:embed` 编译单个本机可执行文件，由 Go 同时提供页面和接口。此模式不需要 Vite 常驻，也不需要容器。 |

开发服务仅监听回环地址。Go 使用 `127.0.0.1`，端口默认 `8080`，开发联调时两个进程共用 `API_PORT` 环境变量。Vite 也代理 `/healthz` 和 `/readyz`，方便从浏览器入口检查后端。启动命令见 [本地交接](../TODO.md#本地交接)。

默认 Go 构建仅提供后端，不读取 `web/dist`。`make build` 用 `embedui` 构建标签编译 `web/embed.go`，把 Vite 生成的首页与 `assets/` 嵌入同一程序。仅根路径和静态资源路径提供页面内容，未知 API 和媒体路径不回退到 HTML。`/healthz` 检查进程存活，`/readyz` 还检查能否读取本地会话存储；两项探针均不依赖上游在线。

`PUBLIC_ORIGIN` 使用浏览器实际访问的来源，不能误填为代理目标。认证联调用受信任的本地 HTTPS 或测试站点，不放宽生产 Cookie 和 Origin 校验。密钥始终由 Go 从仓库外或已忽略的私有文件读取，不注入 `VITE_*`。本地数据目录可配置，自动化测试使用独立临时目录和伪上游。

### 生产部署

```text
Tesla 浏览器：Vue 3 + TypeScript + Vite，Pinia，单个 <audio>
  ├─ IndexedDB：本车队列与进度；本地偏好：主题和置顶
  └─ HTTPS，同源会话 → 独立站点 TLS 反代
                         └─ Go 单进程，容器内 :8080
                            ├─ 内嵌前端、配对与业务接口
                            ├─ /data：授权信息，随容器重建保留
                            └─ 受限媒体代理、Subsonic 适配器
                                 └─ 固定公网 HTTPS 上游 → Navidrome 转码与曲库
```

应用直接服务在域名根路径。额外一段公网传输换取凭据隔离和统一错误处理。网关每小时的流入、流出各约一份音频流量；排查延迟时拆开测两段链路。Go 不运行 FFmpeg、不缓存整首歌曲，不引入外部数据库或运行时 Node 服务。

| 计划位置 | 责任 | 禁止耦合 |
|---|---|---|
| `web/src/` | 页面、组件、浏览器能力、播放引擎、状态、API 与持久化 | 页面不直连 Navidrome，页面卸载不销毁音频引擎 |
| `cmd/subsonic-car/`、`internal/admin/` | 服务启动和本地管理命令 | 只使用本机 Unix socket，不提供 HTTP 管理入口 |
| `internal/config, device, httpapi` | 配置、会话、请求校验、稳定业务响应 | 不接受客户端指定上游或任意 REST 方法 |
| `internal/subsonic`、`internal/httpapi/audio.go`、`web/embed*.go` | 协议适配、流式转发、嵌入前端产物 | 上游认证、地址与原始错误不穿透到浏览器 |
| `tests/`、`deploy/`、`.github/workflows/` | 合成夹具和端到端测试、部署模板、自动检查与发布 | 私人曲库不作为 CI 依赖 |

## 2. 授权与配置（FR-011）

- `PUBLIC_ORIGIN` 为唯一应用来源；`SUBSONIC_BASE_URL` 是固定 HTTPS 上游，保留可选 BaseUrl 路径前缀，不含 `/rest`、用户信息或查询参数。验证 TLS，拒绝跨站重定向和任意代理。M0-06 的 `libraryId` 由 Go 按上游地址和专用密钥生成，不需要手工配置。更换地址或密钥会使旧快照失效；换库或账号时仍应撤销旧设备。
- `SUBSONIC_AUTH=apiKey` 时从只读 `SUBSONIC_API_KEY_FILE` 读取独立播放器密钥，不与其他认证混用。首选用户现有普通账号的专用密钥，以共享收藏。传统 `token` 模式须明确选择用户名与密码文件，按[协议](https://opensubsonic.github.io/docs/api-reference/)每次生成新随机盐，通过标准库生成规定令牌，发送 `u/t/s`。绝不自动回退为明文密码。
- `DATA_DIR` 默认 `.local/data`（目录权限 `0700`）。服务进程独占 bbolt `sessions.db`，CLI 只通过同目录的 `admin.sock`（`0600`）与它通信，不开管理端口。CLI 和后端必须指向同一私有目录；macOS 上目录名过长时改用较短路径。
- 配对码为 8 位数字，5 分钟内单次有效。新码替换旧码，输错 5 次、全部撤销或服务重启均作废。进程只在内存中保存带随机密钥的短码摘要，原值仅向发起命令的 CLI 返回。校验与写入会话串行完成。每分钟同一连接来源最多校验 10 次、全局 40 次；不采信客户端自报的转发 IP，反代后的请求可能共用来源额度。
- 会话使用 `__Host-sc_session; Secure; HttpOnly; SameSite=Strict; Path=/`，不设 Domain。空闲 30 天、绝对 90 天失效。服务端只存随机令牌摘要、独立设备 ID、创建和最近使用时间；最近使用时间至多每分钟落盘一次。CLI 仅列有效设备，可撤销单台或全部。撤销后下一次会话或受保护请求即失效；不依赖音乐库在线。
- `POST /api/pair` 接收字符串字段 `code`，成功时只设置 Cookie，页面再请求 `GET /api/session` 确认设备 ID 与曲库标识。`POST /api/logout` 接收 `{}`，仅撤销本机并清除 Cookie。配对和解绑均校验精确 HTTPS Origin、JSON 类型和 512 字节上限。后续曲库与媒体路由注册到 `internal/httpapi` 的私有路由表，统一检查会话，未注册路径仍返回 404。
- 仅静态外壳、配对和无敏感内容的探针可匿名访问。写操作校验 Origin、内容类型、会话及输入上限。会话、元数据、音频禁止共享缓存。设置 CSP、禁嵌入、`nosniff`、`no-referrer`；前端资源按哈希长缓存，HTML 重新验证。应用和两端反代日志均不保存查询串、凭据、Cookie、搜索词或曲目信息。

## 3. 网关与上游协议（FR-002/003/005/008/009/014）

本地会话、M0 音乐库检查与样本音频已实现，其余为拟定接口。媒体与图片也需会话。固定 `c=subsonic-car`，目标 `v=1.16.1`，元数据 `f=json`。端点拼成 `/rest/<name>.view`，曲目 ID 按不透明字符串处理。只读 GET 兼容由后续协议适配处理；当前不把 API Key 放进 URL。

M0 的检查由已配对用户手动触发。先匿名 GET `getOpenSubsonicExtensions`，确认 `apiKeyAuthentication`、`formPost` v1 后才用表单 POST `ping` 和 `getRandomSongs(size=50)`。缺少前两项时停止并提示，不降级发送密钥。`transcodeOffset` 和 `transcoding` v1 为可选声明，不代表已验证实际转码或定位。整个检查最多 12 秒，每次响应最多 1 MiB，不跟随重定向、不自动重试、不请求媒体。

在单批候选中按 [实车样本](tesla-pilot.md) 优先选 ≥180 秒的 FLAC、第二首 FLAC 和 OGG；不足时以其余有效曲目补位，按 ID 去重。排除目录、视频、缺 ID、缺标题和无有效时长的条目。只返回 `id/title/artist/duration/suffix`、用于验证样本的 `marker` 和能力标记；空批次与连接失败分开显示。后缀不能证明编码或可播放性，样本内容需人工确认。

| 同源接口 | 上游与行为 |
|---|---|
| `POST /api/pair`、`GET /api/session`、`POST /api/logout` | 本地设备会话，不依赖音乐库在线 |
| `GET /api/library/check` | 已授权的 M0 检查。缺配置、认证失败、扩展缺失等返回不同的 `library_*` 业务错误；音乐库拒绝密钥不返回设备 401，不注销设备 |
| `GET /api/playlists`、`GET /api/playlist?id=…` | `getPlaylists`、`getPlaylist`，按需取详情 |
| `GET /api/favorites`、`PUT /api/favorite` | `getStarred2` 仅歌曲，`star` / `unstar`；写入按曲目串行，超时先校准状态 |
| `GET /api/random?size=…` | `getRandomSongs`，默认 40 首，服务端限制批量 |
| `GET /api/search?q=…&offset=…` | `search3` 每页 50 首；实测歌名、歌手、专辑、中文单字。必要时按有限结果取 `getArtist` / `getAlbum` 补全并去重，避免首屏同步整库 |
| `GET /api/song?id=…` | `getSong`，按需校验失效曲目，不串行阻塞每次切歌 |
| `GET /media/cover?id=…&size=…` | `getCoverArt`，尺寸白名单、并发建议 ≤4 |
| `GET /media/audio?id=…&start=…` | M0 只接收已选样本 ID、可选的 `marker` 和非负整数起点（秒），表单 POST `stream(format=mp3,maxBitRate=128)`，不接受任意参数 |
| `POST /api/play-events` | `scrobble`，不叠加另一种计数机制，测试页默认禁用 |

以 [Navidrome 实现说明](https://www.navidrome.org/docs/developers/subsonic-api/) 为依据但以运行时能力为准。0.65+ 优先 `apiKeyAuthentication`，传统服务缺扩展时走已配置的基础模式。先查 HTTP，再查 `subsonic-response.status/error`，HTTP 200 也可能失败。`40/44` 停止凭据重试，`43` 配置冲突，`50` 权限不足，`70` 资源不可用。隔离上游 HTML、XML、JSON 错误，媒体响应不交给错误解码器。业务错误只返回 `code/message/retryable/requestId`，必要时用设备隔离的短时请求状态查询补充媒体错误分类。

## 4. 播放状态与本地数据（FR-001/004–007/009）

M0-06 在同一 HTTPS 来源的 IndexedDB `subsonic-car-m0`（版本 1）中保存一份小队列。核对会话中的 `deviceId` 和 `libraryId` 后才读取。队列按 1–3 首去重样本的实际顺序存储，进度按队列版本及索引关联全曲秒数、循环开关、播完状态、更新时间和最近 60 条事件。首次写入为原子事务，日常写入检查版本，旧页面不将进度写入新队列。重置、解绑及发现授权失效时尽力清理；不支持或写入失败则提示内存模式。正式多来源队列与 `entryId` 迁移留在 M1。

恢复不设置音频源，用户点继续后才请求流。原生定位路径先静音，核对 `seeked` 后才解除静音；偏移流不重复定位。返回前台只核对实际状态，不强制调用播放。Media Session 各项动作分别尝试注册；实际播放后才发布曲名、歌手和全曲位置，退出时清理。诊断只按固定事件名、相对时间、前后台、样本序号、位置和起点生成文字，不直接导出存储对象、异常或曲库信息。

- **生命周期**：已授权 → 待选歌或可继续 → 加载 → 播放 ↔ 暂停；缓冲/重连独立，结束后推进一次或停止。单个 `<audio>` 常驻于页面切换之外，`playing` 才能确认正在播放。每次切源生成请求编号，忽略旧请求、迟到的播放回调和重复结束事件。手动暂停和换曲优先于自动重连。
- **用户手势**：在点击中尽早设置同源 `src` 并调用 `play()`；处理 [拒播](https://developer.mozilla.org/en-US/docs/Web/API/HTMLMediaElement/play)，不丢原进度。没有授权或身份不匹配时不显示旧快照。页面隐藏只尽力保存进度；用媒体事件自然切歌，不依赖后台计时器。
- **车机增强**：检测 [Media Session](https://developer.mozilla.org/en-US/docs/Web/API/MediaSession)，逐项注册播放、暂停、前后曲、定位，失败逐项降级。只更新合法位置和当前元数据，不假定系统按钮一定派发事件。系统音源打断后不抢回。
- **快照**：`entryId` 标识一次入列，`songId` 标识曲目。IndexedDB 中队列带 schema 版本、库标识、队列版本、来源、实际顺序、循环和去重窗口；进度记录带匹配版本、当前条目、全曲绝对秒数和更新时间。顺序变化原子更新；播放中约每 5 秒仅写进度。暂停、换曲、定位完成、页面隐藏和 `pagehide` 尽力落盘。不可用时降级内存并提示。清除数据不保证找回，不调用 `savePlayQueue`。
- **顺序**：洗牌使用 Fisher–Yates 处理副本并保存实际顺序。随心听余量 ≤8 时补元数据，排除已排和最近约 50 首，裁剪旧历史；小库有限放宽，避免无限请求。失效曲目最多连跳 3 个，不绕圈，不把网络错误当删歌。
- **统计**：首次真实播放发 `scrobble(submission=false)`；累计实际听到 `min(歌曲时长的 50%, 240 秒)` 后仅提交一次 `submission=true`。未知长度正常结束才提交。跳过的时长不算，重连不创建新播放实例。按实例去重，不对结果未知的写入盲重试。重播/循环新一轮另计。

## 5. 媒体与弱网（FR-001/007/012）

默认候选 `STREAM_FORMAT=mp3`、`STREAM_MAX_KBPS=128`，对 FLAC 和不同 OGG 编码实测；Opus 仅作为经验证的同码率备选。`canPlayType` 和请求参数都不能证明真实解码或输出码率。检查响应类型、实际音频字节、播放器配置和声音。拒绝静默回退大流量原档。只预取下一首信息及小封面，不创建第二个预播元素。

**M0-05 实现**：Go 只在内存保留最近 96 条入选样本的 ID、时长及能否请求偏移，M0-06 起另为每首入选曲目签发 `marker`，绑定曲库、曲目 ID、时长和偏移许可。网关重启或缓存淘汰后可校验标记恢复路由事实；标记不代替设备 Cookie，不转发给上游。无标记的旧请求仍须命中缓存。检查音乐库不触发媒体请求。已配对设备点播放后发起同源请求；只透传单段 Range 和 If-Range，校验 200/206/416、范围和 MIME，检查可用的 MP3 起始字节。拒绝 FLAC/OGG 原档、异常响应及明显超出剩余时长预算的流（每秒 16,000 字节另加 64 KiB 容差），不透传上游文件名、Cookie 或错误正文。首包和读取空闲超时 20 秒，写入有独立超时；失败保留队列，可手动重试，不自动循环重连。

[`getTranscodeDecision` 的协议](https://opensubsonic.github.io/docs/extensions/transcoding/)要求 JSON 请求体及 URL 认证参数，与当前密钥只能放在表单中的约束冲突。因此 M0 仅展示该扩展声明，不调用决策接口。对声明 `transcodeOffset` 的 FLAC / OGG / OGA 只用 `stream(timeOffset=秒)` 重开 MP3，缓存流也只叠加一次起点。其他情况仅在元素实际 `seekable` 区间内设置 `currentTime`，否则提示从头播放。起点是请求的偏移值，不是对真实声音位置的证明。下表为各类流的长期目标：

| 实际流类型 | 定位策略 | 关键回归 |
|---|---|---|
| 可按字节定位的直放 | 原 URL，原生 `currentTime` 和 Range；透传 `Range/If-Range` 与真实 `200/206/416`、范围、长度、格式、ETag 和时长 | 原文件可能忽略 `timeOffset`，不能用秒数自行推字节 |
| 实时转码 | 探测 [`transcodeOffset`](https://opensubsonic.github.io/docs/extensions/transcodeoffset/) 后按 `stream(timeOffset=秒)` 重开。绝对位置 = 已确认的流起点 + 元素相对时间 | 总长取全曲时长，不重复设置同一偏移，不伪造长度或 206 |
| 具备转码决策扩展且能安全认证 | 仅在凭据可不进 URL 时用 `getTranscodeDecision` 区分直放/转码，转码用 `getTranscodeStream(offset=秒)`；决策失效只重取一次 | 不混用两个偏移参数，不把转码参数下发给网页 |
| 转码缓存或不明确 | 网关结合实际响应头和曲目元数据判定，必要时报告无法确认，由前端改原生定位或提示从头播放 | 支持 Range 不一定是原档，不能只核对进度条。冷、热各测一次 |

网关流式转发，浏览器取消则取消上游；反代关闭音频压缩和响应缓冲，使用空闲超时，不给整首歌设短总超时。无进展约 10 秒才恢复，临时故障建议最多重试 3 次（1/3/8 秒加抖动），`429` 尊重 `Retry-After`，失败保留位置和手动重试。隐藏页恢复时重核实际状态。无法定位时允许用户选择从头播放，但不能标为目标环境续播通过。

## 6. 构建与交付（FR-013）

本地检查以原生构建、自动化测试和嵌入资源验证为准。M0-07 起由 GitHub Actions 承担 Docker 镜像构建、双架构容器启动和健康检查，部署端使用 Docker Compose。

- [多阶段构建](../Dockerfile)：只允许必要源码进入构建上下文。Node 24 锁文件构建 → Go 1.26 `embedui,container` 交叉编译 → 含 CA 证书的 scratch 运行层。仅 `container` 构建在容器内部监听 `0.0.0.0:8080`；原生开发和 `make build` 仍用回环。Linux [Compose](../compose.yaml) 使用 UID/GID 10001、只读根文件系统、`/data/state` 私有目录和只读密钥文件，端口默认发布到 `127.0.0.1:18080`，由宿主 Nginx 或 Caddy 终止 HTTPS。镜像通过内置 `healthcheck` 子命令直连容器回环 `/readyz`。`/healthz` 表示进程存活，`/readyz` 表示本地配置与存储就绪；上游暂时掉线不触发重启风暴。
- PR 只读检查：前端类型、构建、单测；Go 格式、vet、单测和竞态；协议夹具、桌面浏览器与容器启动测试。无凭据的外部 PR 不发布。实车结果单独记录。
- [GitHub Actions](../.github/workflows/delivery.yml) 默认只做检查，仓库变量 `SC_PUBLISH=true` 才允许通过检查的 main 与版本标签 push 发布。工作流使用受限 `GITHUB_TOKEN`、固定 Action 提交、Buildx 双架构。主分支发 `edge` 和提交标签；预发布只发预发布标签，正式 `vX.Y.Z` 才更新版本号与 `latest`。保留镜像摘要与 SBOM，首次确认 GHCR 包为公开并验证匿名拉取。
- 部署示例应覆盖 DNS/TLS、反代、Compose、密钥挂载、授权和撤销、升级与回退。升级前备份 `/data` 和镜像摘要；不兼容迁移回滚须匹配数据卷。源码按 [Apache-2.0](../LICENSE) 公开，镜像发布由维护者另行确认。部署与回退步骤见 [README](../README.md)。
