package main

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"
)

type editorWindow struct {
	fieldView
	saveResult                     chan error
	hwnd, list, text, wheel, apply uintptr
	files                          []string
	file                           iniFile
	index                          int
	loading, dirty, saving         bool
	note                           string
}

func fixedFont() uintptr {
	f, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-px(16)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 49, uintptr(unsafe.Pointer(wide("Consolas"))))
	return f
}
func displayText(text string) string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", "\n"), "\n", "\r\n")
}
func (a *app) openEditor() {
	files, err := a.profile.iniFiles()
	if err != nil {
		fail(a.hwnd, err)
		return
	}
	var r rect
	user.NewProc("GetWindowRect").Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(a.class)), uintptr(unsafe.Pointer(wide("P2RT  |  Project Playtime Editor"))), 0x02ca0000, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), a.hwnd, 0, a.instance, 0)
	if hwnd == 0 {
		fail(a.hwnd, err)
		return
	}
	e := &editorWindow{hwnd: hwnd, files: files, index: -1, loading: true}
	a.editor = e
	enable.Call(a.hwnd, 0)
	e.list = newControl(hwnd, idFile, "COMBOBOX", "", 32, 150, 318, 310, 0x200003, 0, body)
	for _, name := range files {
		comboAdd(e.list, name)
	}
	e.wheel = button(hwnd, idWheel, "Add wheel down + Space", 498, 138, 270, 48)
	e.text = newControl(hwnd, idText, "EDIT", "", 32, 220, 736, 274, 0x200000|4|0x40|0x1000|0x100, 0x200, mono)
	send.Call(e.text, 0xc5, maxINI*2, 0)
	send.Call(e.text, 0xd3, 3, u(10)|(u(10)<<16))
	closeBtn := button(hwnd, idClose, "Close", 482, 532, 126, 46)
	e.apply = button(hwnd, idApply, "Apply", 619, 532, 151, 46)
	for _, h := range []uintptr{e.list, e.wheel, e.text, closeBtn, e.apply} {
		show.Call(h, 5)
	}
	e.saveResult = make(chan error, 1)
	e.buildFields()
	e.loading = false
	e.load(0)
	show.Call(hwnd, 5)
	user.NewProc("SetForegroundWindow").Call(hwnd)
	focus.Call(e.list)
}
func (e *editorWindow) draw(dc canvas) {
	dc.header(true)
	dc.text(label, cyan, 33, 114, 620, 26, "PLAYER SETTINGS   /   SELECT AN INI FILE", single)
	dc.text(small, pale, 32, 185, 734, 28, "Edit any setting below. The jump preset edits Input.ini and keeps your other controls.", single)
	e.fieldPanel(dc)
	dc.block(0, 520, 800, 1, edge)
	dc.block(0, 521, 800, 69, panel)
	c := uintptr(green)
	if e.dirty {
		c = gold
	}
	dc.curve(30, 549, 11, 11, 6, c)
	dc.text(small, pale, 50, 539, 417, 44, e.note, wrap)
}
func (e *editorWindow) changed() {
	if e.loading || e.index < 0 {
		return
	}
	e.dirty = getText(e.text) != displayText(e.file.Text)
	if e.dirty {
		e.note = "Unsaved changes. Apply saves this file after a backup."
	} else {
		e.note = "Your player files are backed up."
	}
	active(e.apply, e.dirty)
	invalidate.Call(e.hwnd, 0, 0)
}
func (e *editorWindow) load(i int) bool {
	if i < 0 || i >= len(e.files) {
		return false
	}
	if e.dirty && !yes(e.hwnd, "Discard changes to "+filepath.Base(e.file.Path)+" and open "+e.files[i]+"?") {
		comboSelect(e.list, e.index)
		return false
	}
	f, err := ui.profile.loadINI(e.files[i])
	if err != nil {
		comboSelect(e.list, e.index)
		fail(e.hwnd, err)
		return false
	}
	text := displayText(f.Text)
	e.loading = true
	comboSelect(e.list, i)
	put(e.text, text)
	e.loading = false
	if getText(e.text) != text {
		e.index = -1
		e.dirty = false
		active(e.apply, false)
		active(e.text, false)
		fail(e.hwnd, errors.New("This INI could not be displayed in full. Editing was disabled to prevent truncation."))
		return false
	}
	if e.index != i {
		e.selected = 0
	}
	e.file, e.index = f, i
	e.fieldMode(strings.EqualFold(e.files[i], "Input.ini"))
	active(e.text, true)
	e.changed()
	if strings.EqualFold(e.files[i], "Input.ini") && wheelJumpEnabled(text) {
		e.note = "Wheel down and Space are both assigned to Jump."
	}
	return true
}
func (e *editorWindow) preset() {
	index := -1
	for i, name := range e.files {
		if strings.EqualFold(name, "Input.ini") {
			index = i
			break
		}
	}
	if index < 0 {
		fail(e.hwnd, errors.New("Input.ini was not found. Rebind one key in the game, apply it, close the game and reopen the editor."))
		return
	}
	if index != e.index && !e.load(index) {
		return
	}
	e.fieldMode(true)
	existing := getText(e.text)
	next, err := enableWheelJump(existing)
	if err != nil {
		fail(e.hwnd, err)
		return
	}
	if existing != next {
		put(e.text, next)
		if getText(e.text) != next {
			put(e.text, existing)
			fail(e.hwnd, errors.New("The preset did not fit. Your file was not changed."))
			return
		}
		e.changed()
		e.note = "Wheel down + Space staged for Jump. Click Apply to save."
	} else {
		e.note = "Wheel down and Space are already assigned to Jump."
	}
	invalidate.Call(e.hwnd, 0, 0)
}
func (e *editorWindow) save() {
	if !e.dirty || e.index < 0 {
		return
	}
	s := getText(e.text)
	if strings.TrimSpace(s) == "" && strings.TrimSpace(e.file.Text) != "" && !yes(e.hwnd, "Clear every setting in this file?") {
		return
	}
	e.saving = true
	e.note = "Backing up player files and saving changes..."
	for _, h := range []uintptr{e.apply, e.keys, e.list, e.value, e.text, e.mode, e.wheel} {
		active(h, false)
	}
	invalidate.Call(e.hwnd, 0, 0)
	p, g, file, done, hwnd := ui.profile, ui.game, e.file, e.saveResult, e.hwnd
	go func() {
		done <- p.apply(g, file, s)
		user.NewProc("PostMessageW").Call(hwnd, wmUpdate+1, 0, 0)
	}()
}
func (e *editorWindow) afterSave(err error) {
	e.saving = false
	for _, h := range []uintptr{e.keys, e.list, e.value, e.text, e.mode, e.wheel} {
		active(h, true)
	}
	if err != nil {
		e.note = "Save stopped. Your edit is still open."
		invalidate.Call(e.hwnd, 0, 0)
		active(e.apply, true)
		fail(e.hwnd, err)
		return
	}
	e.dirty = false
	if e.load(e.index) {
		e.note = "Saved " + e.files[e.index] + ". Previous settings backed up."
		invalidate.Call(e.hwnd, 0, 0)
	}
}
func (e *editorWindow) close() {
	if e.saving || e.dirty && !yes(e.hwnd, "Discard unsaved changes and close the editor?") {
		return
	}
	enable.Call(ui.hwnd, 1)
	user.NewProc("DestroyWindow").Call(e.hwnd)
	ui.editor = nil
	user.NewProc("SetForegroundWindow").Call(ui.hwnd)
	focus.Call(ui.controls[idEditor])
}
func (e *editorWindow) command(id, notification int) {
	if e.loading || e.saving {
		return
	}
	switch {
	case id == idMode && notification == 0:
		e.fieldMode(!e.raw)
		if e.raw && len(e.settings) == 0 {
			e.note = "No key/value pairs found. Edit the full INI here."
		}
	case id == idKeys && notification == 1:
		n, _, _ := send.Call(e.keys, 0x188, 0, 0)
		e.selectField(int(n))
	case id == idValue && notification == 0x300:
		e.fieldChanged()
	case id == idText && notification == 0x300:
		e.changed()
	case id == idFile && notification == 1:
		e.load(comboIndex(e.list))
	case id == idWheel && notification == 0:
		e.preset()
	case id == idApply && notification == 0:
		e.save()
	case (id == idClose || id == 2) && notification == 0:
		e.close()
	}
}
