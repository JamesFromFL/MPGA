package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	appName  = "P2RT  |  Phase 2 Rollback Tool"
	wmUpdate = 0x8001
)

type page int

const (
	welcome page = iota
	missing
	mainMenu
	rolling
	restoring
	busy
)
const (
	idAgree = 101 + iota
	idExit
	idBrowse
	idRescan
	idRollback
	idRestore
	idEditor
	idPick
	idSteam
	idReceipt
	idInstall
	idBack
	idGame
	idUsers
	idHistory
	idOpen
	idOpenUser
	idFile
	idText
	idWheel
	idApply
	idClose
	idMode
	idKeys
	idValue
)

type event struct {
	text     string
	progress int
	done     bool
	err      error
	then     func()
}
type app struct {
	hwnd, instance, icon  uintptr
	class                 *uint16
	controls              map[int]uintptr
	fonts                 [8]uintptr
	page                  page
	steam, status, notice string
	percent               int
	game                  installation
	profile               profile
	state                 switchState
	history               []snapshot
	events                chan event
	editor                *editorWindow
}

var ui app
var fieldBrush uintptr

func newControl(owner uintptr, id int, class, caption string, x, y, w, h int, style, ex uintptr, f int) uintptr {
	ctrl, _, err := createWindow.Call(ex, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(caption))), style|0x40010000, u(x), u(y), u(w), u(h), owner, uintptr(id), ui.instance, 0)
	if ctrl == 0 {
		message(owner, appName, err.Error(), 0x10)
		os.Exit(1)
	}
	send.Call(ctrl, 0x30, ui.fonts[f], 1)
	return ctrl
}
func button(owner uintptr, id int, s string, x, y, w, h int) uintptr {
	return newControl(owner, id, "BUTTON", s, x, y, w, h, 0xb, 0, bold)
}
func put(hwnd uintptr, s string) { setText.Call(hwnd, uintptr(unsafe.Pointer(wide(s)))) }
func comboAdd(hwnd uintptr, text string) {
	send.Call(hwnd, 0x143, 0, uintptr(unsafe.Pointer(wide(text))))
}
func comboSelect(hwnd uintptr, index int) { send.Call(hwnd, 0x14e, uintptr(index), 0) }
func comboIndex(hwnd uintptr) int         { v, _, _ := send.Call(hwnd, 0x147, 0, 0); return int(int32(v)) }
func active(hwnd uintptr, on bool) {
	var v uintptr
	if on {
		v = 1
	}
	enable.Call(hwnd, v)
	invalidate.Call(hwnd, 0, 1)
}
func fail(hwnd uintptr, err error)       { message(hwnd, appName, err.Error(), 0x30) }
func yes(hwnd uintptr, text string) bool { return message(hwnd, appName, text, 0x124) == 6 }
func openPath(hwnd uintptr, target string) error {
	return windows.ShellExecute(windows.Handle(hwnd), nil, wide(target), nil, nil, 1)
}
func (a *app) setup(hwnd, instance, icon uintptr, class *uint16) {
	a.hwnd, a.instance, a.icon, a.class = hwnd, instance, icon, class
	if large, _, _ := user.NewProc("LoadImageW").Call(instance, 101, 1, u(78), u(78), 0x8000); large != 0 {
		a.icon = large
	}
	fieldBrush, _, _ = makeBrush.Call(rgb(0x102133))
	a.fonts = [8]uintptr{font(17, 400), font(15, 400), font(16, 700), font(23, 700), font(30, 800), font(14, 700), fixedFont(), font(36, 800)}
	a.controls = make(map[int]uintptr)
	a.events = make(chan event, 140)
	add := func(id int, s string, x, y, w, h int) { a.controls[id] = button(hwnd, id, s, x, y, w, h) }
	add(idExit, "Exit", 474, 532, 93, 46)
	add(idAgree, "I agree  •  Scan", 576, 532, 194, 46)
	add(idBrowse, "Browse...", 35, 451, 150, 45)
	add(idRescan, "Rescan", 590, 532, 180, 46)
	add(idPick, "Browse...", 664, 134, 104, 40)
	add(idRollback, "Phase 2 Rollback", 32, 182, 736, 99)
	add(idRestore, "Restore Backup", 32, 292, 736, 99)
	add(idEditor, "Project Playtime Editor", 32, 402, 736, 99)
	add(idSteam, "Copy & open Steam", 539, 145, 227, 48)
	a.controls[idReceipt] = newControl(hwnd, idReceipt, "EDIT", "", 36, 360, 728, 34, 0x80, 0x200, small)
	send.Call(a.controls[idReceipt], 0xc5, 4095, 0)
	send.Call(a.controls[idReceipt], 0xd3, 3, 6|(6<<16))
	add(idInstall, "Install Phase 2", 556, 532, 213, 46)
	add(idBack, "Back", 28, 532, 122, 46)
	add(idGame, "Restore Game Files", 510, 196, 233, 51)
	add(idUsers, "Restore Game User Files", 480, 311, 264, 45)
	a.controls[idHistory] = newControl(hwnd, idHistory, "COMBOBOX", "", 54, 422, 689, 188, 0x200003, 0, body)
	add(idOpen, "Game backups", 569, 532, 199, 46)
	add(idOpenUser, "Player backups", 366, 532, 190, 46)
	a.goPage(welcome)
}
func (a *app) canRestore() bool {
	return a.state == phaseActive || a.state == interrupted || a.game.updateGuarded()
}
func (a *app) stateText() string {
	if (a.state == ready || a.state == cached) && a.game.updateGuarded() {
		return "RESTORE UPDATE SETTING"
	}
	switch a.state {
	case phaseActive:
		return "ORIGINAL BACKED UP"
	case cached:
		return "ORIGINAL RESTORED"
	case interrupted:
		return "RECOVERY NEEDED"
	}
	if a.game.updateGuarded() {
		return "RESTORE UPDATE SETTING"
	}
	return "INSTALLATION FOUND"
}
func (a *app) noticeOr(fallback string) string {
	if a.notice != "" {
		return a.notice
	}
	return fallback
}
func (a *app) goPage(p page) {
	a.page = p
	var ids []int
	switch p {
	case welcome:
		ids = []int{idExit, idAgree}
	case missing:
		ids = []int{idRescan, idBrowse}
	case mainMenu:
		ids = []int{idRollback, idRestore, idEditor, idPick}
	case rolling:
		ids = []int{idBack, idInstall}
		if a.state == ready {
			ids = []int{idSteam, idReceipt, idBack, idInstall}
		}
		put(a.controls[idInstall], "Install Phase 2")
		if a.state == cached {
			put(a.controls[idInstall], "Switch to Phase 2")
		}
	case restoring:
		ids = []int{idBack, idGame, idUsers, idOpen, idOpenUser}
		var err error
		a.history, err = a.profile.history()
		if err != nil {
			fail(a.hwnd, err)
		}
		h := a.controls[idHistory]
		send.Call(h, 0x14b, 0, 0)
		for _, s := range a.history {
			comboAdd(h, s.caption())
		}
		if len(a.history) > 0 {
			ids = append(ids, idHistory)
			comboSelect(h, 0)
		}
		active(a.controls[idGame], a.canRestore())
		active(a.controls[idUsers], len(a.history) > 0)
		active(a.controls[idOpen], exists(a.game.vault))
		active(a.controls[idOpenUser], exists(a.profile.backups))
	}
	for _, hwnd := range a.controls {
		show.Call(hwnd, 0)
	}
	for _, id := range ids {
		show.Call(a.controls[id], 5)
	}
	invalidate.Call(a.hwnd, 0, 0)
	if len(ids) > 0 {
		focus.Call(a.controls[ids[0]])
	}
}
func (a *app) scan(path string, err error) {
	a.notice = ""
	if err == nil {
		g := installationFor(a.steam, path)
		if g.steam == "" {
			g.steam = g.library
		}
		var state switchState
		state, err = g.state()
		if err == nil {
			a.game, a.state = g, state
			if state == interrupted {
				a.notice = "Open Restore Backup to recover your original installation."
			}
			a.goPage(mainMenu)
			return
		}
	}
	a.goPage(missing)
	t := "Unable to locate the Steam game directory for Project: Playtime.\n\nIf you own it, install it from your Steam Library and click Rescan below. If the game isn’t in your library, it is unlisted on Steam and this tool cannot add it."
	if path != "" && err != nil {
		t = "The installation could not be opened safely.\n\n" + err.Error() + "\n\nKeep your backups in place. Correct the issue and click Rescan."
	}
	message(a.hwnd, "Project: Playtime  /  Installation check", t, 0x30)
}
func (a *app) rescan() {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || local == "" {
		local = os.Getenv("LOCALAPPDATA")
	}
	a.profile = userProfile(local)
	a.steam = steamRoot()
	a.scan(findInstall(a.steam))
}
func (a *app) browse() {
	path := chooseLibrary(a.hwnd)
	if path == "" {
		return
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(path)), "common") && strings.EqualFold(filepath.Base(filepath.Dir(filepath.Dir(path))), "steamapps") {
		path = filepath.Dir(filepath.Dir(filepath.Dir(path)))
	} else if strings.EqualFold(filepath.Base(path), "steamapps") {
		path = filepath.Dir(path)
	}
	game, err := gameAt(path)
	if errors.Is(err, os.ErrNotExist) {
		game, err = findInstall(path)
	}
	if err != nil {
		fail(a.hwnd, err)
		return
	}
	if exists(filepath.Join(path, "steam.exe")) {
		a.steam = path
	}
	put(a.controls[idReceipt], "")
	a.scan(game, nil)
}
func (a *app) steamConsole() {
	if err := copyCommand(a.hwnd); err != nil {
		message(a.hwnd, appName, err.Error()+"\n\n"+consoleCommand, 0x30)
		return
	}
	a.notice = "Command copied. Paste it in Steam."
	invalidate.Call(a.hwnd, 0, 0)
	if e := openPath(a.hwnd, "steam://open/console"); e != nil {
		message(a.hwnd, appName, "The command was copied. Press Win+R and enter steam://open/console to open the Steam Console manually.\n\n"+e.Error(), 0x30)
	}
}
func (a *app) work(label string, fn func(progressFunc) error, then func()) {
	a.status = label
	a.percent = 0
	a.goPage(busy)
	hwnd, events := a.hwnd, a.events
	go func() {
		post := func(e event) { events <- e; user.NewProc("PostMessageW").Call(hwnd, wmUpdate, 0, 0) }
		err := fn(func(s string, n int) { post(event{text: s, progress: n}) })
		post(event{done: true, err: err, then: then})
	}()
}
func (a *app) receive(e event) {
	if !e.done {
		a.status, a.percent = e.text, e.progress
		invalidate.Call(a.hwnd, 0, 0)
		return
	}
	a.scan(a.game.live, nil)
	if e.err != nil {
		if errors.Is(e.err, needReceipt) && a.page == mainMenu {
			a.goPage(rolling)
			focus.Call(a.controls[idReceipt])
		}
		fail(a.hwnd, e.err)
		return
	}
	if a.page == mainMenu {
		e.then()
		invalidate.Call(a.hwnd, 0, 0)
	}
}
func (a *app) install() {
	if err := checkIdle(); err != nil {
		fail(a.hwnd, err)
		return
	}
	g, p, state := a.game, a.profile, a.state
	src, receipt := "", ""
	if state == ready {
		var err error
		receipt = strings.TrimSpace(getText(a.controls[idReceipt]))
		src, err = g.source(receipt)
		if err != nil {
			fail(a.hwnd, err)
			return
		}
	}
	if !yes(a.hwnd, "Back up the current game and player files, switch to Phase 2 and defer background updates?\n\nGame backup\n"+g.original+"\n\nPlayer backups\n"+p.backups) {
		return
	}
	a.work("Checking Phase 2", func(progress progressFunc) error { return g.rollback(p, state, src, receipt, progress) }, func() {
		put(a.controls[idReceipt], "")
		a.notice = "Phase 2 installed. You can reopen Steam."
	})
}
func (a *app) action(id int) {
	g, p, state := a.game, a.profile, a.state
	switch id {
	case idExit:
		send.Call(a.hwnd, 0x10, 0, 0)
	case idAgree, idRescan:
		a.rescan()
	case idPick, idBrowse:
		a.browse()
	case idBack:
		a.notice = ""
		a.goPage(mainMenu)
	case idRollback:
		a.notice = ""
		if a.canRestore() {
			a.goPage(restoring)
			message(a.hwnd, appName, "There’s already a backup to restore. Restore game files before attempting another rollback.", 0x40)
		} else {
			a.goPage(rolling)
		}
	case idSteam:
		a.steamConsole()
	case idInstall:
		a.install()
	case idRestore:
		a.notice = ""
		a.goPage(restoring)
	case idOpen, idOpenUser:
		dir := g.vault
		if id == idOpenUser {
			dir = p.backups
		}
		if err := plainDir(dir); err != nil {
			fail(a.hwnd, err)
			return
		}
		if err := openPath(a.hwnd, dir); err != nil {
			fail(a.hwnd, err)
		}
	case idGame:
		if !a.canRestore() {
			return
		}
		if !yes(a.hwnd, "Restore the original game folder and previous Steam update setting? Your local saves and settings will stay as they are.") {
			return
		}
		a.work("Restoring game files", func(progress progressFunc) error { return g.restoreGame(state, progress) }, func() { a.notice = "Original game and Steam update preference restored." })
	case idUsers:
		i := comboIndex(a.controls[idHistory])
		if i < 0 || i >= len(a.history) {
			return
		}
		s := a.history[i]
		if !yes(a.hwnd, "Replace this Windows profile’s saved data and settings with the selected backup?\n\n"+s.caption()+"\n\nP2RT will back up your current player files first. The game version will stay the same.") {
			return
		}
		a.work("Restoring player files", func(progress progressFunc) error {
			progress("Checking the selected backup", 25)
			return p.restore(g, s.ID)
		}, func() { a.notice = "Player files restored. Your game version is unchanged." })
	case idEditor:
		if _, err := p.iniFiles(); err != nil {
			fail(a.hwnd, err)
			return
		}
		if err := checkIdle(); err != nil {
			fail(a.hwnd, err)
			return
		}
		a.work("Backing up player files", func(progress progressFunc) error {
			progress("Saving your settings", 25)
			return p.ensureEditorBackup(g, "Before editor changes")
		}, func() { a.openEditor() })
	}
}
func windowProc(hwnd, code, wp, lp uintptr) uintptr {
	edit := ui.editor != nil && ui.editor.hwnd == hwnd
	switch code {
	case 0x133, 0x134:
		if fieldBrush != 0 {
			colorText.Call(wp, rgb(white))
			gdi.NewProc("SetBkColor").Call(wp, rgb(0x102133))
			return fieldBrush
		}
	case wmUpdate + 1:
		if edit {
			select {
			case result := <-ui.editor.saveResult:
				ui.editor.afterSave(result)
			default:
			}
		}
		return 0
	case 0x14:
		return 1
	case 0xf:
		var ps paintStruct
		dc, _, _ := user.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if ui.hwnd != 0 {
			mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
			bitmap, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, u(winWidth), u(winHeight))
			prev, _, _ := selectObject.Call(mem, bitmap)
			if edit {
				ui.editor.draw(canvas(mem))
			} else if hwnd == ui.hwnd {
				canvas(mem).mainPage(&ui)
			}
			gdi.NewProc("BitBlt").Call(dc, 0, 0, u(winWidth), u(winHeight), mem, 0, 0, 0x00cc0020)
			selectObject.Call(mem, prev)
			drop.Call(bitmap)
			gdi.NewProc("DeleteDC").Call(mem)
		}
		user.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x2b:
		var d drawItem
		moveMem.Call(uintptr(unsafe.Pointer(&d)), lp, unsafe.Sizeof(d))
		canvas(d.dc).button(d)
		return 1
	case 0x111:
		id, notification := int(wp&0xffff), int(wp>>16)
		if edit {
			ui.editor.command(id, notification)
			return 0
		}
		if hwnd != ui.hwnd || ui.page == busy || ui.editor != nil || notification != 0 {
			return 0
		}
		if id == 2 {
			if ui.page == rolling || ui.page == restoring {
				ui.goPage(mainMenu)
			} else {
				send.Call(hwnd, 0x10, 0, 0)
			}
			return 0
		}
		if h := ui.controls[id]; h != 0 && h == lp {
			ui.action(id)
		}
		return 0
	case wmUpdate:
		select {
		case e := <-ui.events:
			ui.receive(e)
		default:
		}
		return 0
	case 0x10:
		if edit {
			ui.editor.close()
			return 0
		}
		if ui.page == busy || ui.editor != nil {
			return 0
		}
	case 2:
		if hwnd == ui.hwnd {
			user.NewProc("PostQuitMessage").Call(0)
		}
		return 0
	}
	ret, _, _ := defProc.Call(hwnd, code, wp, lp)
	return ret
}
