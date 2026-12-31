package main

import (
	"errors"
	"sync"

	"golang.org/x/sys/unix"
)

// nameWatch 盯目录里名字的增减：新建、删除、改名。
// fsnotify 在 macOS 上打开软链接时会跟到目标去，链接自己被删、改了指向，它一个事件都不报，只能另外问系统。
type nameWatch struct {
	mu       sync.Mutex
	kq       int
	fds      map[string]int // 目录 -> 打开的描述符
	dirs     map[int]string
	onChange func(dir string)
	closed   bool
	done     chan struct{}
}

func newNameWatch(onChange func(dir string)) (*nameWatch, error) {
	kq, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(kq)
	n := &nameWatch{kq: kq, fds: map[string]int{}, dirs: map[int]string{}, onChange: onChange, done: make(chan struct{})}
	// 编号 0 的 EVFILT_USER 留给 Close 叫醒 loop
	if err := n.control(0, unix.EVFILT_USER, unix.EV_ADD|unix.EV_CLEAR, 0); err != nil {
		unix.Close(kq)
		return nil, err
	}
	go n.loop()
	return n, nil
}

func (n *nameWatch) control(ident, filter, flags int, fflags uint32) error {
	var ev [1]unix.Kevent_t
	unix.SetKevent(&ev[0], ident, filter, flags)
	ev[0].Fflags = fflags
	_, err := unix.Kevent(n.kq, ev[:], nil, nil)
	return err
}

// Add 盯不上就算了，别的变化还有 fsnotify 报。
func (n *nameWatch) Add(dir string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.fds[dir]; ok || n.closed {
		return
	}
	fd, err := unix.Open(dir, unix.O_EVTONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	if err := n.control(fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR, unix.NOTE_WRITE); err != nil {
		unix.Close(fd)
		return
	}
	n.fds[dir], n.dirs[fd] = fd, dir
}

func (n *nameWatch) Remove(dir string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if fd, ok := n.fds[dir]; ok {
		unix.Close(fd) // 关掉就不再报了
		delete(n.fds, dir)
		delete(n.dirs, fd)
	}
}

func (n *nameWatch) Close() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closed = true
	_ = n.control(0, unix.EVFILT_USER, 0, unix.NOTE_TRIGGER)
	n.mu.Unlock()
	<-n.done
	for _, fd := range n.fds {
		unix.Close(fd)
	}
	unix.Close(n.kq)
}

func (n *nameWatch) loop() {
	defer close(n.done)
	events := make([]unix.Kevent_t, 16)
	for {
		count, err := unix.Kevent(n.kq, nil, events, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		} else if err != nil {
			return
		}
		for _, ev := range events[:count] {
			n.mu.Lock()
			dir, ok := n.dirs[int(ev.Ident)]
			closed := n.closed
			n.mu.Unlock()
			if closed {
				return
			}
			if ok && ev.Filter == unix.EVFILT_VNODE {
				n.onChange(dir) // 不能拿着锁叫：那头会回来 Add、Remove
			}
		}
	}
}
