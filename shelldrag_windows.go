package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 系统的拖放（OLE）。文件交给外壳包装，所以资源管理器、微信、浏览器收到的和从资源管理器里拖过去的一样；
// 这里只实现「拖的那一方」要回答的两个问题：接着拖、放下还是取消，光标用什么样子。

var (
	shell32dll        = windows.NewLazySystemDLL("shell32.dll")
	shellItemFromPath = shell32dll.NewProc("SHCreateItemFromParsingName")
	shellDoDragDrop   = shell32dll.NewProc("SHDoDragDrop")

	ole32dll        = windows.NewLazySystemDLL("ole32.dll")
	oleInitialize   = ole32dll.NewProc("OleInitialize")
	oleUninitialize = ole32dll.NewProc("OleUninitialize")

	iidUnknown    = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidDropSource = windows.GUID{Data1: 0x121, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidDataObject = windows.GUID{Data1: 0x10E, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellItem  = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	// BHID_DataObject：向外壳要一个装着这个文件的数据对象
	asDataObject = windows.GUID{Data1: 0xb8c0bd9f, Data2: 0xed24, Data3: 0x455c, Data4: [8]byte{0x83, 0xe6, 0xd5, 0x39, 0x0c, 0x4f, 0xe8, 0xc4}}
)

// 拖的那一方的回答
const (
	dragGoOn   = 0
	dragDrop   = 0x00040100 // DRAGDROP_S_DROP
	dragCancel = 0x00040101 // DRAGDROP_S_CANCEL
	useCursors = 0x00040102 // DRAGDROP_S_USEDEFAULTCURSORS
	noSuchFace = 0x80004002 // E_NOINTERFACE

	leftDown = 1 // MK_LBUTTON，左右键对调了也是主键
)

// comObject 是系统给的一个 COM 对象，按第几个方法来调。
type comObject struct{ methods *[16]uintptr }

func (o *comObject) call(method int, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hr
}

func (o *comObject) release() { o.call(2) }

func failed(hr uintptr) bool { return int32(hr) < 0 }

// shellHandler 找到 file，向外壳要它的一个接口。
func shellHandler(file string, handler, iid *windows.GUID) (*comObject, error) {
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return nil, err
	}
	var item, out *comObject
	if hr, _, _ := shellItemFromPath.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); failed(hr) {
		return nil, syscall.Errno(hr)
	}
	defer item.release()
	const bindToHandler = 3
	hr := item.call(bindToHandler, 0, uintptr(unsafe.Pointer(handler)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if failed(hr) {
		return nil, syscall.Errno(hr)
	}
	return out, nil
}

// dropSource 是交给系统的 IDropSource。第一个字段必须是方法表。
type dropSource struct {
	methods *[5]uintptr
	next    func(esc, held, accepted bool) uintptr
	effect  uint32 // 指着的地方打算怎么收，0 是不收
}

var dropSourceMethods = [5]uintptr{
	syscall.NewCallback(func(s *dropSource, iid *windows.GUID, out *unsafe.Pointer) uintptr {
		if *iid != iidUnknown && *iid != iidDropSource {
			*out = nil
			return noSuchFace
		}
		*out = unsafe.Pointer(s)
		return 0
	}),
	// 不计数：shellDrag 返回之前它一直在，返回以后系统也不再用它
	syscall.NewCallback(func(*dropSource) uintptr { return 1 }),
	syscall.NewCallback(func(*dropSource) uintptr { return 1 }),
	syscall.NewCallback(func(s *dropSource, esc, keys uintptr) uintptr {
		return s.next(int32(esc) != 0, keys&leftDown != 0, s.effect != 0)
	}),
	syscall.NewCallback(func(s *dropSource, effect uintptr) uintptr {
		s.effect = uint32(effect)
		return useCursors
	}),
}

// shellDrag 拖着 file，一直到放下或取消才返回，返回放下了没有。只在界面线程里调用，期间消息照常处理。
// 只让对方复制，不让移走：同一块盘上资源管理器默认是移动。
func shellDrag(hwnd uintptr, file string, next func(esc, held, accepted bool) uintptr) (bool, error) {
	// Wails 在界面线程上只开了 COM，拖放还要开 OLE，不然报「CoInitialize has not been called」
	if hr, _, _ := oleInitialize.Call(0); failed(hr) {
		return false, errors.New("拖不出去：" + syscall.Errno(hr).Error())
	}
	defer func() { _, _, _ = oleUninitialize.Call() }()
	data, err := shellHandler(file, &asDataObject, &iidDataObject)
	if err != nil {
		return false, errors.New("拖不出去：" + err.Error())
	}
	defer data.release()
	source := &dropSource{methods: &dropSourceMethods, next: next}
	defer runtime.KeepAlive(source)
	var effect uint32
	const copyOnly = 1
	hr, _, _ := shellDoDragDrop.Call(hwnd, uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(source)), copyOnly, uintptr(unsafe.Pointer(&effect)))
	if failed(hr) {
		return false, errors.New("拖不出去：" + syscall.Errno(hr).Error())
	}
	return hr == dragDrop && effect != 0, nil
}
