# Deck（Go + Web 重做版）

外壳（`shell/`，Go + Wails v3，Windows 上用 WebView2）+ 界面（`ui/`，TypeScript + Vite + ghostty-web，不用前端框架）+ WSL 端 `deck bridge`。
旧 WPF 版已删：功能长什么样、踩过什么坑看 `docs/DESIGN-wpf.md`，源码在 `master` 分支，新版在 `main`。

## 结构

- 根目录只放说明、`go.mod` 和 `embed.go`（打包界面、图标、自带的 `deck`，`go:embed` 够不着上层，只能在这里）。**别的 Go 文件不要放根目录**。
- 外壳在 `shell/`，下面说到 Go 文件，没写文件夹的都在这里：中枢、机器、会话、秘书互相离不开，留在一个包里。能独立的各自成包，不能反过来引用 `shell`：
  - `proc/` 起程序；`server/` 连服务器、存密码；`cargo/` 用 `tar` 传文件、记进度；`site/` 换算路径；`prefs/` 设置。
  - `drag/` 拖到窗口外；`window/` 入口摆放、焦点、淡入；`system/` 剪贴板、自启、右键菜单、提示框、日志。
  - `testkit/` 只给单测用。新写的代码用不着中枢的，先看能不能放进这些包。
- `bridge.go` 连 WSL 端；WSL 端是 `wsl/`，单独的 Go 模块，请求和事件的定义在里面的 `bridge.go`、`protocol.go`。
- 只有一个进程、一个窗口，本机和多台 SSH 服务器都在里面。每台是一个 `Machine`（`machine.go`）：自己的连接、会话、工作台、文件，一台断了不影响别的。
  - `hub.go` 是中枢：把请求分给对的那台，把各台的状态合起来推给两个页面（主窗口 `ui/index.html`、右下角入口 `ui/dock.html`），窗口自己的事也归它。有哪些机器、连进来、断开归 `fleet.go`。
  - 和页面说话时，机器用 `at`（本机是空字符串，永远在、排第一）。`attach` 和 `data` 里的 `at` 是数字，说的是输出到哪了，不是机器。
  - 各台 bridge 的会话编号会重，给页面的是「槽 × 1000000 + 原编号」，进出页面时在 `sid.go` 里换；`Machine` 里面用的都是原编号。输出是最热的路，不要整行解析。
  - 页面和外壳之间隔着 `wire.go`、`ui/src/wire.ts`，不直接用 Wails 的 stream：它的请求出错一次就永久关掉，一直没回应也不说，还会悄悄丢一批。每条带编号，对方说收到了才扔；断了由页面自动重连，从对方收到的地方补发。
    - 处理请求时会回话，所以外壳这头的 `Send` 不能等，只有终端输出积得太多才等。断着时 `state` 只留最新的。
    - 扔掉卡住的连接用的是 Wails 里面的 `_closed`，升级 `@wailsio/runtime` 时看一眼还在不在；`verify.sh wire` 会故意弄坏请求来测。
  - 外观编号由 `looks.go` 分，分好就存住；颜色和图形在 `ui/src/machine/look.ts`。
- **状态归 Go 管，页面只照着显示**：主窗口关掉只是收起来，页面会被降速，不能靠它记事或计时。
- 只能在 Windows 上跑的代码放 `*_windows.go`，macOS 的放 `*_darwin.go`（Objective-C 在 `system/native_darwin.m`），两边共用、要开窗口的加 `//go:build windows || darwin`，其余的要能在 Linux 上单测。
- bridge 在哪由 `Site`（`site/site.go`）和 `main_*.go` 里起它的命令决定，现在有 WSL、本机和 SSH 三种。别处不要假设 bridge 和窗口在同一台机器上。
- SSH：连哪台、怎么接线在 `remote.go`。每台的工作台各存一个文件，名字在 `prefs/instance.go`；侧栏里有哪些、在看哪台记在 `settings.json`。下次启动还列着，但**不自动连**：连接和断开由用户自己点（`Link` 的 `Pause`、`Retry`），断开后不留连接（正在传的文件传完再断）；只有用户让它连着时，断了才自动重连。
  - 在 Deck 里添加的服务器由 Deck 自己连（`server/direct.go`、`server/dial.go`），`~/.ssh/config` 里的用系统的 `ssh`（`server/ssh.go`），两种都是 `Remote`（`proc/proc.go`）。
  - 添加、修改、连进来、断开归 `places.go`，列表存在设置旁边的 `servers.json`；密码和口令只放系统的凭据库（`server/vault.go`），不写文件、不进日志。
  - 主机公钥没认过或变了就不登录，由用户在连接窗口里确认，不能悄悄放行。
  - `sshtest/` 是测试用的服务器，家目录是临时的，单测和 `verify.sh places` 都用它。
  - 本机起不来程序就退出；服务器起不来只在它那一组里说，不能挡住窗口出现，也不能让程序退出。
  - `bridge --keep` 只是转接，终端在服务器上的常驻进程里（`wsl/` 的 `serve.go`、`relay.go`），断开也不结束。断了以后重连、装 `deck`、对上会话和提醒归 `link.go`；提醒带编号，靠它不重复弹。
  - 重连时页面用 `attach` 补输出，`at` 是那头一共出了多少字节。补的时候终端的自动应答不能发出去。
  - 自带的 Linux 版 `deck` 由 `scripts/remote.sh` 编进 `remote/`，两个构建脚本都会先跑它；连接时比对 SHA-256，不一样就覆盖重装。
  - 常驻进程也要是同一份（`wsl/upgrade.go`）：不是的话，里面空着就直接换；还有终端就不接（`stale`），由用户点「升级」，确认后结束旧的换上新的。所以外壳**不用兼容旧版的 `deck`**，别加迁就它的代码。
  - 传文件（`courier.go`、`cargo/tarball.go`）用另一条连接跑 `tar`，不占打字那条。服务器给的文件名不能信，解开时用 `os.Root`。
- 目录树里哪些被 git 忽略由 `wsl/ignore.go` 直接问 `git check-ignore`，不自己解析规则；问不到就不标。最暗的只给它们，点开头的只淡一点。
- 目录有没有变由 `wsl/watch.go` 盯。fsnotify 在 macOS 上不报软链接自己被删、改指向，由 `names_darwin.go` 补；升级 fsnotify 时看一眼修好没有，修好了就删。
- 目录树里的拖动（`ui/src/row-drag.ts`，放哪儿算什么在 `put.ts`）是页面自己用指针事件画的，不用浏览器的拖放：那样终端会丢焦点。
  - Windows：鼠标到了别的窗口上，换成系统的拖放，回来再还给页面，手不用松开。跟着鼠标的是 `drag/dragfollow.go`（能在 Linux 上单测），和系统打交道的是 `drag/dragout_windows.go`、`drag/shelldrag_windows.go`，下一步怎么办由 `drag/dragout.go` 的 `judge` 定。
  - macOS：系统的拖放收不回来（`drag/dragout_darwin.go`、`.m`），回到窗口里以后由外壳把鼠标在哪报给页面（`over`、`drop`），页面照样标出放哪。自己的窗口不走系统的「放下」。
  - 每次拖动有编号（`turn`）：上一个松了手还在下载时，页面已经能拖别的，它的消息不能算到这次头上。
  - 系统的拖放只在有鼠标消息时才来问，所以要推它一下（`nudgeDrag`）。**自测里不能让它「放下」**：会放到用户鼠标真的指着的地方。
  - 服务器上的文件，Windows 上先占个位置给系统看，出了窗口才下载，下完换上去（`Courier.Promise`）；松手时没下完就等着，这时不能再往外拖第二个。macOS 用系统的「文件承诺」，放下以后才下载，下完搬过去；不认它的程序收不了。
  - 下载到临时目录的留一天：有的程序放下以后才慢慢读。没放成的马上删，启动时和每次下载前清过期的。
  - 两台机器之间由 `cargo/ferry.go` 把两头的 `tar` 直接接起来，不在 Windows 盘上落地，不然权限、链接会丢。中间过一遍 `relay`，名字不对的拦下。
  - 正在传的都登记在 `cargo/jobs.go`，侧栏底下（`ui/src/jobs.ts`）显示进度，能停。
- 界面里 `platform.ts` 只管按键和叫法，不代表 bridge 在哪。
- 终端用 ghostty-web（Ghostty 的核心编成 WASM，接口仿 xterm.js），装的是预览版，`package.json` 里写死版本，升级前先试输入法。
  - 它用普通画布画，不走 WebGL。没在看的终端由 `style.css` 挪到屏外，它看自己没露出来就不画；不能改成 `display: none`，那样量不出大小。
  - 输入法的字它自己管，外面只补两处：`pinyin.ts` 去掉拼音切到英文时带的空格，`terminal.ts` 让 Mac 上 ⌥ 打的符号不多带 ESC。
- macOS 用 `scripts/build-mac.sh` 构建。必须带 `private_mac_apis` 标签，不然右下角入口的透明画布会变成一大块灰，挡住屏幕。
- 安装用 `scripts/install.sh`：装成 `Programs\Deck\Deck.exe`，接替旧版的快捷方式和右键菜单；连哪个发行版、用哪个 deck 写在旁边的 `config.json`。
- 图标在 `shell/rsrc_windows_amd64.syso` 里，编译时自动带上；换图标用 `go-winres simply --arch amd64 --manifest none --icon assets/icon.png --out shell/rsrc` 重新生成。
- 设置存在 `%APPDATA%\DeckWeb\settings.json`（`prefs/settings.go`）。旁边的 `deck.log`（`system/logfile.go`）记连接为什么断、Wails 报的错，满 1 MB 换一个；不记终端内容、打的字和密码。
- 颜色、字体、动法、状态灯都定在 `ui/src/base.css`，两个页面共用，别处用变量（编辑器里选中、查找那几种底色除外，在 `preview.css`）。颜色有固定的意思：暖光是在等人，绿是已完成，红是出错和删除，各台机器都一样；在忙和你在哪用那台机器自己的颜色。
- 每台机器有自己的颜色和徽记，都在 `ui/src/machine/`：`look.ts` 定图形和颜色（和 `machine.css` 对着），`glow.ts` 画，`head.ts` 是侧栏组头。要染成哪台的颜色，在元素上用 `setLook`，里面照常用 `--cool`；本机固定是 0，不给服务器用同样的颜色。
- 光在 `ui/src/light/`，一个会话一束光丝，颜色随它所在的机器：`weave.ts` 只算每束多亮、摆多快（能单测），`stage.ts` 和着色器只管画，`title-bar.ts`、`dock-light.ts`、`empty.ts` 把两头接上。左边那个圈只由最要紧的那种会话来亮。
- 「运行中」只算真的在运行的，由 `running.go` 判断：智能体按它自己报的状态（OSC 7501，见 `wsl/status.go`），打开着没干活不算；普通程序没退出就算。
- 右下角入口的列表不列空终端：停在提示符上，里面什么都没剩才算空，由 `wsl/empty.go` 看终端里的进程判断。宁可多列，不能漏掉没关的智能体（挂起、放后台、包在脚本里的都算没关）。一个都没列时留一行「打开 Deck」。
- 没有动静就停下，不空转：有没有动静由 `activity.go` 记，5 秒没输出算安静，等人的一分钟，打字的回显不算。转圈的灯和光丝共用一个节拍（`light/loop.ts`），同一帧里画。
- 秘书（设计见 `docs/DESIGN-secretary.md`）：一个用 `deck task` 派活的 claude，跑在本机，工人是普通终端标签。
  - 外壳：`secretary.go` 管秘书开关和补报，`tasks.go` 管任务和排队（存在设置旁边的 `tasks.json`），`errands.go` 办 `deck task`，`crew.go` 接到机器上。只认本机秘书的终端，别的机器发来的 `task` 不理。
  - 服务器上的工人：断线、重连、重开后怎么对上在 `tasks_far.go`，没连着时请用户点连接的卡片在 `doors.go`。派活、交话都带编号，断在半路要用同一个编号再发，那头（`wsl/once.go`）只办一次。
  - **服务器发来的不可信**：都先过 `guard.go`，只放行认得的种类和字段，新加消息要在那里写明；给秘书看的要经 `errands_text.go` 圈起来。连接、信任、审批只能由用户点。
  - `wsl/`：`hire.go` 开 claude，`fit.go` 开之前看装没装、登没登录；`desk.go` 备好秘书的文件夹和启动参数，`desk_settings.go` 合并它的设置；`crew.go` 记工人停没停；`crew_hook.go` 决定秘书能跑什么；`task.go` 是命令本身。自带的提示词、skill 在 `secretary/`，摆法和用户那边一样：职责在 `SYSTEM.md`，每次都带着，保持短；详细用法写在 `skills/`。Deck 自己用的放在 `~/.local/state/deck/secretary`，不要放进用户的文件夹。
  - 秘书**只加载自己文件夹里的**，用户改过的不能覆盖；不要加会读到 `~/.claude` 或上层文件夹的启动参数。
  - **等审批时绝不能往里打字**：给工人打字只走 `crew.Tell`，它和 `PreToolUse` 用同一把锁。不要另开写入的路。
  - 信任文件夹：`deck hire` 先来问 bridge（`consent.go`），没信任过就弹卡片，用户点了才由 `trust.go` 记进 Claude 的 `.claude.json`。**不能加别的能记信任的路**。
  - 在卡片上写给秘书、工人的话走 `mail.go`，不能打字时留着，不直接 `write`。
  - 它们的提醒只来自自带的 hook 和近况，`deck setup` 装的那份在 bridge 里忽略，不然弹两次。
  - 秘书跑命令、读文件一律放行，不用用户点（`secretaryGate`）；用户在秘书的 `settings.json` 里写了 `permissions.ask`、`deny` 的照样管用。工人的权限跟用户的设置走，信任文件夹、连接服务器、批工人的审批仍然只能由用户点。
  - 测试和自测一律用临时的 `CLAUDE_CONFIG_DIR`（bridge 的 `--claude-config`），不碰用户的 `~/.claude.json`。
  - 单测和自测用假的 `wsl/testdata/claude.sh`；改了 hook 或 Claude Code 升级后，跑 `DECK_REAL_CLAUDE=~/.local/bin/claude go test -run RealClaude ./shell`，不花额度。
- 图标是自己画的线条，在 `icons.ts`、`file-icons.ts`；只有图标的按钮用 `iconButton` 建，会带上名字。
- 系统关了窗口动画时，页面会报「减少动态」。用户要动效，不跟着它。
- 审批卡片上的话由 `wsl/ask.go` 写，页面照着显示。规矩：能在卡片上点「允许」的，必须看得清在批什么；看不清的（没有内容、提问、计划、几件事一起来）只给「查看」。
- 主窗口从藏着到打开由 `window/entrance_windows.go` 淡入：先透明地显示，等页面（`ui/src/entrance.ts`）画好新的一帧。直接显示会先露出收起时的最后一帧，叉还是红的。
- 入口窗口是一块不变大小的透明画布（`window/dock_windows.go`），面板展开收起由 `ui/src/unfold.ts` 在页面里做，Go 只把面板以外裁掉（`window/clip_windows.go`）。不能改窗口大小来展开：页面慢一帧才跟上，小条会跳一下。
- 拖入口不走系统的拖动（`window/dockmove_windows.go`）：系统关了「拖动时显示窗口内容」时会沿整块画布画一个满屏高的框。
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

## 做完以后

- 改完并检查通过后，自动 commit 并 push，不用再问。只提交这次的改动；不强推。
- 然后问用户要不要立即部署并重启 Deck；同意了才做。重启会结束本机正在跑的终端，问的时候说清楚。

## 别动

- 用户没同意部署时：不动正在用的 Deck 进程和 `deck bridge` 进程，不运行 `scripts/install.sh`（带 `--check` 的可以），不碰 `%LOCALAPPDATA%\Programs`。
- 端口 8686、8688 上的服务。
