# MaoMaoTong · 公司局域网聊天文件互传

无服务器、点对点：每台电脑一个 SQLite 库，靠局域网广播发现 + TCP 直连通信。
界面仿微信三栏布局，Windows / Linux 双平台打包。

## 技术栈

| 层 | 技术 |
|---|---|
| 桌面框架 | Wails v2（Go 后端 + Web 前端打包为原生窗口） |
| 后端 | Go 1.27（`internal/` 全部 Go 代码） |
| 前端 | Vue 3 + TypeScript + Vite（仅 `frontend/`） |
| 数据库 | SQLite 单文件（纯 Go 驱动 `modernc.org/sqlite`，无 CGO） |

## 前后端分离（重要约定）

**前端只管界面，后端只管逻辑，中间只走 Wails 绑定 API，不互相穿插代码。**

```
┌──────────────────────────── 前端 frontend/ ────────────────────────────┐
│ src/App.vue      仿微信界面（图标栏 / 会话列表 / 聊天区 / 设置 / 传输）│
│ src/api.ts       ★唯一接口层：封装 window.go.main.App.* 调用 + 事件订阅 │
│ src/types.ts     与后端 model 一一对应的 TypeScript 类型               │
│ src/main.ts      入口    src/style.css  全局样式                       │
└──────────────────────────────┬─────────────────────────────────────────┘
              Wails Bind（app.go 导出的方法）+ EventsEmit 事件
┌──────────────────────────── 后端 Go ───────────────────────────────────┐
│ app.go                        ★绑定层：只允许暴露给前端的 API 方法        │
│ main.go                       Wails 启动入口（窗口配置）                 │
│ internal/model/model.go       数据结构（Settings/Device/Message/…）     │
│ internal/store/store.go       SQLite 持久化（每台电脑一个 data.db）     │
│ internal/net/discovery.go     UDP 广播发现（认设备ID，不认IP）           │
│ internal/net/server.go        TCP 长连接聊天（JSON 一行一条 + ack 回执）│
└────────────────────────────────────────────────────────────────────────┘
```

规则：

1. 前端代码一律放 `frontend/`，禁止在 Go 代码里拼 HTML/JS。
2. 后端逻辑一律放 Go；前端绝不要自己做网络请求、文件读写、数据库操作，全部经 `api.ts` 调后端。
3. 新增接口流程：后端在 `app.go` 加方法 → 前端在 `api.ts` 加同名封装 → `types.ts` 加类型。
4. 后端主动通知前端用 Wails 事件：`device:found` / `chat:new` / `chat:ack`，前端在 `api.ts` 的 `onEvent` 订阅。
5. 浏览器预览（无 Wails 运行时）时 `api.ts` 自动用演示数据兜底，用 `npm run dev` 即可先看界面。

## 已实现（MVP + 实用补齐）

- [x] 仿微信界面：对话框、通讯录（附近设备）、传输中心、设置页
- [x] SQLite 本地库：settings / devices / messages / transfers 四张表，WAL 模式
- [x] 永久设备 ID 首次启动自动生成，绑定 `0.0.0.0` 监听（IP 变化不影响）
- [x] UDP 广播发现（:53318 发现 / :53317 聊天，冲突自动顺延）
- [x] 设备离线判定：16 秒未听到广播自动标记离线，并推送刷新界面
- [x] 一对一文本聊天：TLS 长连接，落库 → 直连 → ack 回执
- [x] 离线补发：文本与文件 offer 先落库（`sending`/`waiting`），对方上线自动重发
- [x] 文件传输：offer/accept/reject、256KB 分片、暂停/继续/取消、断点续传（`.part` + Offset）、SHA-256 校验、接收确认横幅
- [x] TLS 加密 + 6 位配对码（设备自签证书 + 指纹绑定，未配对拦截）
- [x] 拖拽文件到聊天窗口发送（Wails `OnFileDrop`，需已配对并选中会话）
- [x] 开机自启真正生效：Windows 写 `HKCU\...\Run`、Linux 写 `~/.config/autostart/*.desktop`
- [x] 桌面通知真正生效：收到新消息调用 Wails `SendNotification`（设置页「通知」开关控制）
- [x] 保留期自动清理：启动及保存设置时按 `retainDays` 删除过期已完成记录（不删待发送）
- [x] 一键备份导出：设置页「备份导出数据库」另存为 `.db` 文件
- [x] 本机用户名注册：首次启动填写用户名（无服务器），作为显示名；接收文件按对方用户名分文件夹 `默认目录/对方用户名/文件名`
- [x] 默认保留 30 天：启动/保存设置时清理过期聊天、传输记录与接收实体文件，并 VACUUM 防膨胀（设置页可调整天数）

## 待接入（第二期 / 打包增强）

- [ ] mDNS 发现（与 UDP 广播双通道兜底）
- [ ] 托盘、历史 IP 兜底直连 + 子网扫描、网卡变化即时重播
- [ ] 群聊（需要选一台在线设备做转发节点）、语音/视频
- [ ] 代码签名（Windows 安装包已可直接分发；未签名首次运行需点「更多信息 → 仍要运行」、允许防火墙专用网络）

## 本地运行

环境（自备）：Node ≥18（已有）、Go ≥1.22、Wails CLI。

```powershell
# 1) 装 Wails CLI（有网时执行一次，已装可跳过）
go install github.com/wailsapp/wails/v2/cmd/wails@latest
$env:Path += ";$env:USERPROFILE\go\bin"

# 2) 开发模式（热更新前端，自动拉起桌面窗口）
cd f:\maomaoTong
wails dev

# 3) 打包 Windows 可执行文件
wails build
# 产物在 build/bin/maomaotong.exe
```

## 免配置安装包（给同事直接双击安装，不需要装任何开发环境）

### Windows：`MaoMaoTong-Windows-Setup.exe`

已在本机用 NSIS 实测静默安装 → 启动 → 卸载全流程通过（装到 `C:\Program Files\MaoMaoTong\`，自动建桌面/开始菜单快捷方式和卸载项，卸载保留 `%APPDATA%\MaoMaoTong` 数据）。

```powershell
# 重新打包（需先装 NSIS：winget install --id NSIS.NSIS）
$env:Path = "C:\Program Files (x86)\NSIS;$env:USERPROFILE\go\bin;$env:Path"
wails build -nsis -webview2 embed
# 产物: build/bin/MaoMaoTong-amd64-installer.exe（WebView2 已内嵌，离线也能装）
Copy-Item build/bin/MaoMaoTong-amd64-installer.exe build/bin/MaoMaoTong-Windows-Setup.exe
```

同事拿到 `MaoMaoTong-Windows-Setup.exe` 双击安装即可；首次运行 Windows 防火墙弹提示时点「允许专用网络」。

### 麒麟 Linux：`.deb` 安装包 + 免安装 tar.gz（按 CPU 架构分包）

麒麟是 Linux（Debian 系），用 `.deb`。**安装包必须和电脑的 CPU 架构一致**，装错架构装不上：

| 麒麟机器架构 | 安装包 | 产物文件名 |
|---|---|---|
| x86_64 / AMD64（Intel/AMD 主流办公机、海光等 x86） | amd64 | `maomaotong_0.2.0_amd64.deb` |
| aarch64 / ARM64（飞腾、鲲鹏等 ARM 麒麟机） | arm64 | `maomaotong_0.2.0_arm64.deb` |
| loongarch64（龙芯 3A/3C + 麒麟龙芯版） | loong64 | `maomaotong_0.2.0_loong64.deb`（需在龙芯麒麟机原生构建，CI 公共 runner 暂无龙芯） |

在麒麟机上（或 GitHub Actions 对应架构 runner 上）执行一次构建，产物分发给同事后双击安装即可，不需要同事装 Go/Node。脚本默认按本机架构构建，也可显式指定：

```bash
bash scripts/build-linux.sh            # 按本机架构（x86_64→amd64、aarch64→arm64、龙芯→loong64）
bash scripts/build-linux.sh amd64      # 指定 x86_64 包
bash scripts/build-linux.sh arm64      # 指定 ARM64 包（须在 ARM 麒麟机上运行）
# 产物: dist/maomaotong_0.2.0_<架构>.deb 以及 dist/maomaotong-linux-<架构>.tar.gz（免安装版）
```

> 注意：Wails 依赖 WebKitGTK 原生库，`.deb` 必须在目标架构的 Linux/麒麟环境里原生构建，不能在 x86 电脑上交叉打出 ARM 包；脚本检测到目标≠本机架构时会警告。

同事安装（任选其一，都不用配置，选与电脑架构一致的那个 .deb）：

```bash
sudo apt install ./maomaotong_0.2.0_amd64.deb   # x86_64 麒麟用这个，推荐，自动处理依赖
# ARM64 麒麟机则把文件名换成 maomaotong_0.2.0_arm64.deb；龙芯换成 _loong64.deb
# 或把 packaging/linux/install-kylin.sh 和 .deb 放同一文件夹后运行该脚本
```

装完在应用菜单搜 `MaoMaoTong` 启动；卸载：`sudo apt remove maomaotong`（数据保留在 `~/.config/MaoMaoTong/`）。

> 说明：`.deb` 必须在 Linux/麒麟环境里构建（Windows 下无法生成），脚本已兼容麒麟 V10 的 `libwebkit2gtk-4.0/4.1` 两种依赖名。GitHub Actions 工作流 `.github/workflows/release.yml` 可一键同时构建 Windows 安装包和麒麟 `.deb` 并发布到 Release。

仅看前端界面（不启动 Go 后端）：

```powershell
cd f:\maomaoTong\frontend
npm install
npm run dev     # 打开提示地址，用演示数据渲染
```

## 数据存放

```
Windows: %APPDATA%\MaoMaoTong\data.db
Linux:   ~/.config/MaoMaoTong/data.db
```

接收的文件本体不进数据库，只存到设置里的接收目录（默认 `文档\MaoMaoTong\`）。

## 已知约束

- 两边必须在同一局域网/同一广播域；访客 Wi-Fi 的 AP 隔离会挡住发现，需 IT 侧放行。
- Windows 首次运行会弹防火墙提示，必须允许「专用网络」访问。
- Linux 打包需系统 WebKitGTK，见 `wails doctor` 输出处理。
