// Copyright 2026 The ggfx Authors
// SPDX-License-Identifier: Apache-2.0

package glfw

import (
	"fmt"
	"golang.org/x/sys/windows"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	dropOLE             = windows.NewLazySystemDLL("ole32.dll")
	dropKernel32        = windows.NewLazySystemDLL("kernel32.dll")
	dropOleInitialize   = dropOLE.NewProc("OleInitialize")
	dropOleUninitialize = dropOLE.NewProc("OleUninitialize")
	dropRegister        = dropOLE.NewProc("RegisterDragDrop")
	dropRevoke          = dropOLE.NewProc("RevokeDragDrop")
	dropReleaseMedium   = dropOLE.NewProc("ReleaseStgMedium")
	dropGlobalAlloc     = dropKernel32.NewProc("GlobalAlloc")
	dropGlobalFree      = dropKernel32.NewProc("GlobalFree")
)

var dropTargets sync.Map                          // native stub uintptr -> *dropTarget
var windowDropTargets = map[*Window]*dropTarget{} // main thread only

type dropTarget struct {
	stub   uintptr // native GlobalAlloc'd [8]uintptr: [0]=&[1], [1..7]=COM vtable (zero Go pointers)
	refs   atomic.Uint32
	mu     sync.Mutex
	window *Window
	paths  []string
	x, y   float64
}

var dropVtable = [7]uintptr{
	syscall.NewCallback(dropQueryInterface), syscall.NewCallback(dropAddRef), syscall.NewCallback(dropRelease),
	dropEnterCallback(), dropOverCallback(), syscall.NewCallback(dropLeave), dropCallback(),
}

var dropIID = windows.GUID{Data1: 0x122, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var unknownIID = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

func dropObject(self uintptr) *dropTarget {
	v, ok := dropTargets.Load(self)
	if !ok {
		return nil
	}
	return v.(*dropTarget)
}

func dropQueryInterface(self uintptr, iid *windows.GUID, result *uintptr) uintptr {
	if result == nil {
		return 0x80004003
	}
	*result = 0
	if iid != nil && (*iid == dropIID || *iid == unknownIID) {
		*result = self
		dropAddRef(self)
		return 0
	}
	return 0x80004002
}

func dropAddRef(self uintptr) uintptr {
	if d := dropObject(self); d != nil {
		return uintptr(d.refs.Add(1))
	}
	return 0
}

func dropRelease(self uintptr) uintptr {
	d := dropObject(self)
	if d == nil {
		return 0
	}
	for {
		cur := d.refs.Load()
		if cur == 0 {
			return 0
		}
		if d.refs.CompareAndSwap(cur, cur-1) {
			if cur == 1 {
				dropTargets.Delete(self)
				dropGlobalFree.Call(self)
			}
			return uintptr(cur - 1)
		}
	}
}

func allocDropStub() uintptr {
	const gptr = 0x0040 // GMEM_FIXED | GMEM_ZEROINIT
	ptr, _, _ := dropGlobalAlloc.Call(gptr, unsafe.Sizeof([8]uintptr{}))
	if ptr == 0 {
		return 0
	}
	slots := (*[8]uintptr)(unsafe.Pointer(ptr))
	slots[0] = ptr + unsafe.Sizeof(uintptr(0))
	copy(slots[1:], dropVtable[:])
	return ptr
}

func (w *Window) platformEnableDrag() error {
	if w.native.drag == nil {
		w.destroyDropTarget()
		return nil
	}
	if windowDropTargets[w] != nil {
		return nil
	}
	hr, _, _ := dropOleInitialize.Call(0)
	if int32(hr) < 0 {
		return fmt.Errorf("glfw: OleInitialize: HRESULT %#x", uint32(hr))
	}
	ptr := allocDropStub()
	if ptr == 0 {
		dropOleUninitialize.Call()
		return fmt.Errorf("glfw: GlobalAlloc failed for drop target")
	}
	d := &dropTarget{stub: ptr, window: w}
	d.refs.Store(1)
	dropTargets.Store(ptr, d)
	hr, _, _ = dropRegister.Call(uintptr(w.platform.handle), ptr)
	if int32(hr) < 0 {
		dropRelease(ptr)
		dropOleUninitialize.Call()
		return fmt.Errorf("glfw: RegisterDragDrop: HRESULT %#x", uint32(hr))
	}
	windowDropTargets[w] = d
	return nil
}

func (w *Window) destroyDropTarget() {
	if d := windowDropTargets[w]; d != nil {
		dropRevoke.Call(uintptr(w.platform.handle))
		delete(windowDropTargets, w)
		d.mu.Lock()
		d.window = nil
		d.paths = nil
		d.mu.Unlock()
		dropRelease(d.stub)
		dropOleUninitialize.Call()
	}
}

func dropPaths(data uintptr) []string {
	if data == 0 {
		return nil
	}
	// FORMATETC and STGMEDIUM use pointer-sized alignment on each architecture.
	format := struct {
		format uint16
		target uintptr
		aspect uint32
		index  int32
		medium uint32
	}{format: 15, aspect: 1, index: -1, medium: 1} // CF_HDROP, DVASPECT_CONTENT, TYMED_HGLOBAL
	medium := struct {
		kind   uint32
		handle uintptr
		owner  uintptr
	}{}
	vtable := *(*[12]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(data))))
	hr, _, _ := syscall.SyscallN(vtable[3], data, uintptr(unsafe.Pointer(&format)), uintptr(unsafe.Pointer(&medium)))
	if int32(hr) < 0 {
		return nil
	}
	defer dropReleaseMedium.Call(uintptr(unsafe.Pointer(&medium)))
	if medium.kind != 1 || medium.handle == 0 {
		return nil
	}
	h := _HDROP(medium.handle)
	n := _DragQueryFileW(h, 0xffffffff, nil)
	paths := make([]string, 0, n)
	for i := range n {
		buf := make([]uint16, _DragQueryFileW(h, i, nil)+1)
		_DragQueryFileW(h, i, buf)
		paths = append(paths, windows.UTF16ToString(buf))
	}
	return paths
}

func (d *dropTarget) sendLocked(phase int, x, y int32, effect *uint32) {
	if effect != nil {
		*effect &= 1
	} // only copying files is supported
	if d.window == nil || len(d.paths) == 0 {
		if effect != nil {
			*effect = 0
		}
		return
	}
	p := _POINT{x: x, y: y}
	if err := _ScreenToClient(d.window.platform.handle, &p); err != nil {
		if effect != nil {
			*effect = 0
		}
		return
	}
	d.x, d.y = float64(p.x), float64(p.y)
	if f := d.window.native.drag; f != nil {
		f(phase, d.x, d.y, d.paths)
	}
}

func dropEnter(self, data uintptr, x, y int32, effect *uint32) uintptr {
	if d := dropObject(self); d != nil {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.paths = dropPaths(data)
		d.sendLocked(DragEntered, x, y, effect)
	}
	return 0
}

func dropOver(self uintptr, x, y int32, effect *uint32) uintptr {
	if d := dropObject(self); d != nil {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.sendLocked(DragMoved, x, y, effect)
	}
	return 0
}

func dropLeave(self uintptr) uintptr {
	if d := dropObject(self); d != nil {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.window != nil && len(d.paths) > 0 {
			if f := d.window.native.drag; f != nil {
				f(DragExited, d.x, d.y, nil)
			}
		}
		d.paths = nil
	}
	return 0
}

func dropFiles(self, data uintptr, x, y int32, effect *uint32) uintptr {
	if d := dropObject(self); d != nil {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.window != nil {
			hadPaths := len(d.paths) > 0
			d.paths = dropPaths(data)
			d.sendLocked(DragMoved, x, y, effect)
			if len(d.paths) > 0 && effect != nil && *effect != 0 {
				d.window.inputCursorPos(d.x, d.y, getKeyMods())
				d.window.inputDrop(d.paths)
			}
			if hadPaths || len(d.paths) > 0 {
				if f := d.window.native.drag; f != nil {
					f(DragEnded, d.x, d.y, nil)
				}
			}
			d.paths = nil
		}
	}
	return 0
}
