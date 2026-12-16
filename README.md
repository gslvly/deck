# Deck

WSL 里做 AI 编程用的工作台：侧栏放多个工作台（文件夹），任意子文件夹右键开 bash，claude 要审批或做完时提醒。设计见 `docs/DESIGN.md`，进度见 `docs/TODO.md`。

- Windows 端 `win/`：WPF（.NET Framework 4.8.1，系统自带）+ Windows Terminal 原生终端控件，装在 `%LOCALAPPDATA%\Programs\Deck`
- WSL 端 `wsl/`：Go 单文件 `~/.local/bin/deck`（`bridge` / `hook` / `setup` / `open`）
- 状态和日志：`%LOCALAPPDATA%\Deck\`（`state.json`、`deck.log`）

## 安装 / 更新

```bash
cd ~/deck/wsl && go build -o ~/.local/bin/deck .   # WSL 端
~/deck/scripts/install.sh --kill                   # Windows 端（--kill 会关掉正在运行的 Deck）
deck setup                                         # 把审批/完成提醒的 hooks 合并进 ~/.claude/settings.json
deck setup --uninstall                             # 去掉这些 hooks，文件恢复原样
```

开始菜单里有 Deck，固定到任务栏后右键能看到最近工作台。WSL 里 `deck open [目录]` 把目录加到 Deck 侧栏。

资源管理器里文件夹上（或文件夹空白处）右键「使用 Deck 打开」：已经是工作台就切过去，不是就新建一个，Deck 没开会先启动。支持 `\\wsl.localhost\<发行版>\...` 和 `C:\...`（转成 `/mnt/c/...`）。菜单项由 Deck 启动时写进 `HKCU\Software\Classes\Directory\shell\Deck` 和 `Directory\Background\shell\Deck`；Windows 11 新版右键菜单里在「显示更多选项」下面。

## 测试

```bash
cd ~/deck/wsl && go test ./...      # WSL 端
~/deck/scripts/verify.sh            # 工作台、补全、单实例、启动恢复、Jump List
~/deck/scripts/verify-signals.sh    # 三种场景下的提醒
~/deck/scripts/verify-polish.sh     # 按键、拖放、字号、窗口位置（会模拟真实鼠标键盘）
~/deck/scripts/verify-preview.sh    # 文件预览抽屉、资源树 Ctrl+C（不用安装，不关正在用的 Deck）
```

`verify.sh` / `verify-signals.sh` / `verify-polish.sh` 默认测已安装的 Deck；设 `DECK_EXE=<路径>/Deck.exe` 可以测还没安装的构建。

Windows 端测试会在桌面上真实开窗口，截图在 `win/out/`。用独立的数据目录，不影响正在用的 Deck；但 install.sh --kill 会关掉它。
