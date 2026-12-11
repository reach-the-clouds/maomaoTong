#!/usr/bin/env bash
# MaoMaoTong 麒麟/Linux 一键打包脚本（单文件版）
# 用法：把本文件拷到项目根目录（与 go.mod 同级），在麒麟/Linux 终端执行：
#   bash pack-kylin.sh             # 装好依赖并打包（按本机架构自动出 .deb）
#   bash pack-kylin.sh --install   # 打包后直接在本机安装验证
#   bash pack-kylin.sh arm64       # 指定架构（须与本机一致，Wails 不能交叉编）
# 产物：dist/maomaotong_<版本>_<架构>.deb 和 dist/maomaotong-linux-<架构>.tar.gz
set -uo pipefail
cd "$(dirname "$0")"
export PATH="$PATH:/usr/local/go/bin:$HOME/go/bin:/opt/node/bin"

SUDO=""
command -v sudo >/dev/null 2>&1 && SUDO=sudo
log() { echo ""; echo "==== $* ===="; }
die() { echo "错误: $*" >&2; exit 1; }

[ -f go.mod ] || die "当前目录没有 go.mod，请确认脚本放在项目根目录 (maomaoTong/) 再运行"

# ---------- 架构 ----------
ARCH_RAW="$(dpkg --print-architecture 2>/dev/null || uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)   DEB_ARCH=amd64;   NODE_ARCH=x64;          GO_ARCH=amd64 ;;
  aarch64|arm64)  DEB_ARCH=arm64;   NODE_ARCH=arm64;        GO_ARCH=arm64 ;;
  loongarch64)    DEB_ARCH=loong64; NODE_ARCH=loong64;      GO_ARCH=loong64 ;;
  armv7l|armhf)   DEB_ARCH=armhf;   NODE_ARCH=armv7l;       GO_ARCH=arm ;;
  *) die "不支持的架构: $ARCH_RAW" ;;
esac
TARGET_ARCH="${1:-$DEB_ARCH}"
case "$TARGET_ARCH" in --install) TARGET_ARCH="$DEB_ARCH";; esac
[ "$TARGET_ARCH" = "$DEB_ARCH" ] || die "目标架构 $TARGET_ARCH 与本机 $DEB_ARCH 不一致。Wails 依赖 WebKitGTK 原生库不能交叉构建，请在 $TARGET_ARCH 的麒麟机上运行本脚本。"
log "本机架构: $DEB_ARCH (目标: $TARGET_ARCH)"

# ---------- 系统依赖 ----------
command -v apt-get >/dev/null 2>&1 || die "未找到 apt，仅支持麒麟/Ubuntu/Debian 系"
log "安装系统依赖 (apt)"
$SUDO apt-get update -y || echo "apt update 失败，继续尝试用已有索引安装..."
$SUDO apt-get install -y build-essential pkg-config dpkg-dev curl wget tar xz-utils git \
  libgtk-3-dev libglib2.0-dev libayatana-appindicator3-dev || \
$SUDO apt-get install -y build-essential pkg-config dpkg-dev curl wget tar xz-utils git \
  libgtk-3-dev libglib2.0-dev
# WebKitGTK 开发包：麒麟 V10 老版本是 4.0，新版本是 4.1，哪个能装用哪个
if ! $SUDO apt-get install -y libwebkit2gtk-4.0-dev; then
  log "libwebkit2gtk-4.0-dev 不可用，改装 4.1"
  $SUDO apt-get install -y libwebkit2gtk-4.1-dev || die "WebKitGTK 开发包安装失败 (4.0/4.1 都不行)，请检查麒麟软件源"
fi

# ---------- Go（按 go.mod 要求的版本下载官方包，系统源版本通常太低） ----------
go_ok() { command -v go >/dev/null 2>&1 && go version >/dev/null 2>&1; }
if ! go_ok; then
  GO_VER="$(grep -E '^go [0-9]' go.mod | awk '{print $2}')"
  [ -n "$GO_VER" ] || GO_VER="1.22"
  log "安装 Go $GO_VER (linux-$GO_ARCH)"
  cd /tmp
  wget -q "https://go.dev/dl/go${GO_VER}.linux-${GO_ARCH}.tar.gz" -O "go${GO_VER}.tar.gz" \
    || die "Go 下载失败 (离线环境请预装 Go>=${GO_VER} 后重跑，本脚本会自动跳过)"
  $SUDO rm -rf /usr/local/go
  $SUDO tar -C /usr/local -xzf "go${GO_VER}.tar.gz" || die "Go 解压失败"
  cd - >/dev/null
  export PATH="$PATH:/usr/local/go/bin"
fi
go_ok || die "Go 不可用"
log "Go: $(go version)"

# ---------- Node（>=18；低了就下官方包到 /opt/node） ----------
node_ver() { node -v 2>/dev/null | sed 's/v//;s/\..*//' || echo 0; }
if [ "$(node_ver)" -lt 18 ]; then
  log "安装 Node 22 到 /opt/node (linux-$NODE_ARCH)"
  cd /tmp
  wget -q "https://nodejs.org/dist/v22.14.0/node-v22.14.0-linux-${NODE_ARCH}.tar.xz" -O node.tar.xz \
    || die "Node 下载失败 (离线环境请预装 Node>=18 后重跑)"
  $SUDO rm -rf /opt/node && $SUDO mkdir -p /opt/node
  $SUDO tar -xJf node.tar.xz -C /opt/node --strip-components=1 || die "Node 解压失败"
  cd - >/dev/null
  export PATH="/opt/node/bin:$PATH"
fi
log "Node: $(node -v)"

# ---------- Wails CLI（与 go.mod 里 wails 版本对齐） ----------
WAILS_VER="$(grep -E 'wailsapp/wails/v2 v' go.mod | awk '{print $2}' | head -1)"
[ -n "$WAILS_VER" ] || WAILS_VER=latest
if ! command -v wails >/dev/null 2>&1; then
  log "安装 Wails CLI ($WAILS_VER)，首次需要联网拉依赖"
  go env -w GOPROXY=https://goproxy.cn,direct || true
  go install "github.com/wailsapp/wails/v2/cmd/wails@${WAILS_VER}" || die "Wails CLI 安装失败 (多半是网络/代理问题)"
  export PATH="$PATH:$(go env GOPATH)/bin"
fi
log "Wails: $(wails version 2>/dev/null | head -1)"

# ---------- 修 Windows 换行符 + 正式打包 ----------
log "修复脚本换行符并开始打包 ($DEB_ARCH)"
find . -name '*.sh' -exec sed -i 's/\r$//' {} + 2>/dev/null || true
chmod +x scripts/build-linux.sh 2>/dev/null || die "缺少 scripts/build-linux.sh，请确认源码完整拷贝"
bash scripts/build-linux.sh "$DEB_ARCH"

log "打包完成，产物如下"
ls -lh dist/
echo ""
echo "发给同事的文件（只发这一个，不要发源码）："
echo "  dist/maomaotong_*_${DEB_ARCH}.deb"
echo "同事安装: sudo apt install ./maomaotong_*_${DEB_ARCH}.deb"

# ---------- 可选：本机直接安装验证 ----------
case " $* " in
  *" --install "*)
    DEB="$(ls -t dist/*_${DEB_ARCH}.deb | head -1)"
    log "在本机安装验证: $DEB"
    $SUDO apt install -y "./$DEB" || { $SUDO apt -f install -y; $SUDO apt install -y "./$DEB"; }
    echo "安装完成，应用菜单搜索 MaoMaoTong 启动。"
    ;;
esac
