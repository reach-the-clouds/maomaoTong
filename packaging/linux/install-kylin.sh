#!/usr/bin/env bash
# 麒麟下双击/终端一键安装同目录的 .deb（自动处理依赖）
set -e
cd "$(dirname "$0")"
DEB="$(ls maomaotong_*.deb 2>/dev/null | head -n1)"
if [ -z "$DEB" ]; then
  echo "未找到 maomaotong_*.deb，请先运行 scripts/build-linux.sh 构建"; exit 1
fi
echo "安装 $DEB ..."
sudo dpkg -i "$DEB" || sudo apt -f install -y
sudo dpkg -i "$DEB" || true
echo "安装完成，在应用菜单搜索 MaoMaoTong 启动。"
