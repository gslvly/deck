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

## 测试

```bash
cd ~/deck/wsl && go test ./...      # WSL 端
~/deck/scripts/verify.sh            # 工作台、补全、单实例、启动恢复、Jump List
~/deck/scripts/verify-signals.sh    # 三种场景下的提醒
~/deck/scripts/verify-polish.sh     # 按键、拖放、字号、窗口位置
```

Windows 端测试会在桌面上真实开窗口，截图在 `win/out/`。用独立的数据目录，不影响正在用的 Deck；但 install.sh --kill 会关掉它。
