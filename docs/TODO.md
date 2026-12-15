# TODO

- [ ] 1. 骨架：Windows 端能编译（优先在 WSL 里装 .NET SDK 到 ~/.dotnet，SDK 风格项目 net48 + UseWPF + EnableWindowsTargeting；走不通再用系统自带的 csc.exe），一个窗口里用 Terminal.Wpf 控件跑一个 bash 会话（暂时连 ~/termhub/server/server.js）。装到 %LOCALAPPDATA%\Programs\Deck。
- [ ] 2. Bridge：Go 实现 deck bridge / hook / open，协议兼容旧 server.js 并加信号事件，有 Go 测试。
- [ ] 3. 主窗口：侧栏多工作台 + 资源树 + 按工作台分组的会话标签 + 文件夹计数徽标 + 右键菜单，切到 Go bridge（bridge 补上会话 cwd）。
- [ ] 4. 添加工作台（最近记录、路径补全）、启动时恢复工作台、Jump List、单实例。
- [ ] 5. 信号与提醒：安装 Claude Code hooks、标签状态点、横幅、右下角提醒、任务栏闪烁。
- [ ] 6. 打磨：复制粘贴、Shift+Enter、字号、图标、记住窗口位置。
- [ ] 7. 验收；删掉旧 Electron 版 TermHub。
