# CageX 0.2.0 · Linux amd64 基础镜像

此分支独立保存预构建数据，包含 Debian 基础桌面、网络网关以及可选的 Debian 运行库。主分支的启动器会按 SHA-256 自动校验分片并按文件名顺序导入。没有用户数据、节点、Claude 软件或账号。

构建时使用 Dockerfile 的 CX_MODE=base，平台 linux/amd64。将镜像标记为 cagex-workbench:0.2.0-base。网关使用 ghcr.io/sagernet/sing-box@sha256:50b11435f399d25940b5e78abd313a0b6b5a53a7e2ad0394180c8bdef1fa742f，标记为 cagex-gateway:1.14.9。使用 docker save 导出两张镜像并用 xz -2 压缩，每段 16 MiB。runtime.tar 为 Debian APT 在该环境下为 libnotify4、libsecret-1-0、libpipewire-0.3-0、xdg-desktop-portal、xdg-desktop-portal-gtk、libglib2.0-bin 下载的依赖包。

本分支 LICENSE 仅覆盖 CageX 自有代码。第三方材料保留各自的版权和许可。

* [Debian 13](https://www.debian.org/releases/trixie/) 及 Chromium、TigerVNC、noVNC、Openbox、LXPanel 等发行版组件的许可声明在 /usr/share/doc/*/copyright。可通过 [Debian 源码库](https://sources.debian.org/) 或 [Debian 归档](https://snapshot.debian.org/) 按软件包与版本下载对应源码。另见 sources.tsv。
* [sing-box 1.14.9](https://github.com/SagerNet/sing-box/tree/v1.14.9) 采用 GPL-3.0 或更高版本。[许可证](https://github.com/SagerNet/sing-box/blob/v1.14.9/LICENSE) · [对应源码与构建文件](https://github.com/SagerNet/sing-box/archive/refs/tags/v1.14.9.tar.gz) · [Alpine Linux 软件包及源码](https://pkgs.alpinelinux.org/)。
