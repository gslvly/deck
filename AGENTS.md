# Deck（Go + Web 重做版）

Windows 外壳（Go + Wails v3，WebView2）+ 界面（`ui/`，TypeScript + Vite + xterm.js，不用前端框架）+ WSL 端 `deck bridge`。
待办见 `docs/TODO.md`。旧 WPF 版已删：功能长什么样、踩过什么坑看 `docs/DESIGN-wpf.md`，源码在 GitHub `gslvly/deck`。

## 结构

- `bridge.go` 连 WSL 端；WSL 端是 `wsl/`，单独的 Go 模块，请求和事件的定义在里面的 `bridge.go`、`protocol.go`。
- `hub.go` 是中枢：会话、提醒、两个页面（主窗口 `ui/index.html`、右下角入口 `ui/dock.html`）都归它管。
- **状态归 Go 管，页面只照着显示**：主窗口关掉只是收起来，页面会被降速，不能靠它记事或计时。
- 只能在 Windows 上跑的代码放 `*_windows.go`，其余的要能在 Linux 上单测。
- 安装用 `scripts/install.sh`：装成 `Programs\Deck\Deck.exe`，接替旧版的快捷方式和右键菜单；连哪个发行版、用哪个 deck 写在旁边的 `config.json`。
- 图标在 `rsrc_windows_amd64.syso` 里，编译时自动带上；换图标用 `go-winres simply --arch amd64 --manifest none --icon assets/icon.png --out rsrc` 重新生成。
- 设置存在 `%APPDATA%\DeckWeb\settings.json`（`settings.go`）。

## 代码规范

- 每个源码文件不超过 500 行；快超出时按职责拆成多个对象，不是把代码挪个文件。
- 优先用组合：外层创建子对象并接线；子对象只做一件事，用回调或事件报告，不认识外层。
- 界面文字、注释用简体中文，短句，说人话。不加没人要的功能和依赖。

## 检查

```
go vet ./... && GOOS=windows go vet ./... && gofmt -l . && go test -race ./...
(cd wsl && go vet ./... && go test -race ./...)
(cd ui && npx tsc --noEmit && npm test)
scripts/build.sh && scripts/verify.sh     # 真窗口自测，约 20 秒，带截图
```

新功能要有单测；看得见的功能要加进自测（`ui/src/selftest*.ts`），并看一眼截图。

## 别动

- 用户正在用的 Deck 进程和 `deck bridge` 进程；不运行 `scripts/install.sh`（带 `--check` 的可以），不碰 `%LOCALAPPDATA%\Programs`。
- 端口 8686、8688 上的服务。
- 不提交 git，除非用户要求。
