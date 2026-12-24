# Deck（Go + Web 重做版）

Windows 外壳（Go + Wails v3，WebView2）+ 界面（`ui/`，TypeScript + Vite + xterm.js，不用前端框架）+ WSL 端 `deck bridge`。
旧 WPF 版已删：功能长什么样、踩过什么坑看 `docs/DESIGN-wpf.md`，源码在 `master` 分支，新版在 `main`。

## 结构

- `bridge.go` 连 WSL 端；WSL 端是 `wsl/`，单独的 Go 模块，请求和事件的定义在里面的 `bridge.go`、`protocol.go`。
- `hub.go` 是中枢：会话、提醒、两个页面（主窗口 `ui/index.html`、右下角入口 `ui/dock.html`）都归它管。
- **状态归 Go 管，页面只照着显示**：主窗口关掉只是收起来，页面会被降速，不能靠它记事或计时。
- 只能在 Windows 上跑的代码放 `*_windows.go`，macOS 的放 `*_darwin.go`（Objective-C 在 `native_darwin.m`），两边共用、要开窗口的加 `//go:build windows || darwin`，其余的要能在 Linux 上单测。
- bridge 在哪由 `Site`（`site.go`）和 `main_*.go` 里起它的命令决定，现在有 WSL、本机和 SSH 三种。别处不要假设 bridge 和窗口在同一台机器上。
- SSH：每台主机另开一个进程，名字和设置用 `instance.go` 分开；连哪台、怎么接线在 `remote.go`。
  - 在 Deck 里添加的服务器由 Deck 自己连（`direct.go`、`dial.go`），`~/.ssh/config` 里的用系统的 `ssh`（`ssh.go`），两种都是 `Remote`（`proc.go`）。
  - 添加、修改、切换归 `places.go`，列表存在设置旁边的 `servers.json`；密码和口令只放系统的凭据库（`vault.go`），不写文件、不进日志。
  - 主机公钥没认过或变了就不登录，由用户在连接窗口里确认，不能悄悄放行。
  - `sshtest/` 是测试用的服务器，家目录是临时的，单测和 `verify.sh places` 都用它。
  - `bridge --keep` 只是转接，终端在服务器上的常驻进程里（`wsl/` 的 `keep.go` 等），断开也不结束。断了以后重连、装 `deck`、对上会话和提醒归 `link.go`；提醒带编号，靠它不重复弹。
  - 重连时页面用 `attach` 补输出，`at` 是那头一共出了多少字节。补的时候 xterm 的自动应答不能发出去。
  - 自带的 Linux 版 `deck` 由 `scripts/remote.sh` 编进 `remote/`，两个构建脚本都会先跑它；连接时比对 SHA-256，不一样就重装。
  - 传文件（`courier.go`、`tarball.go`）用另一条连接跑 `tar`，不占打字那条。服务器给的文件名不能信，解开时用 `os.Root`。
- 界面里 `platform.ts` 只管按键和叫法，不代表 bridge 在哪。
- macOS 用 `scripts/build-mac.sh` 构建。必须带 `private_mac_apis` 标签，不然右下角入口的透明画布会变成一大块灰，挡住屏幕。
- 安装用 `scripts/install.sh`：装成 `Programs\Deck\Deck.exe`，接替旧版的快捷方式和右键菜单；连哪个发行版、用哪个 deck 写在旁边的 `config.json`。
- 图标在 `rsrc_windows_amd64.syso` 里，编译时自动带上；换图标用 `go-winres simply --arch amd64 --manifest none --icon assets/icon.png --out rsrc` 重新生成。
- 设置存在 `%APPDATA%\DeckWeb\settings.json`（`settings.go`）。
- 颜色、字体、动法、状态灯都定在 `ui/src/base.css`，两个页面共用，别处用变量（编辑器里选中、查找那几种底色除外，在 `preview.css`）。颜色有固定的意思：冷光是在忙和你在哪，暖光是在等人，绿是已完成，红是出错和删除。
- 光在 `ui/src/light/`，一个会话一束光丝：`weave.ts` 只算每束多亮、摆多快（能单测），`stage.ts` 和着色器只管画，`title-bar.ts`、`dock-light.ts`、`empty.ts` 把两头接上。左边那个圈只由最要紧的那种会话来亮。
- 「运行中」只算真的在运行的，由 `running.go` 判断：智能体按它自己报的状态（OSC 7501，见 `wsl/status.go`），打开着没干活不算；普通程序没退出就算。
- 没有动静就停下，不空转：有没有动静由 `activity.go` 记，5 秒没输出算安静，等人的一分钟，打字的回显不算。转圈的灯和光丝共用一个节拍（`light/loop.ts`），同一帧里画。
- 图标是自己画的线条，在 `icons.ts`、`file-icons.ts`；只有图标的按钮用 `iconButton` 建，会带上名字。
- 系统关了窗口动画时，页面会报「减少动态」。用户要动效，不跟着它。
- 审批卡片上的话由 `wsl/ask.go` 写，页面照着显示。规矩：能在卡片上点「允许」的，必须看得清在批什么；看不清的（没有内容、提问、计划、几件事一起来）只给「查看」。
- 主窗口从藏着到打开由 `entrance_windows.go` 淡入：先透明地显示，等页面（`ui/src/entrance.ts`）画好新的一帧。直接显示会先露出收起时的最后一帧，叉还是红的。
- 入口窗口是一块不变大小的透明画布（`dock_windows.go`），面板展开收起由 `ui/src/unfold.ts` 在页面里做，Go 只把面板以外裁掉（`clip_windows.go`）。不能改窗口大小来展开：页面慢一帧才跟上，小条会跳一下。
- 主窗口没有系统标题栏，拖动、双击、三个按钮都由 `title-bar.ts`、`window-buttons.ts` 自己做；窗口底色在 `pages.go`，要和 `base.css` 里的机身一致。

## 代码规范

- 每个源码文件不超过 500 行；快超出时按职责拆成多个对象，不是把代码挪个文件。
- 优先用组合：外层创建子对象并接线；子对象只做一件事，用回调或事件报告，不认识外层。
- 界面文字、注释用简体中文，短句，说人话。不加没人要的功能和依赖。

## 检查

```
go vet ./... && GOOS=windows go vet ./... && \
 gofmt -l . && go test -race ./...
(cd wsl && go vet ./... && go test -race ./...)
(cd ui && npx tsc --noEmit && npm test)
scripts/build.sh && scripts/verify.sh     # 真窗口自测，约 25 秒，带截图
```

新功能要有单测；看得见的功能要加进自测（`ui/src/selftest*.ts`），并看一眼截图。

## 别动

- 用户正在用的 Deck 进程和 `deck bridge` 进程；不运行 `scripts/install.sh`（带 `--check` 的可以），不碰 `%LOCALAPPDATA%\Programs`。
- 端口 8686、8688 上的服务。
- 不提交 git，除非用户要求。
