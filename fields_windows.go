package main

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"
)

type fieldView struct {
	keys, value, mode uintptr
	settings          []iniSetting
	selected          int
	raw               bool
	buf               string
}

func (e *editorWindow) buildFields() {
	e.mode = button(e.hwnd, idMode, "Full INI", 365, 138, 121, 48)
	e.keys = newControl(e.hwnd, idKeys, "LISTBOX", "", 33, 223, 322, 271, 0x200101, 0, body)
	e.value = newControl(e.hwnd, idValue, "EDIT", "", 395, 361, 352, 34, 0x80, 0x200, body)
	send.Call(e.value, 0xc5, maxINI*2, 0)
	send.Call(e.value, 0xd3, 3, u(6)|(u(6)<<16))
	show.Call(e.mode, 5)
}
func (e *editorWindow) fieldMode(raw bool) {
	e.loading = true
	defer func() { e.loading = false; invalidate.Call(e.hwnd, 0, 0) }()
	e.buf = getText(e.text)
	if !raw {
		e.settings = parseSettings(e.buf)
		if len(e.settings) == 0 {
			raw = true
		}
	}
	e.raw = raw
	if raw {
		put(e.mode, "Settings")
		show.Call(e.keys, 0)
		show.Call(e.value, 0)
		show.Call(e.text, 5)
	} else {
		show.Call(e.text, 0)
		show.Call(e.keys, 5)
		show.Call(e.value, 5)
		put(e.mode, "Full INI")
		send.Call(e.keys, 0x184, 0, 0)
		counts := map[string]int{}
		for _, setting := range e.settings {
			k := setting.key
			counts[k]++
			if counts[k] > 1 {
				k = fmt.Sprintf("%s   (%d)", k, counts[k])
			}
			send.Call(e.keys, 0x180, 0, uintptr(unsafe.Pointer(wide("  "+k))))
		}
		if e.selected < 0 || e.selected >= len(e.settings) {
			e.selected = 0
		}
		send.Call(e.keys, 0x186, uintptr(e.selected), 0)
		e.selectField(e.selected)
	}
}
func (e *editorWindow) selectField(i int) {
	if i < 0 || i >= len(e.settings) {
		return
	}
	prev := e.loading
	e.loading = true
	defer func() { e.loading = prev }()
	e.selected = i
	f := e.settings[i]
	value := e.buf[f.start:f.end]
	put(e.value, value)
	if getText(e.value) != value {
		active(e.value, false)
		e.note = "Use Full INI to edit this long value."
	} else {
		active(e.value, true)
	}
	invalidate.Call(e.hwnd, 0, 0)
}
func (e *editorWindow) fieldChanged() {
	if e.raw || e.selected < 0 || e.selected >= len(e.settings) {
		return
	}
	value := getText(e.value)
	if strings.ContainsAny(value, "\r\n") {
		e.selectField(e.selected)
		return
	}
	e.buf = changeValue(e.buf, e.settings, e.selected, value)
	e.loading = true
	put(e.text, e.buf)
	e.loading = false
	if getText(e.text) != e.buf {
		active(e.apply, false)
		e.index = -1
		fail(e.hwnd, errors.New("Could not retain the complete edit. Please close and reopen this file."))
		return
	}
	e.changed()
}
func (e *editorWindow) fieldPanel(dc canvas) {
	if e.raw || len(e.settings) == 0 {
		return
	}
	dc.plate(372, 220, 396, 272)
	f := e.settings[e.selected]
	dc.text(label, cyan, 395, 235, 345, 23, "SECTION", single)
	dc.text(small, pale, 395, 256, 347, 26, f.section, single)
	dc.text(heading, white, 394, 293, 352, 57, f.key, wrap|0x8000)
	dc.text(small, pale, 395, 408, 347, 73, "Edit the value above, then choose another setting or click Apply. Full INI shows the entire file.", wrap)
}
