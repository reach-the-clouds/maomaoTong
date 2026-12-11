#!/usr/bin/env bash
# 在麒麟/Linux 上一键构建：maomaotong (.deb 安装包) + tar.gz(免安装版)
# 用法:
#   bash scripts/build-linux.sh                 # 按本机架构构建(麒麟x86_64/ARM/龙芯均自动识别)
#   bash scripts/build-linux.sh amd64           # 指定架构
#   bash scripts/build-linux.sh arm64
#   ARCH=arm64 bash scripts/build-linux.sh
# 说明: Wails 依赖 WebKitGTK 原生库, .deb 必须在本机架构的 Linux/麒麟环境里构建
#       (CI 里用对应架构的 runner 原生构建, 不要在 x86 机器上交叉编 ARM)
# 麒麟对应关系:
#   x86_64 / AMD64            -> amd64   (.deb: maomaotong_0.2.0_amd64.deb)
#   aarch64 / ARM64 / 飞腾    -> arm64   (.deb: maomaotong_0.2.0_arm64.deb)
#   loongarch64 / 龙芯        -> loong64 (.deb: maomaotong_0.2.0_loong64.deb, 需龙芯麒麟机原生构建)
#   armv7l / ARM32            -> armhf   (Wails/WebKitGTK 官方支持有限, 不推荐)
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${VERSION:-0.2.0}"

# 本机架构 (Debian 命名)
HOST_ARCH="$(dpkg --print-architecture 2>/dev/null || uname -m)"
case "$HOST_ARCH" in
  x86_64|amd64) HOST_ARCH=amd64 ;;
  aarch64|arm64) HOST_ARCH=arm64 ;;
  loongarch64) HOST_ARCH=loong64 ;;
  armv7l|armhf) HOST_ARCH=armhf ;;
esac

# 目标架构: 第一个参数 > $ARCH > 本机架构
TARGET_ARCH="${1:-${ARCH:-$HOST_ARCH}}"
case "$TARGET_ARCH" in
  x86_64) TARGET_ARCH=amd64 ;;
  aarch64) TARGET_ARCH=arm64 ;;
  loongarch64) TARGET_ARCH=loong64 ;;
  amd64|arm64|loong64|armhf) ;;
  *)
    echo "不支持的架构: $TARGET_ARCH (支持: amd64 arm64 loong64 armhf)"
    exit 1
    ;;
esac

# Go 架构名与 Debian 名的差异
case "$TARGET_ARCH" in
  amd64) GOARCH=amd64 ;;
  arm64) GOARCH=arm64 ;;
  loong64) GOARCH=loong64 ;;
  armhf) GOARCH=arm ;;
esac

if [ "$TARGET_ARCH" != "$HOST_ARCH" ]; then
  echo "警告: 目标架构 $TARGET_ARCH != 本机 $HOST_ARCH。"
  echo "Wails 依赖 WebKitGTK 原生库, 交叉构建大概率失败。"
  echo "正确做法: 在 $TARGET_ARCH 的麒麟机器上运行本脚本, 或用对应架构的 CI runner。"
  echo "将继续尝试 wails build -platform linux/$GOARCH ..."
fi

echo "==> 构建前端 + Go 二进制 (wails build -platform linux/$GOARCH, 本机=$HOST_ARCH 目标=$TARGET_ARCH)"
wails build -clean -platform "linux/$GOARCH" -o maomaotong
BIN="build/bin/maomaotong"
test -x "$BIN" || { echo "未找到构建产物 $BIN"; exit 1; }

echo "==> 组装 .deb"
PKGROOT="/tmp/maomaotong-pkg-${TARGET_ARCH}"
rm -rf "$PKGROOT"
mkdir -p "$PKGROOT/DEBIAN" \
         "$PKGROOT/usr/bin" \
         "$PKGROOT/usr/share/applications" \
         "$PKGROOT/usr/share/icons/hicolor/512x512/apps" \
         "$PKGROOT/usr/share/doc/maomaotong"

install -m 0755 "$BIN" "$PKGROOT/usr/bin/maomaotong"
install -m 0644 packaging/linux/maomaotong.desktop "$PKGROOT/usr/share/applications/maomaotong.desktop"
if [ -f build/appicon.png ]; then
  install -m 0644 build/appicon.png "$PKGROOT/usr/share/icons/hicolor/512x512/apps/maomaotong.png"
fi
install -m 0644 README.md "$PKGROOT/usr/share/doc/maomaotong/README.md" || true

sed "s/^Version:.*/Version: $VERSION/; s/^Architecture:.*/Architecture: $TARGET_ARCH/" \
  packaging/linux/control > "$PKGROOT/DEBIAN/control"
# 麒麟 V10 某些版本 webkit 包名为 4.1，构建时若 4.0 不存在则改写 Depends
if ! dpkg -s libwebkit2gtk-4.0-0 >/dev/null 2>&1 && dpkg -s libwebkit2gtk-4.1-0 >/dev/null 2>&1; then
  sed -i 's/libwebkit2gtk-4.0-0/libwebkit2gtk-4.1-0/' "$PKGROOT/DEBIAN/control"
fi

mkdir -p dist
DEB="dist/maomaotong_${VERSION}_${TARGET_ARCH}.deb"
dpkg-deb --build --root-owner-group "$PKGROOT" "$DEB"
echo "已生成: $DEB"

echo "==> 生成免安装 tar.gz"
tar -czf "dist/maomaotong-linux-${TARGET_ARCH}.tar.gz" -C build/bin maomaotong
echo "已生成: dist/maomaotong-linux-${TARGET_ARCH}.tar.gz"
echo ""
echo "麒麟安装命令（免配置，双击 .deb 或执行）："
echo "  sudo apt install ./$DEB        # 或 sudo dpkg -i $DEB"
echo "  # 若提示缺依赖，先执行: sudo apt -f install"
echo "装完在应用菜单搜索 MaoMaoTong 启动；首次运行允许防火墙/网络访问即可。"
