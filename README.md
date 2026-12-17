# CageX

本机浏览器里的 Linux 工作空间。一个 Go 启动器负责生成配置、校验网络参数、构建镜像和启动桌面。按项目使用不同实例，每个实例有独立的用户卷、桌面端口和网络配置。

**[下载 v0.2.5 预览版](https://github.com/3164481170/CageX/tree/main/packages/v0.2.5)** · [安装与排错](#首次部署) · [安全边界](#安全边界) · [从源码构建](#从源码构建)

| 系统 | Intel / AMD 64 位 | ARM64 | 解压后运行 |
|---|---|---|---|
| Windows | [x64](https://github.com/3164481170/CageX/archive/refs/heads/launcher-v0.2.5-windows-amd64.zip) | [ARM64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/CageX-0.2.5-windows-arm64.zip) | 双击 Start.bat |
| macOS | [Intel](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/CageX-0.2.5-darwin-amd64.zip) | [Apple 芯片](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/CageX-0.2.5-darwin-arm64.zip) | 双击 Start.command |
| Linux | [x64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/CageX-0.2.5-linux-amd64.zip) | [ARM64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/CageX-0.2.5-linux-arm64.zip) | 终端运行 `./CageX` |

发布包内嵌部署文件，无需本机安装 Go、Python 或 Git。首次启动需要网络，软件和镜像由本机下载。预览版没有代码签名或 Apple 公证，Windows x64 的 GitHub 分支压缩包请核对包内的文件校验清单。其他平台及 packages 目录中的 ZIP 请核对 [SHA256SUMS](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.2.5/SHA256SUMS)。若系统阻止运行，请遵循本机安全策略，或审阅源码后自行编译。

**[Windows x64 基础离线 ZIP](https://github.com/3164481170/CageX/archive/refs/heads/offline-v0.2.5-windows-amd64.zip)** · 含基础桌面与网关，约 455 MB。完整解压后运行 Start.bat，选择基础版和新的实例名。需要预装 Docker，不含 Claude 软件。需要完整版的用户请使用上表的小启动器，可在联网电脑上点击“生成离线包”。

## v0.2.5 出口时区和 Claude API 诊断

**已有 Windows x64 工作空间**请保存工作，在旧管理页点 **停止**，退出旧启动器。解压 [Windows x64 更新包](https://github.com/3164481170/CageX/archive/refs/heads/launcher-v0.2.5-windows-amd64.zip)，只替换原来 `Start.bat` 旁的 `CageX.exe`。保留原来的 `offline` 文件夹、个人卷和镜像。

1. 双击原来的 `Start.bat`，确认版本为 **v0.2.5**。填原实例名，核对回填的端口和版本，桌面代理留空以沿用已保存的节点。
2. 在 **桌面时区** 选择 **自动跟随代理出口**，点击 **保存设置**，再点 **一键部署 / 启动**。新实例可直接选时区后启动。无需重建已有镜像。
3. 看运行记录中的桌面时区。需要排查网络时，点 **检测 Claude API 连通性**，等最后一行结论出现。也可在桌面浏览器里重新打开 [ISPing](https://isping.me/claude) 对比。

### 时区设置

默认保持 UTC。选择自动模式后，桌面每次启动时通过已配置的网络向 `https://ipinfo.io/timezone` 查询一次。该服务会看到出口 IP。CageX 用系统时区库验证返回值，查询失败时提示并使用 UTC，不会阻止桌面启动。运行中换出口需要停止再启动。也可以固定选择东京等时区，不发定位请求。设置只影响桌面会话和从中打开的应用，不改宿主机时钟。

### 如何看检测结果

检测只在点击时运行。它用同一个已保存的代理分别测试独立网关和桌面，向 `https://api.anthropic.com/v1/models` 发送不带 API 密钥的请求。桌面未收到响应时还会用 IPv4 重试，并用 `https://example.com/` 对照。最后启动临时 Chromium，按 ISPing 的目标顺序跨站请求 API 图标和首页，每次最多 6 秒。临时浏览器使用独立配置，页面来源、扩展和缓存可能与原浏览器不同。

| 检测结果 | 含义 |
|---|---|
| 独立节点收到鉴权提示，桌面连接失败 | 优先检查桌面 DNS、转发路径或 TLS。两次请求的客户端和域名解析路径有区别。 |
| 桌面 API 返回 401 | 未带密钥时的预期响应，表明 API 已应答。不能据此确认账号可用。 |
| 桌面返回 401，浏览器探测失败 | 检查浏览器跨站限制、图标或首页响应以及超时。 |
| 仅 IPv4 重试成功 | 复测以区分双栈路径问题和偶发超时。 |
| 普通 HTTPS 和 API 都失败 | 先看运行记录中的失败阶段，再检查 Docker 网络、节点及 DNS。 |

## v0.2.4 桌面 DNS 修复

旧版桌面可能通过 Docker 内置 DNS 解析域名，即使网页访问走代理，域名查询仍可能交给宿主机。新版把桌面系统的 DNS 查询交给同一实例内的网关，由网关通过已配置的代理访问加密 DNS 服务。启动器会自动升级旧版生成的标准配置，保留节点参数。手动改过的网关配置不会自动覆盖。

自检使用本地测试域名，验证网关能回答 A 和 AAAA 查询。它无法证明外部网络可用，也不能保证检测网站显示某个地区。使用域名作为代理服务器地址时，网关可能先用本机 DNS 查找该服务器。应用自带的加密 DNS、浏览器扩展和宿主机下载也不在自检范围内。

## v0.2.3 沙箱修复

修复 Claude Desktop 和 Chromium 在标准 Docker 环境中创建沙箱时退出或窗口空白的问题。升级时请保存工作，在旧管理页点击 **停止**，关闭旧启动器后替换启动程序。使用原实例名重新启动，让 Docker 创建采用新配置的容器。无需删除个人卷、清空缓存或重建已有镜像。

![Claude for Linux 欢迎页，来自 Linux x64 临时测试容器](docs/claude-linux.png)

## 桌面图标

![完整版桌面实测，左侧有图形编程、个人文件和帮助等快捷入口](docs/desktop.png)

打开桌面后，**单击**左边的图标即可。无需输入 Linux 命令。

| 想做什么 | 点击哪个图标 |
|---|---|
| 使用图形界面编程 | 左上角的 **Claude Code**，调用官方客户端的 Code 入口 |
| 打开 Claude 桌面应用 | **Claude** |
| 找到项目文件 | **我的项目**，对应 `/home/cage/Projects` |
| 上网或管理文件 | **浏览器** 或 **个人文件** |
| 在命令行中运行 Claude Code | **Code 命令行** |
| 查看桌面操作说明 | **使用帮助** |

应用图标按安装情况显示。基础版没有 Claude 相关图标。图标能启动程序，但容器安全策略仍可能阻止图形应用打开，具体请看下方兼容性说明。桌面图标栏只提供快捷入口，文件请存到“我的项目”。

## 基础离线包提示缺少 runtime.tar

Windows x64 可下载 [运行库及补齐工具](https://github.com/3164481170/CageX/archive/refs/heads/addon-v0.2.1-windows-amd64.zip)。适用于 v0.2.1 至 v0.2.5。

已下载 v0.2.0 的 Windows x64 基础离线包时，请关闭旧启动器，解压新版同平台小包，将其中的 `CageX.exe` 复制到旧包的 `Start.bat` 旁，替换旧文件，保留 `offline` 文件夹。原包的校验清单仅对应旧版文件，请按上方 SHA256SUMS 核对新版 ZIP。

- 希望沿用原来的完整版实例时，启动新版，输入原名称，核对回填的版本和端口，保留已保存的代理，勾选 **允许联网补齐** 后点击启动。程序会把可用的离线文件复制到本机缓存，并下载缺失或损坏的文件。完好的基础包补齐完整版最多再下载约 383 MB。请预留本机缓存空间。
- 希望纯离线安装时，请准备完整离线目录，或用**新实例名**和空闲端口创建基础版。基础版没有 Claude Desktop 和 Claude Code。
- v0.2.5 继续使用 0.2.0 的镜像、缓存和组件校验清单。

## Claude Desktop 图形兼容性

完整版使用官方 Linux 客户端。打开桌面后点左上角的 **Claude Code**。首次使用会先显示 Claude for Linux，点击 **Get started** 进入登录页。登录后再打开 Code，如需选择项目，可使用 /home/cage/Projects。

管理页的 **启动并检测 Claude Desktop** 会检查窗口和同一客户端的渲染进程。连续检测通过表示图形进程正在运行，不能证明网络、账号或具体页面正常。若提示未检测到渲染进程，先确认已停止旧实例并用新版重新启动。若仍有命名空间错误，检查 Docker Desktop 的 Linux 容器、WSL 2 和组织策略。若窗口显示网络或证书错误，请检查桌面运行代理、出口与本机信任链，无需重复下载。

测试环境为 Linux x64、rootless Docker 29.9.2。临时桌面用云端受管网络和仅用于该测试的 CA 验证到了官方登录页。测试证书和网络配置不随启动器分发。未验证 Windows、macOS、ARM64 实机、用户节点、登录后 Code 会话或账号可用性。

## 从旧版升级

如果 v0.1.0 卡在 Chromium 或其他 APT 下载记录，先在旧终端按 Ctrl+C，确认旧构建停止。解压新版到新目录，启动后沿用原实例名，已保存的桌面代理留空，点击启动。不要删除 Docker 卷。旧版中途下载的 APT 文件不能迁移。升级运行中的桌面前请保存工作并停止旧实例。

## 首次部署

1. 启动 [Docker Desktop](https://www.docker.com/products/docker-desktop/) 或本地 Docker Engine。需要 Linux 容器、Compose v2.24+、BuildKit 和可用的 /dev/net/tun。建议给 Docker 至少 6 GB 内存、15 GB 可用磁盘。Windows 使用 WSL 2 后端。
2. 解压对应平台的 ZIP，运行上表入口。管理页自动打开；若未打开，请用浏览器打开终端输出的完整本机链接。管理期间保留终端。
3. 填写实例名和空闲端口。默认使用 main 和 6080。**完整版**在基础桌面上安装 Claude Desktop 和 Claude Code，**基础版**包含 Chromium、终端、Git、SSH 客户端及中文字体。首次调试可先选基础版。
4. 首次创建需要填写你有权使用的桌面运行代理。x64 可先点 **检测下载源**，再点 **一键部署 / 启动**。下载有独立的 HTTP 代理选项，桌面 VLESS 链接不会被发送给下载站。下载完毕后请保持终端和页面打开至安装完成。
5. 就绪后复制桌面密码，点击 **打开桌面**，在 noVNC 提示框输入密码。进入桌面后，单击“我的项目”浏览工作目录。完整版可单击左上角的 Claude Code 尝试打开图形编程页面。账号和订阅自备。

下次只需填原实例名，代理留空后点击启动。**查状态**会显示运行状态，健康时可以取回密码。关闭管理页或启动器不影响容器。停止前请保存编辑中的内容，**停止**会移除实例容器及网络并保留个人卷。**重建镜像**会复用可用缓存并重启，请先备份文件。新镜像供同版本同模式实例共用。请勿同时运行多个启动器操作同一实例。

## 下载、续传和离线安装

按 Docker 服务端架构选择安装方式。Windows 普通 Intel / AMD 电脑使用 x64。此版本 ARM64 保留本地构建，给 APT 和 npm 增加 BuildKit 缓存及超时。下表的预构建、图形下载进度和生成离线包面向 x64。

| x64 内容 | 下载量（十进制 MB） | 来源 |
|---|---:|---|
| 基础桌面及网关，27 个分片 | 450.6 | [预构建分支](https://github.com/3164481170/CageX/tree/2be3f80cf7a7a15845526562d0e9236a1a7d9a3d) |
| 补充 Linux 运行库 | 21.9 | 同上 |
| Claude Desktop 19.28495.1 | 200.2 | downloads.claude.ai |
| Claude Code 2.1.351 | 161.0 | registry.npmjs.org |
| **完整版共计** | **833.6** | 已有镜像和缓存可减少实际传输 |

- 下载代理留空时使用 Go 默认 HTTP 环境变量和本机网络。需要指定代理时填本机 HTTP 或混合端口（例如 7890），也可填私有 IPv4:端口。该项仅用于本次操作。预检读取相关源站的首字节。代理可达不代表桌面网关可用。
- 进度含已校验的缓存，速度和剩余时间基于当前文件的传输速率估算，不包括解压及安装。若连续 40 秒没有收到数据则中断该次传输，单文件失败后最多重试 3 次。一次任务超时上限 6 小时。暂停后再次点击相同按钮。支持 Range 的服务器可以从断点继续，否则重下当前文件。SHA-256 不符时不会导入。
- 在联网的 x64 电脑上选择桌面版本，点 **生成离线包**。程序会把启动器、README、许可和已校验的文件写到用户主目录下的 CageX-Offline-0.2.5-base 或 CageX-Offline-0.2.5-full。无需先启动 Docker 或填写桌面代理。导出时会优先复用本机已校验的下载缓存。请仅自用并遵守第三方许可，勿公开分发包含专有软件的完整版。
- 复制整个目录到同系统同架构的目标机，使用其中的启动器，按导出时的版本安装。离线安装要求 Docker 已就绪，使用默认本地 Docker 构建器。默认在离线文件缺失或损坏时停止并报告文件名。勾选允许联网补齐后可下载缺失文件。首次创建仍需配置运行代理，使用在线服务需要联网。
- x64 版本固定了镜像和组件版本。重建会复用同一清单，更新组件需要新版清单。校验表在 [assets.json](assets.json)。本地应用配置目录的 cache 子目录不含个人卷，清理会使未完成的下载丢失。

## 网络和存储

桌面可使用本机混合端口、私有 IPv4:端口（运行时使用 SOCKS5），或 VLESS Reality TCP 链接，支持可选 XTLS Vision。ARM64 本地构建使用 Docker 的网络及混合端口的 HTTP 服务，VLESS 仅在桌面运行时使用。

sing-box 网关和桌面共享网络命名空间。网关拥有 NET_ADMIN 和 TUN，桌面按普通用户运行。网关配置仅有一个代理出站。离线校验仅检查语法，容器健康仅表示网卡及桌面服务就绪，两者都不能证明出口可用或系统永不直连。使用本机代理时，请确认容器能连接该服务；不要将未经认证的端口暴露到公网。

- 实例使用独立 Compose 项目 `cagex-实例名`，用户卷为 `cagex-实例名_home`。例如 main 对应 `cagex-main_home`。仅 /home/cage 内的文件持久化。不要用带 -v 的 down 或清理卷功能删除有用的数据。
- 更换代理、模式或端口时，请先停止该实例，填写名称、端口及版本，点击 **保存设置** 后再启动。代理留空会保留原值。创建第二个实例时请选择不同的名称和端口。不会自动复制其他实例的项目或登录状态。
- 配置位于 Windows 的 `%AppData%\CageX`、macOS 的 `~/Library/Application Support/CageX` 或 Linux 的 `$XDG_CONFIG_HOME/CageX`（默认 ~/.config/CageX）。具体位置见终端。

## 安全边界

- 管理页、桌面端口仅发布到本机回环地址。管理页使用随机会话令牌，桌面使用随机 8 字符 VNC 密码。仅适用于可信个人电脑，不要通过反向代理或端口转发公开。不要分享管理链接、日志中的敏感信息或实例目录。
- 本地 state.json 含桌面密码，gateway.json 可能包含节点凭据，均为明文。Unix 下使用私有目录和 0600 文件权限。拥有本机账户或 Docker 管理权限的人可以读取凭据。建议使用磁盘加密。
- 不挂载宿主机目录、SSH 私钥或 Docker 套接字，不自动授予宿主机命令执行权限。暂未提供 HostRun、自动备份回滚或旧环境迁移。请自行备份重要数据。
- 遵守服务提供方的地区、账号及网络使用规则。项目不承诺账号安全、可用性或风控结果。未实现设备指纹伪造。
- 容器有独立用户空间，但不适合运行不可信程序。v0.2.5 仅为 workbench 使用基于 Moby 的 seccomp 配置，增加 4 条精确的命名空间参数规则，同时设置 no-new-privileges，保留 Chromium 和 Electron 沙箱。规则对该桌面内所有进程生效，会增加可访问的内核功能。请保持系统更新。若组织要求使用指定策略，请先与管理员确认。网关规则不变，请勿添加特权或关闭沙箱。

## 故障排查

| 现象 | 检查内容 |
|---|---|
| 管理页显示连接中断 | 重新运行启动器，从新链接进入 |
| 网关校验失败 | 检查节点协议、公钥与端口，ARM64 另查 GHCR 可达性 |
| 镜像构建失败 | 查看终端的第一条错误。x64 检查本地 Docker 构建器、磁盘空间和分片完整性，ARM64 确认 Docker Hub、Debian、Anthropic 和 npm 软件源可达；企业网络需正确配置信任链，不要关闭证书校验 |
| 容器未就绪 | 运行 `docker ps -a --filter label=com.docker.compose.project=cagex-main` 和 `docker logs <容器名>` |
| Linux 解压后不可执行 | 验证校验和后，在解压目录执行 `chmod u+x CageX` |

## 从源码构建

需要 Go 1.23+。发布脚本另需 Python 3.10+。启动器只使用 Go 标准库。

```sh
go test ./...
go vet ./...
go build -o CageX .
python3 scripts/package.py
```

运行 `CX_DOCKER=1 go test -run TestDocker -v` 可在本地测试 Docker 启动、桌面窗口、受沙箱保护的 Chromium 执行 JavaScript、状态、HTTP 访问与停止。测试使用端口 39842 和虚构代理，不访问私人节点。桌面测试与代理实际出网验证分开。跨平台交叉编译不代表已在各系统实机验证。

## 许可

CageX 是独立编写的实现，功能思路参考 [GoldCage](https://github.com/jidouqie/goldcage)。仓库未引入其源码、文档或美术素材。CageX 自有代码采用 [MIT](LICENSE)。[预构建镜像来源和许可](https://github.com/3164481170/CageX/tree/prebuilt-v0.2.0-amd64)。Debian、Docker、sing-box、TigerVNC、noVNC、Chromium 和 Claude 等第三方组件在部署时获取，各自的许可证及服务条款独立适用。本项目与 Anthropic 无官方关联。

内置的 [Moby seccomp 基准配置](https://github.com/moby/profiles/blob/8c7b0d245fcc96dcb12ded02e1c2a976933cda90/seccomp/default.json) 遵循 Apache-2.0 许可。变更说明和许可见 bundle/security。
