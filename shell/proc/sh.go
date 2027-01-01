package proc

import "strings"

// InShell 让那头用 sh 运行 script。不管用户的登录 shell 是哪种，写法都一样。
func InShell(script string) string { return "exec sh -c " + Quote(script) }

func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
