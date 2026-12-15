# Deck：WSL 里做 AI 编程用的工作台

只管三件事：打开一个文件夹当工作台、在里面任意子文件夹开 bash、AI 要审批或做完时提醒我。代码和 AI 工具都在 WSL 里，Windows 端只是壳。

## 名词

| 名词 | 意思 |
|---|---|
| 工作台 Workspace | 一个根文件夹（WSL 路径）。一个窗口里可以同时开多个工作台 |
| 侧栏 Sidebar | 窗口左侧，列出所有打开的工作台，每个工作台可展开成资源树 |
| 资源树 Explorer | 工作台下的文件夹和文件 |
| 会话 Session | 一个终端（用户的登录 shell），开在某个文件夹下，属于某个工作台，右侧一个标签 |
| 智能体 Agent | 会话里跑的 claude / codex 等 |
| 信号 Signal | 智能体的状态变化：待审批 Approval、已完成 Done |
| 提醒 Toast | 右下角弹窗 |
| 桥 Bridge | WSL 端常驻进程，管终端、读目录、收信号 |

## 架构

```
Deck.exe（Windows，WPF + .NET Framework 4.8.1，系统自带，不装运行时）
   终端渲染：Windows Terminal 的原生控件 Microsoft.Terminal.Wpf（~/termhub-dl/nuget/terminal.wpf.1.25.nupkg）
   │ wsl.exe -d <发行版> --exec ~/.local/bin/deck bridge
   │ stdin/stdout，每行一个 JSON；协议沿用 ~/termhub/server/server.js，在它基础上加信号事件
deck（WSL，Go 单文件）
   deck bridge   pty 会话、目录列表与变化监听、前台进程名、信号
   deck hook     给 Claude Code hooks 调用，读 stdin 的事件 JSON，经 unix socket 交给 bridge
   deck open     在 Deck 里打开某个目录（命令行入口）
```

- 只有一个主窗口、一个 bridge。再次启动（任务栏跳转列表、`deck open`）用命名管道转给已在运行的进程，把目录作为工作台加进侧栏。
- 每个会话的环境变量带 `DECK_SESSION=<id>`，hook 靠它知道信号属于哪个会话；不在 Deck 里跑的 claude 调 hook 时直接退出，不影响别处。
- 信号来源：Claude Code 的 `Notification`（permission_prompt = 待审批）和 `Stop`（= 已完成）hooks；兜底解析终端输出里的 OSC 9 / OSC 777 通知（codex 等）。
- 安装 hooks 时合并进 `~/.claude/settings.json`，不覆盖用户已有的 hooks。

## 交互

- 主窗口：左侧栏 + 右侧会话区。
- 侧栏：
  - 顶部“+ 添加工作台”：最近工作台列表（可搜索），输入框支持 `~/`、`/` 路径补全，回车添加。
  - 下面是所有打开的工作台，每个是一个可折叠的根节点，展开就是它的资源树（懒加载、文件变化自动刷新）。可拖动排序。
  - 计数徽标：工作台和资源树里的文件夹右侧显示它下面（含子文件夹）有几个智能体在跑，按会话当前所在目录算（bridge 读 shell 的 cwd 和前台进程）。没有智能体时显示会话数（灰色）。有待审批时徽标变琥珀色，有未读的已完成变绿色。一眼看出哪个项目在等我。
  - 关闭工作台（行上右键）会关掉它的所有会话，有程序在跑要确认。
- 会话区：顶部标签栏显示当前工作台的全部会话，Ctrl+Tab / Ctrl+Shift+Tab 切换（Tab 本身留给 shell 补全）。点侧栏里哪个工作台（或它下面的任意节点），会话区就切到那个工作台；点文件夹的计数徽标直接跳到在那个文件夹里的会话。其他工作台的会话在后台继续跑。
- 新添加的工作台自动在根目录开一个会话。
- 右键文件夹：在此打开 bash / 复制路径 / 在资源管理器中打开。
- 标签：目录名 + 正在运行的程序 + 状态点（琥珀 = 待审批，绿 = 已完成，未读才显示）。有程序在跑时关闭要确认。
- 提醒规则：
  - 窗口在前台且正在看这个会话：只更新状态点，不打扰。
  - 窗口在前台但在看别的会话或别的工作台：窗口顶部横幅。
  - 窗口最小化或不在前台：右下角提醒 + 任务栏图标闪烁。
  - 点提醒跳到对应工作台和会话。待审批的提醒不自动消失；已完成的 8 秒后消失。
- 退出时记住打开了哪些工作台和窗口位置，下次启动恢复工作台（会话不恢复，每个工作台重新开一个根目录会话）。
- 任务栏右键：最近工作台（Jump List）。

## 视觉

深色、克制，接近 Windows Terminal。界面字体 Segoe UI / 微软雅黑，终端字体 MesloLGS Nerd Font Mono（没有就 Cascadia Mono），配色 Campbell。只用两个状态色：琥珀 #E5A50A（待审批）、绿 #3FB950（已完成），强调色 #4C8DFF。

## 目录

```
win/      Windows 端（C#）
wsl/      WSL 端（Go）
scripts/  构建、安装
docs/     本文件和 TODO
```

## 参考

旧 Electron 版在 `~/termhub`（只看不改）：`server/server.js` 的协议和前台进程检测，`app/` 里的交互细节，`scripts/mkicon.js` 生成图标。
