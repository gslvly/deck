package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Options 是命令行参数。再次启动时，新进程的参数会转给已经开着的那个，也用它来解析。
type Options struct {
	Distro, Bridge, Selftest, Part string
	SSH                            string // 连 SSH 主机，不连本机（WSL）
	Background                     bool
	Hidden                         bool   // 只显示右下角入口，开机自启时用
	Folder                         string // 要打开的文件夹，可以是 Windows 路径
}

// parseOptions 解析参数（不含程序名）。
func parseOptions(args []string) (o Options, err error) {
	f := flag.NewFlagSet("DeckWeb", flag.ContinueOnError)
	f.StringVar(&o.Distro, "distro", "", "WSL 发行版，不给就用 config.json 里的")
	f.StringVar(&o.Bridge, "bridge", "", "用那头的哪个 deck，不给就用装好的")
	f.StringVar(&o.SSH, "ssh", "", "连这台 SSH 主机，写法和 ssh 命令一样")
	f.StringVar(&o.Selftest, "selftest", "", "自测：把结果写到这个文件")
	f.StringVar(&o.Part, "part", "", "自测哪一部分：terminal、folders、agents、preview、markdown、explorer、autostart、dock、places 或 remote")
	f.BoolVar(&o.Background, "background", false, "不抢焦点（自测用）")
	f.BoolVar(&o.Hidden, "hidden", false, "启动后只显示右下角入口")
	open := f.String("open", "", "要打开的文件夹，URL 编码（任务栏「最近工作台」里用的）")
	if err = f.Parse(args); err != nil {
		return o, err
	}
	o.Folder = f.Arg(0)
	if *open != "" {
		o.Folder, err = url.PathUnescape(*open)
	}
	return o, err
}

// withConfig 用安装时写的 config.json 补上命令行没给的，这样直接双击、从快捷方式都能启动。
func (o Options) withConfig(path string) (Options, error) {
	if o.SSH != "" || o.Distro != "" && o.Bridge != "" {
		return o, nil
	}
	c, err := readConfig(path)
	if o.Distro == "" {
		o.Distro = c.Distro
	}
	if o.Bridge == "" {
		o.Bridge = c.Bridge
	}
	if o.Distro == "" || o.Bridge == "" {
		return o, fmt.Errorf("%s 里没有写 WSL 发行版和 deck 的位置，重新安装一次就好（%v）", path, err)
	}
	return o, nil
}

type config struct{ Distro, Bridge string }

func readConfig(path string) (c config, err error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	return c, err
}

// openCommand 是资源管理器右键要运行的命令，%V 会换成点的那个文件夹。
func (o Options) openCommand(exe string) string { return o.command(exe, "%V") }

// startCommand 是登录后自动运行的命令。
func (o Options) startCommand(exe string) string { return o.command(exe, "--hidden") }

// command 拼出再次启动自己的命令，命令行给过的参数照样带上。
func (o Options) command(exe, last string) string {
	args := []string{exe}
	if o.Distro != "" {
		args = append(args, "--distro", o.Distro)
	}
	if o.Bridge != "" {
		args = append(args, "--bridge", o.Bridge)
	}
	if o.SSH != "" {
		args = append(args, "--ssh", o.SSH)
	}
	if o.Selftest != "" {
		args = append(args, "--selftest", o.Selftest, "--part", o.Part)
	}
	return `"` + strings.Join(append(args, last), `" "`) + `"`
}
