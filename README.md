# CageX v0.2.1 · Windows x64 完整版补丁

适用于已有 CageX 基础离线包，在下载 runtime.tar 时连接中断的用户。本包已包含 runtime.tar 和下载工具，无需通过 raw.githubusercontent.com 获取文件。不含账号、代理配置或 Claude 专有软件。

## 使用步骤

1. 把 ZIP 完整解压到可写目录，预留至少 400 MB。不要在压缩包内直接运行。
2. 双击 Prepare.bat。工具从 downloads.claude.ai 和 registry.npmjs.org 下载桌面客户端及命令行安装包，合计约 361 MB，按清单校验 SHA-256。无需管理员权限。若中断可再运行，续传取决于源站是否支持 Range。
3. 显示三个文件校验通过后，把本目录中的 offline 文件夹复制到原来 CageX.exe 旁边，合并同名文件夹，保留原有 27 个基础分片。最终应有 offline/full/runtime.tar、offline/full/desktop.deb 和 offline/full/cli.tgz。
4. 用原来的 Start.bat 启动，沿用已有完整版实例，取消勾选“允许联网补齐”，点击“一键部署 / 启动”。

也可以跳过 Prepare.bat，直接合并 offline 文件夹，然后在 v0.2.1 的完整版管理页勾选“允许联网补齐”，由 CageX 下载其余文件。需要时可在“下载代理”填写本机 HTTP 或混合端口。

本补丁只解决安装文件下载问题。Claude Desktop 图形界面仍受 Docker 沙箱兼容性影响。完成下载后请仅供个人使用，不要把第三方安装包回传到公开仓库。

## 校验和许可

SHA256SUMS 记录本包的文件摘要。official-download/assets.json 记录三个目标文件的版本地址、大小和摘要。下载工具使用 [CageX v0.2.1](https://github.com/3164481170/CageX/tree/v0.2.1) 的下载逻辑，仅访问清单中两个官方分发地址及其 HTTPS 重定向。Prepare.exe 未签名。可用 Go 1.23+ 在 official-download 目录自行编译。

```bat
go build -trimpath -buildvcs=false -ldflags="-s -w" -o ..\Prepare.exe .
```

CageX 代码采用 MIT 许可。runtime.tar 为 Debian 的运行库包，各组件保留原许可，见各 deb 包中的 /usr/share/doc/*/copyright。对应源码可参照 sources.tsv 中的版本和 [Debian 归档](https://snapshot.debian.org/) 获取。Claude 软件使用受 Anthropic 条款约束。
