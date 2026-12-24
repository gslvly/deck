package main

// 这里用的是 GNU 版 cp、mv 的参数，macOS 自带的不认，那边的在 filetool_darwin.go。

// copyTree 用 cp 复制到还不存在的 dst：保留修改时间和里面的符号链接；src 自己是链接时复制它指向的内容。
func copyTree(src, dst string) error {
	args := []string{"-RHT", "--preserve=timestamps"}
	if onWindowsDisk(src) {
		// Windows 盘上的文件看起来都是可执行的，不能带过来
		args = append(args, "--no-preserve=mode")
	}
	return runFileTool("cp", append(args, "--", src, dst)...)
}

// move 用 mv 移到还不存在的 to；不在同一块盘上时，mv 会先全部复制过去再删原来的。
func move(from, to string) error { return runFileTool("mv", "-T", "--", from, to) }
