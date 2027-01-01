package cargo

import (
	"context"
	"errors"
	"io"
	"path"
	"strings"
	"sync"

	"deckweb/shell/proc"
)

// PackScript 在那头把 file 打成一个 tar 流，里面的名字都以 ./ 加它自己的名字开头。
// GNU 的 tar 发现文件在打包时变了（比如正在写的日志）会退出 1，内容是全的，不算失败；别家的 1 是真出错。
func PackScript(file string) string {
	return "tar -cf - -C " + proc.Quote(path.Dir(file)) + " " + proc.Quote("./"+path.Base(file)) +
		" || { [ $? = 1 ] && tar --version 2>/dev/null | grep -q GNU; }"
}

// TarError 用 tar 自己说的原因。GNU 的最后一行只说「前面有错」，没有用。
func TarError(err error, said *proc.Tail) error {
	if err == nil {
		return nil
	}
	lines := strings.Split(said.String(), "\n")
	if n := len(lines); n > 1 && strings.Contains(lines[n-1], "previous errors") {
		return errors.New(strings.TrimPrefix(strings.TrimSpace(lines[n-2]), "tar: "))
	}
	return proc.Because(err, said)
}

// Ferry 把 from 那台上的 file 传到 to 那台的 stage 文件夹里，返回到了哪。
// 两头直接接起来，不在这台电脑上落地：Windows 的盘存不下权限、链接，有的名字也不让用。
// modes 是假的时候，那头的权限不作数（比如 WSL 里看到的 Windows 盘，全都可执行）。
func Ferry(ctx context.Context, from, to proc.Remote, file, stage string, modes bool, job *Job) (string, error) {
	var fromSaid, toSaid proc.Tail
	src, err := from.Start(PackScript(file), &fromSaid)
	if err != nil {
		return "", err
	}
	dst, err := to.Start("exec tar -xof - -C "+proc.Quote(stage), &toSaid)
	if err != nil {
		src.Kill()
		_ = src.Wait()
		return "", err
	}
	var kill sync.Once
	halt := func() { kill.Do(func() { src.Kill(); dst.Kill() }) }
	defer context.AfterFunc(ctx, halt)()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		_, _ = io.Copy(io.Discard, dst.Out)
	}()

	relayed := relay(dst.In, src.Out, path.Base(file), modes, job)
	if relayed != nil {
		src.Kill()
	}
	_, _ = io.Copy(io.Discard, src.Out) // tar 末尾还有一截补齐的，不读完那头结束不了
	_ = src.In.Close()
	sent := TarError(src.Wait(), &fromSaid)
	if sent != nil && relayed == nil {
		dst.Kill() // 少了东西，不能当成传完了
	}
	_ = dst.In.Close()
	<-drained
	got := TarError(dst.Wait(), &toSaid)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case relayed != nil && got != nil && toSaid.String() != "": // 那头先停的，它知道为什么，比如盘满了
		return "", errors.New("没传过去：" + got.Error())
	case sent != nil && fromSaid.String() != "":
		return "", errors.New("没传过来：" + sent.Error())
	}
	if err := errors.Join(relayed, sent, got); err != nil {
		return "", errors.New("没传完：" + err.Error())
	}
	return path.Join(stage, path.Base(file)), nil
}
