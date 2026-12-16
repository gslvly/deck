# TODO

- [x] 1. 骨架：Windows 端能编译（优先在 WSL 里装 .NET SDK 到 ~/.dotnet，SDK 风格项目 net48 + UseWPF + EnableWindowsTargeting；走不通再用系统自带的 csc.exe），一个窗口里用 Terminal.Wpf 控件跑一个 bash 会话（暂时连 ~/termhub/server/server.js）。装到 %LOCALAPPDATA%\Programs\Deck。
- [x] 2. Bridge：Go 实现 deck bridge / hook / open，协议兼容旧 server.js 并加信号事件，有 Go 测试。
- [x] 3. 主窗口：侧栏多工作台 + 资源树 + 按工作台分组的会话标签 + 文件夹计数徽标 + 右键菜单，切到 Go bridge。
- [x] 4. 添加工作台（最近记录、路径补全）、启动时恢复工作台、Jump List、单实例。
- [x] 5a. WSL 端补充：info 返回每个会话的当前目录；`deck setup` 把 hooks 合并进 ~/.claude/settings.json（幂等、不动已有 hooks、可卸载）。
- [x] 5b. 信号与提醒（Windows 端）：标签状态点、横幅、右下角提醒、任务栏闪烁。
- [x] 6. 打磨：复制粘贴、Shift+Enter、字号、图标、记住窗口位置。
- [ ] 7. 验收（待用户手测中文输入法、真实审批提醒）；旧 Electron 版 TermHub 已于 12-15 删除。
- [x] 8. 资源管理器右键「使用 Deck 打开」；双击文件夹不再开 bash。
- [x] 9. 单击文件右侧抽屉预览（bridge 加 read）；资源树有焦点时 Ctrl+C 复制文件不再中断终端；源码按功能拆分，单文件不超过 500 行。
