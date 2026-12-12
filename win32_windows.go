package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user         = windows.NewLazySystemDLL("user32.dll")
	kernel       = windows.NewLazySystemDLL("kernel32.dll")
	gdi          = windows.NewLazySystemDLL("gdi32.dll")
	shell        = windows.NewLazySystemDLL("shell32.dll")
	ole          = windows.NewLazySystemDLL("ole32.dll")
	moveMem      = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")
	defProc      = user.NewProc("DefWindowProcW")
	send         = user.NewProc("SendMessageW")
	createWindow = user.NewProc("CreateWindowExW")
	show         = user.NewProc("ShowWindow")
	focus        = user.NewProc("SetFocus")
	enable       = user.NewProc("EnableWindow")
	invalidate   = user.NewProc("InvalidateRect")
	drawText     = user.NewProc("DrawTextW")
	setText      = user.NewProc("SetWindowTextW")
	colorText    = gdi.NewProc("SetTextColor")
	selectObject = gdi.NewProc("SelectObject")
	drop         = gdi.NewProc("DeleteObject")
	makeBrush    = gdi.NewProc("CreateSolidBrush")
	fillRect     = user.NewProc("FillRect")
	dpi          = 96
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }
type msg struct {
	window  uintptr
	code    uint32
	w, l    uintptr
	time    uint32
	pt      point
	private uint32
}
type paintStruct struct {
	dc            uintptr
	erase         int32
	area          rect
	restore, more int32
	reserved      [32]byte
}
type drawItem struct {
	kind, id, item, action, state uint32
	hwnd, dc                      uintptr
	area                          rect
	data                          uintptr
}
type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	extra, windowExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

func wide(s string) *uint16            { return windows.StringToUTF16Ptr(s) }
func px(n int) int32                   { return int32((n*dpi + 48) / 96) }
func u(n int) uintptr                  { return uintptr(px(n)) }
func box(x, y, width, height int) rect { return rect{px(x), px(y), px(x + width), px(y + height)} }
func rgb(hex uintptr) uintptr          { return hex&0xff00 | (hex&255)<<16 | hex>>16 }
func paint(dc uintptr, r rect, color uintptr) {
	brush, _, _ := makeBrush.Call(rgb(color))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	drop.Call(brush)
}
func round(dc uintptr, r rect, radius int, color uintptr) {
	b, _, _ := makeBrush.Call(rgb(color))
	pen, _, _ := gdi.NewProc("GetStockObject").Call(8) // NULL_PEN
	prevPen, _, _ := selectObject.Call(dc, pen)
	prev, _, _ := selectObject.Call(dc, b)
	gdi.NewProc("RoundRect").Call(dc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom), u(radius*2), u(radius*2))
	selectObject.Call(dc, prev)
	selectObject.Call(dc, prevPen)
	drop.Call(b)
}
func font(size, weight int) uintptr {
	f, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	return f
}
func writeText(dc, f, color uintptr, r rect, str string, flags uintptr) {
	old, _, _ := selectObject.Call(dc, f)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	colorText.Call(dc, rgb(color))
	drawText.Call(dc, uintptr(unsafe.Pointer(wide(str))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800)
	selectObject.Call(dc, old)
}
func getText(hwnd uintptr) string {
	n, _, _ := user.NewProc("GetWindowTextLengthW").Call(hwnd)
	buf := make([]uint16, n+1)
	user.NewProc("GetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}
func message(owner uintptr, title, text string, flags uintptr) uintptr {
	ret, _, _ := user.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide(title))), flags)
	return ret
}
func copyCommand(hwnd uintptr) error {
	data, err := windows.UTF16FromString(consoleCommand)
	if err != nil {
		return err
	}
	ok, _, _ := user.NewProc("OpenClipboard").Call(hwnd)
	if ok == 0 {
		return errors.New("Clipboard busy. Please try again.")
	}
	defer user.NewProc("CloseClipboard").Call()
	h, _, _ := kernel.NewProc("GlobalAlloc").Call(2, uintptr(2*len(data)))
	if h == 0 {
		return errors.New("Unable to allocate clipboard memory.")
	}
	// The returned value is a native pointer into a movable Win32 allocation.
	if err := fillBlock(h, data); err != nil {
		kernel.NewProc("GlobalFree").Call(h)
		return err
	}
	ok, _, _ = user.NewProc("EmptyClipboard").Call()
	if ok != 0 {
		ok, _, _ = user.NewProc("SetClipboardData").Call(13, h)
	}
	if ok == 0 {
		kernel.NewProc("GlobalFree").Call(h)
		return errors.New("Could not copy the download command.")
	}
	return nil // Clipboard now owns h.
}

func fillBlock(h uintptr, data []uint16) error {
	p, _, err := kernel.NewProc("GlobalLock").Call(h)
	if p == 0 {
		return err
	}
	moveMem.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	kernel.NewProc("GlobalUnlock").Call(h)
	return nil
}

func chooseLibrary(hwnd uintptr) string {
	type browseInfo struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}
	var buf [windows.MAX_PATH]uint16
	bi := browseInfo{owner: hwnd, display: &buf[0], title: wide("Select your Steam library, its steamapps folder, or the installed game folder."), flags: 0x51}
	pidl, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer ole.NewProc("CoTaskMemFree").Call(pidl)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func main() {
	runtime.LockOSThread()
	lock, err := windows.CreateMutex(nil, false, wide("Global\\Phase2Rollback-1961460"))
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			message(0, appName, "Another copy is already open. Use that window to continue.", 0x40)
		} else {
			message(0, appName, err.Error(), 0x10)
		}
		return
	}
	user.NewProc("SetProcessDPIAware").Call()
	if fn := user.NewProc("GetDpiForSystem"); fn.Find() == nil {
		if n, _, _ := fn.Call(); n >= 96 && n <= 768 {
			dpi = int(n)
		}
	}
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := user.NewProc("LoadIconW").Call(instance, 101)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	class := windowClass{proc: syscall.NewCallback(windowProc), instance: instance, cursor: cursor, icon: icon, name: wide("ProjectPlaytimePhase2Switch")}
	class.size = uint32(unsafe.Sizeof(class))
	ok, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if ok == 0 {
		message(0, appName, err.Error(), 0x10)
		return
	}
	const style = 0x02ca0000 // Clip children, caption, system menu, minimize.
	var work rect
	user.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	if work.bottom > work.top && work.right > work.left {
		dpi = min(dpi, max(72, int((work.bottom-work.top-66)*96/winHeight)), max(72, int((work.right-work.left-24)*96/winWidth)))
	}
	r := box(0, 0, winWidth, winHeight)
	user.NewProc("AdjustWindowRect").Call(uintptr(unsafe.Pointer(&r)), style, 0)

	w, h := r.right-r.left, r.bottom-r.top
	x, y := work.left+max(0, (work.right-work.left-w)/2), work.top+max(0, (work.bottom-work.top-h)/2)
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(wide(appName))), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if hwnd == 0 {
		message(0, appName, err.Error(), 0x10)
		return
	}
	ui.setup(hwnd, instance, icon, class.name)
	show.Call(hwnd, 5)
	get := user.NewProc("GetMessageW")
	dialog := user.NewProc("IsDialogMessageW")
	translate := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	var m msg
	for {
		ret, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		target := hwnd
		if ui.editor != nil {
			target = ui.editor.hwnd
		}
		handled, _, _ := dialog.Call(target, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			translate.Call(uintptr(unsafe.Pointer(&m)))
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	if fieldBrush != 0 {
		drop.Call(fieldBrush)
	}
	for _, f := range ui.fonts {
		drop.Call(f)
	}
}
