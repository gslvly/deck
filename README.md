# Deck

在 WSL 里跑 AI 编程智能体用的 Windows 工作台：几个项目同时开着，谁在忙、谁在等你、谁做完了，一眼看得到；要审批时，在屏幕右下角就能处理。

![智能体列表：一个待审批，一个已完成](docs/images/agents.png)

## 能做什么

**同时管几个项目**

- 每个项目文件夹是一个工作台，有自己的目录树和终端标签，下次打开还在。
- 侧栏可以切到「智能体」，按工作台列出正在开着的智能体和它们的状态。
- 认得 Claude Code、Codex、Aider、Goose、OpenCode、Gemini、Antigravity（`agy`）、Amp、Copilot 和 Cursor Agent。

**不用守着终端等**

<img src="docs/images/dock.png" alt="右下角的审批卡片" width="360" align="right">

- 主窗口关掉只是收起，终端照常跑，右下角留一个小入口。
- 智能体要审批时弹出卡片，写清楚要执行什么，可以直接允许、拒绝或回复。
- 看不清在批什么的，比如提问和计划，卡片上只给「查看」，不给「允许」。
- 做完了也会提醒，可以接着回复下一句。

<br clear="right">

**只和一个秘书说**

- 侧栏最上面的「秘书」是一个替你派活的 Claude Code：说要办什么，它找到对的仓库，在那里开一个 claude 去干，干完来汇报。本机和 SSH 服务器都行。
- 工人是普通的终端标签，随时能看、能插话。要审批、要信任文件夹、要连服务器，都弹卡片由你点。
- 它的一切都在 `~/.config/deck/secretary/`（Windows 上是 WSL 里的家目录），改完下次打开秘书生效：系统提示词 `SYSTEM.md`，补充说明 `AGENTS.md`，`skills/<名字>/SKILL.md`，模型等设置 `settings.json`。只加载这里的，不读 `~/.claude` 里的 skill 和说明。你改过的升级不会动，删掉就恢复成自带的。

**顺手看文件、改文件**

![文件在别处被改过时的提示](docs/images/preview.png)

- 点文件在右侧打开，最大 10 MB；常见语言有语法高亮，Markdown 可以渲染，图片直接显示。
- 智能体同时改了这个文件会提示冲突，由你选用哪一份。
- 格式化优先用项目自己的 Prettier 或 gofmt。
- 目录树里可以新建、重命名（F2）、复制、粘贴、删除，能撤销。文件可以和资源管理器互相复制，也可以从资源管理器拖进来。
- 目录树里的文件和文件夹可以拖：放进别的文件夹是移动（按住 Ctrl 是复制），都能撤销；放进终端会填上它的路径；拖到桌面、资源管理器（访达）或别的程序里是复制一份。

## 安装

需要 64 位 Windows、WebView2，以及 x86-64 的 WSL。

### 下载安装

从 [Releases](https://github.com/gslvly/deck/releases/latest) 下载 `Deck.exe` 和 `deck`。

1. 把 `deck` 放到 WSL 的 `~/.local/bin/deck`，加上执行权限：

   ```sh
   chmod +x ~/.local/bin/deck
   ```

2. 把 `Deck.exe` 放到 `%LOCALAPPDATA%\Programs\Deck\`，旁边新建 `config.json`，换成你的发行版名和用户名：

   ```json
   { "distro": "Ubuntu", "bridge": "/home/你的用户名/.local/bin/deck" }
   ```

3. 双击 `Deck.exe`。它没有代码签名，第一次打开时 Windows 可能会拦一下。

### 从源码安装

在 WSL 里运行，需要 Go 1.27.1 和 Node.js（开发时用的是 26）：

```sh
git clone https://github.com/gslvly/deck.git
cd deck
(cd ui && npm ci)
scripts/install.sh --check   # 只看会做什么，不动任何东西
scripts/install.sh
```

装好后打开 `%LOCALAPPDATA%\Programs\Deck\Deck.exe`。更新时拉取代码再运行一次，正在用的 Deck 不会被关掉，从托盘退出再打开就是新版。

### macOS

终端直接跑在本机，不需要 WSL。要 macOS 27 以上、Go 1.27.1、Node.js 和 Xcode 命令行工具：

```sh
(cd ui && npm ci)
scripts/build-mac.sh             # 只构建 bin/Deck.app
scripts/build-mac.sh --install   # 再装到 ~/Applications，deck 命令放到 ~/.local/bin
```

快捷键里的 Ctrl 换成 ⌘，管终端标签的不用按 Shift：⌘T、⌘W。切换终端仍是 Ctrl+Tab，Ctrl 的其他组合都归终端。没有「资源管理器右键菜单」，用 `deck open`。

### 连 SSH 服务器

终端、文件和智能体都在服务器上，这台电脑只管显示。服务器要是 Linux（x86-64 或 ARM64），智能体也要在那边装好、登录好。

点左下角的「连接服务器」，选「添加服务器」，填地址和用户名，用密钥或密码登录。连上以后它就在这个窗口里，侧栏按机器分组，可以同时连好几台。Windows 上也能直接用 WSL 里的密钥。

- 每台有自己的颜色和徽记，可以在编辑服务器时换。没连上的，侧栏里它那一组会写明原因，不影响别的机器。
- 打开 Deck 时不会自动连服务器，要用哪台，点它那一组右边的开关。再点一下就断开，不再和服务器来往，终端留在上面跑，下次连上接回来。连着的时候断网了会自己重连。
- 不想让它列在侧栏里，在它那一组的菜单里选「移出侧栏」；左下角的列表里还在。
- 命令行里 `Deck --ssh 主机` 会打开窗口并连上它；已经开着就在那个窗口里连。
- 第一次连会让你核对服务器的指纹，以后指纹变了会停下来问。
- 密码和密钥的口令存在 Windows 凭据管理器或 macOS 钥匙串里。
- `~/.ssh/config` 里写好的主机也会列出来，用系统的 `ssh` 连，适合要经过跳板机的。得先在终端里 `ssh 主机` 能不输密码进去。
- 工作台每台分开记。文件可以在一台上复制、到另一台上粘贴，会经过这台电脑，等下载好了再粘贴。
- 第一次连上会把自带的 `deck` 装到服务器的 `~/.local/bin/deck`，以后版本不一样也会自动更新。
- 断网、合上盖子、退出 Deck，终端和智能体都接着跑，再连上时标签、输出和提醒都会接回来。要结束就关掉标签。服务器重启后不在。
- 同一台服务器同时只能在一个 Deck 里开着，后连的会把先连的顶下来。
- 可以把文件从一台机器的目录树直接拖到另一台的文件夹里，权限和链接都不变。传的时候侧栏底下能看到进度，也能停。
- 服务器上的文件也能拖到桌面：松手时还没下完，下完了会自动放过去，多大都行，只要磁盘放得下。Windows 上一次只能往外拖一个，等它放好再拖下一个；macOS 上能放进访达，有的程序不收。
- 拖进来、粘贴的文件会传上去；在目录树里复制的会在后台下载，好了就能在别的程序里粘贴，最大 500 MB。
- 在服务器的 Deck 终端里可以运行 `deck open [目录]`。

### 接上 Claude Code 的提醒

```sh
~/.local/bin/deck setup              # 把 hooks 合并进 ~/.claude/settings.json
~/.local/bin/deck setup --uninstall  # 去掉这些 hooks
```

连 SSH 服务器的，在服务器上运行。不运行也能用，只是审批卡片上没有具体内容，提醒也可能不全。别的智能体不用设置，状态准不准看它自己报不报。

## 用法

点侧栏的 `+` 添加工作台，输入路径时按 Tab 补全。在 WSL 里也可以运行 `deck open [目录]`。

右键托盘图标，可以打开「资源管理器右键菜单」和「开机自启」，默认都关着。

| 按键 | 作用 |
| --- | --- |
| Ctrl+Shift+T / Ctrl+Shift+W | 新开 / 关闭终端 |
| Ctrl+Tab / Ctrl+Shift+Tab | 切换终端 |
| Ctrl+C / Ctrl+V | 终端里有选中时复制，没有就中断 / 粘贴 |
| Shift+Enter | 在智能体的输入框里换行 |
| Ctrl+S | 保存文件 |
| Shift+Alt+F | 格式化 |
| Esc | 关闭文件 |
| Ctrl+C / Ctrl+V / Ctrl+Z | 刚点过目录树时：复制、粘贴文件，撤销上一次操作 |

编辑器里的其他按键和 VS Code 基本一样。

删除的文件会移到 WSL（本机、服务器）的 `~/.cache/deck/trash`，保留 30 天。

## 开发

Windows 外壳用 Go 和 [Wails v3](https://v3.wails.io/)，界面用 TypeScript 和 [ghostty-web](https://github.com/coder/ghostty-web)、[CodeMirror](https://codemirror.net/)，跑终端的那头（WSL、本机、服务器）是 `wsl/` 里单独的 Go 程序。结构和规范见 [AGENTS.md](AGENTS.md)。

```sh
go vet ./... && go test -race ./...
(cd wsl && go vet ./... && go test -race ./...)
(cd ui && npx tsc --noEmit && npm test)
scripts/build.sh && scripts/verify.sh   # 开真窗口自测，带截图
```

旧的 WPF 版在 [`master` 分支](https://github.com/gslvly/deck/tree/master)。

## 许可证

[MIT](LICENSE)。语法高亮用到的第三方语言包，来源和许可证见 [ui/src/highlight/packs](ui/src/highlight/packs/README.md)。
