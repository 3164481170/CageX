# CageX

本机浏览器里的 Linux 工作空间。一个 Go 启动器负责生成配置、校验网络参数、构建镜像和启动桌面。按项目使用不同实例，每个实例有独立的用户卷、桌面端口和网络配置。

**[下载 v0.1.0 预览版](https://github.com/3164481170/CageX/tree/main/packages/v0.1.0)** · [安装与排错](#首次部署) · [安全边界](#安全边界) · [从源码构建](#从源码构建)

| 系统 | Intel / AMD 64 位 | ARM64 | 解压后运行 |
|---|---|---|---|
| Windows | [x64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-windows-amd64.zip) | [ARM64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-windows-arm64.zip) | 双击 Start.bat |
| macOS | [Intel](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-darwin-amd64.zip) | [Apple 芯片](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-darwin-arm64.zip) | 双击 Start.command |
| Linux | [x64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-linux-amd64.zip) | [ARM64](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/CageX-0.1.0-linux-arm64.zip) | 终端运行 `./CageX` |

发布包内嵌部署文件，无需本机安装 Go、Python 或 Git。首次启动需要网络，软件和镜像由本机下载。预览版没有代码签名或 Apple 公证，请先核对 [SHA256SUMS](https://raw.githubusercontent.com/3164481170/CageX/main/packages/v0.1.0/SHA256SUMS)。若系统阻止运行，请遵循本机安全策略，或审阅源码后自行编译。

## 首次部署

1. 启动 [Docker Desktop](https://www.docker.com/products/docker-desktop/) 或本地 Docker Engine。需要 Linux 容器、Compose v2.24+、BuildKit 和可用的 /dev/net/tun。建议给 Docker 至少 6 GB 内存、15 GB 可用磁盘。Windows 使用 WSL 2 后端。
2. 解压对应平台的 ZIP，运行上表入口。管理页自动打开；若未打开，请用浏览器打开终端输出的完整本机链接。管理期间保留终端。
3. 填写实例名和空闲端口。默认使用 main 和 6080。**完整版**在基础桌面上安装 Claude Desktop 和 Claude Code，**基础版**包含 Chromium、终端、Git、SSH 客户端及中文字体。首次调试可先选基础版。
4. 在密码输入框填写自己有权使用的代理，点击 **一键部署 / 启动**。终端显示构建进度。请勿在构建期间关闭程序。
5. 就绪后复制桌面密码，点击 **打开桌面**，在 noVNC 提示框输入密码。终端默认位于个人卷中的 ~/Projects。完整版可输入 `claude`，通过应用菜单打开桌面应用，按官方流程登录。账号和订阅自备。

下次只需填原实例名，代理留空后点击启动。**查状态**会显示运行状态，健康时可以取回密码。关闭管理页或启动器不影响容器。停止前请保存编辑中的内容，**停止**会移除实例容器及网络并保留个人卷。**重建镜像**会重新下载软件并重启，请先备份文件。新镜像供同版本同模式实例共用。请勿同时运行多个启动器操作同一实例。

## 网络和存储

| 输入 | 桌面运行期间 | 构建期间 |
|---|---|---|
| 本机混合端口，如 7890 | SOCKS5 | 同端口 HTTP 代理 |
| 私有 IPv4 与端口，如 192.168.1.20:7890 | 局域网 SOCKS5 | 同端口 HTTP 代理 |
| VLESS 链接 | 支持 Reality、TCP、可选 XTLS Vision | 依赖 Docker 自身的网络 |

sing-box 网关和桌面共享网络命名空间。网关拥有 NET_ADMIN 和 TUN，桌面按普通用户运行。网关配置仅有一个代理出站。离线校验仅检查语法，容器健康仅表示网卡及桌面服务就绪，两者都不能证明出口可用或系统永不直连。镜像拉取始终由 Docker 自己完成。使用本机代理时，请确认容器能连接该服务；不要将未经认证的端口暴露到公网。

- 实例使用独立 Compose 项目 `cagex-实例名`，用户卷为 `cagex-实例名_home`。例如 main 对应 `cagex-main_home`。仅 /home/cage 内的文件持久化。不要用带 -v 的 down 或清理卷功能删除有用的数据。
- 更换代理、模式或端口时，请先停止该实例，填写名称、端口及版本，点击 **保存设置** 后再启动。代理留空会保留原值。创建第二个实例时请选择不同的名称和端口。不会自动复制其他实例的项目或登录状态。
- 配置位于 Windows 的 `%AppData%\CageX`、macOS 的 `~/Library/Application Support/CageX` 或 Linux 的 `$XDG_CONFIG_HOME/CageX`（默认 ~/.config/CageX）。具体位置见终端。

## 安全边界

- 管理页、桌面端口仅发布到本机回环地址。管理页使用随机会话令牌，桌面使用随机 8 字符 VNC 密码。仅适用于可信个人电脑，不要通过反向代理或端口转发公开。不要分享管理链接、日志中的敏感信息或实例目录。
- 本地 state.json 含桌面密码，gateway.json 可能包含节点凭据，均为明文。Unix 下使用私有目录和 0600 文件权限。拥有本机账户或 Docker 管理权限的人可以读取凭据。建议使用磁盘加密。
- 不挂载宿主机目录、SSH 私钥或 Docker 套接字，不自动授予宿主机命令执行权限。暂未提供 HostRun、自动备份回滚或旧环境迁移。请自行备份重要数据。
- 遵守服务提供方的地区、账号及网络使用规则。项目不承诺账号安全、可用性或风控结果。未实现设备指纹伪造。
- 容器有独立用户空间，但不适合运行不可信程序。本版不自动关闭浏览器沙箱。如果 Docker 的用户命名空间或安全策略导致 GUI 应用无法打开，请检查兼容性，勿使用特权容器。

## 故障排查

| 现象 | 检查内容 |
|---|---|
| 管理页显示连接中断 | 重新运行启动器，从新链接进入 |
| 网关校验失败 | 检查 GHCR 可达性、节点协议、公钥与端口 |
| 镜像构建失败 | 查看终端的第一条错误。确认 Docker Hub、Debian、Anthropic 和 npm 软件源可达；企业网络需正确配置信任链，不要关闭证书校验 |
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

运行 `CX_DOCKER=1 go test -run TestDocker -v` 可在本地测试 Docker 启动、状态、HTTP 访问与停止。测试使用端口 39842 和虚构代理，不访问私人节点。桌面测试与代理实际出网验证分开。跨平台交叉编译不代表已在各系统实机验证。

## 许可

CageX 是独立编写的实现，功能思路参考 [GoldCage](https://github.com/jidouqie/goldcage)。仓库未引入其源码、文档或美术素材。CageX 自有代码采用 [MIT](LICENSE)。Debian、Docker、sing-box、TigerVNC、noVNC、Chromium 和 Claude 等第三方组件在部署时获取，各自的许可证及服务条款独立适用。本项目与 Anthropic 无官方关联。
