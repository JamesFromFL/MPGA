//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk+-3.0
#include "ui_linux.h"
*/
import "C"

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unsafe"
)

//go:embed docs/media/icon.png
var linuxIcon []byte

//go:embed linux/theme.css
var linuxTheme string

// Temporary strings stay on the UI thread. All widgets copy the text.
var temps []*C.char

func cs(s string) *C.char {
	v := C.CString(strings.ToValidUTF8(s, "�"))
	temps = append(temps, v)
	return v
}
func freeTemps() {
	for _, p := range temps {
		C.free(unsafe.Pointer(p))
	}
	temps = temps[:0]
}
func take(p *C.char) string {
	if p == nil {
		return ""
	}
	defer C.g_free(C.gpointer(unsafe.Pointer(p)))
	return C.GoString(p)
}
func yes(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
func ask(title, message, ok string) bool { return C.ask(cs(title), cs(message), cs(ok)) != 0 }
func problem(err error) {
	if err != nil {
		ask("P2RT couldn’t finish", err.Error(), "")
	}
}
func line(s, style string) { C.line(cs(s), cs(style)) }
func note(s string)        { C.set_note(cs(s)) }
func end(s string)         { C.end_page(cs(s)) }
func button(s string, id int, enabled, primary bool) {
	css := ""
	if primary {
		css = "primary"
	}
	C.action(cs(s), C.int(id), yes(enabled), 0, cs(css))
}
func card(id, kind int, title, desc string, enabled bool) {
	C.card(C.int(id), C.int(kind), cs(title), cs(desc), yes(enabled))
}
func combo(id int, names []string, current int) {
	safe := make([]string, len(names))
	for i, item := range names {
		safe[i] = strings.NewReplacer("\n", " ", "\r", " ").Replace(item)
	}
	C.make_combo(C.int(id), cs(strings.Join(safe, "\n")), C.int(current))
}
func bar() { C.gap(); C.row(); button("‹   Back", back, true, false); C.gap() }

const (
	closeWindow = iota + 1
	back
	accept
	browseSteam
	rescan
	rollbackMenu
	restoreMenu
	editorMenu
	steamConsole
	pasteReceipt
	installPhase
	restoreGame
	restoreUser
	openGame
	openUser
	changeINI
	wheel
	apply
	editValue
)

type screen int

const (
	notice screen = iota
	missing
	home
	rollback
	restore
	editor
	busy
)

type linuxUI struct {
	page      screen
	g         installation
	state     switchState
	p         profile
	snapshots []snapshot
	receipt   string
	files     []string
	current   int
	file      iniFile
}

func (ui *linuxUI) begin(page screen, title, status string) {
	ui.page = page
	C.new_page(cs("PROJECT: PLAYTIME    /    "+title), cs(status), yes(page == editor))
}
func (ui *linuxUI) consent() {
	ui.begin(notice, "BEFORE YOU START", "UNOFFICIAL TOOL")
	line("Back to Incineration", "head")
	line("P2RT finds your Steam copy and helps you switch to the July 25, 2023 build. You can also restore a backup or edit your local settings.", "body")
	line("Steam supplies the game through your own account. P2RT saves your original installation and Proton player files before switching. It sets updates to launch only. Steam can still replace files at launch or during verification.", "callout")
	line("Keep an independent backup. This tool can damage your game or saves. You accept that risk and the authors are not responsible for loss or damage. Online play is not guaranteed.", "body")
	C.gap()
	C.row()
	button("Exit", closeWindow, true, false)
	C.gap()
	button("I agree   •   Find my game", accept, true, true)
	C.end_row()
	end("Steam Deck users   /   Open P2RT directly in Desktop Mode. Run the game once with Proton first.")
}
func (ui *linuxUI) scan(path string) {
	g, err := linuxInstall(path)
	if err != nil {
		ui.begin(missing, "STEAM LIBRARY", "GAME NOT FOUND")
		line("Unable to locate Project: Playtime", "head")
		line("Install the game from your Steam Library if you own it. If it isn’t in your Library, the game is unlisted and P2RT can’t add it to your account.", "body")
		line("Mount any removable drive, then select Rescan. You can also choose a Steam library or the game folder manually.", "body")
		line(err.Error(), "callout")
		bar()
		button("Browse…", browseSteam, true, false)
		button("Rescan", rescan, true, true)
		C.end_row()
		end("Automatic scan checks local Steam clients and their registered libraries.")
		return
	}
	ui.g = g
	ui.receipt = ""
	ui.menu("")
}
func (ui *linuxUI) refresh() error {
	state, err := ui.g.state()
	if err == nil {
		ui.state = state
	}
	return err
}
func (ui *linuxUI) menu(message string) {
	if err := ui.refresh(); err != nil {
		problem(err)
		ui.scan("")
		return
	}
	title := "INSTALLATION FOUND"
	sub := "Install the last build before Forsaken."
	canSwitch := true
	switch {
	case ui.state == interrupted:
		title = "RESTORE REQUIRED"
		sub = "Recover the original game with Restore Backup."
		canSwitch = false
	case ui.state == phaseActive:
		title = "PHASE 2 ACTIVE"
		sub = "Restore your original game before switching again."
		canSwitch = false
	case ui.g.updateGuarded():
		title = "RESTORE REQUIRED"
		sub = "Restore your Steam preference first."
		canSwitch = false
	case ui.state == cached:
		title = "PHASE 2 CACHED"
		sub = "Switch back using your saved Phase 2 build."
	}
	ui.begin(home, "MAIN MENU", title)
	C.row()
	C.path_label(cs(ui.g.live))
	button("Browse…", browseSteam, true, false)
	C.end_row()
	card(rollbackMenu, 0, "Phase 2 Rollback", sub, canSwitch)
	card(restoreMenu, 1, "Restore Backup", "Bring back your game or your saved settings.", true)
	card(editorMenu, 2, "Project Playtime Editor", "Edit INI settings and bring back wheel jump.", ui.state != interrupted)
	if message == "" {
		message = "Steam + Proton     /     Your backups stay on this device."
	}
	end(message)
}
func (ui *linuxUI) switchPage() {
	if err := ui.refresh(); err != nil {
		problem(err)
		return
	}
	if ui.g.updateGuarded() || (ui.state != ready && ui.state != cached) {
		ui.menu("")
		return
	}
	ui.begin(rollback, "PHASE 2 ROLLBACK", "JUL 25   /   2023")
	if ui.state == cached {
		line("Your Phase 2 copy is ready", "head")
		line("P2RT will check the cached files, save the current installation and back up your Proton profile. No new download is required.", "body")
		line("Close the game and choose Steam → Exit before installing.", "callout")
	} else {
		line("1    Get the build from Steam", "head")
		line("Copy the command, paste it in Steam’s Console tab and press Enter. Wait for the download to finish.", "body")
		C.row()
		line(consoleCommand, "command")
		C.gap()
		button("Copy & open Steam", steamConsole, true, false)
		C.end_row()
		line("2    Paste the completion line", "head")
		line("Copy the entire “Depot download complete” line before exiting Steam. Leave this empty only if the exact manifest is cached.", "body")
		C.row()
		C.make_entry(cs("Depot download complete …"), cs(ui.receipt))
		button("Paste", pasteReceipt, true, false)
		C.end_row()
	}
	bar()
	button("Install Phase 2", installPhase, true, true)
	C.end_row()
	end("Close the game and choose Steam → Exit before installing. Keep the game drive connected.")
}
func launch(program string, args ...string) error {
	cmd := exec.Command(program, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
func (ui *linuxUI) console() {
	C.copy_text(cs(consoleCommand))
	const uri = "steam://open/console"
	var err error
	if strings.Contains(ui.g.steam, "/.var/app/com.valvesoftware.Steam/") {
		err = launch("flatpak", "run", "com.valvesoftware.Steam", uri)
	} else {
		err = launch("steam", uri)
	}
	if err != nil {
		err = launch("xdg-open", uri)
	}
	if err != nil {
		problem(errors.New("Command copied. Open steam://open/console manually, then paste the command."))
		return
	}
	note("Command copied. Use Ctrl+V in Steam’s Console tab and press Enter.")
}
func (ui *linuxUI) install() {
	g, state := ui.g, ui.state
	if state == ready {
		ui.receipt = take(C.entry_text())
	}
	if err := checkIdle(); err != nil {
		problem(err)
		return
	}
	p, err := linuxProfile(g)
	if err != nil {
		problem(err)
		return
	}
	receipt := linuxReceipt(g, ui.receipt)
	var source string
	if state == ready {
		source, err = g.source(receipt)
		if err != nil {
			problem(err)
			return
		}
	}
	if !ask("Install Phase 2?", "Original game backup\n"+g.original+"\n\nPlayer backups\n"+p.backups+"\n\nSteam will update this game only on launch. Verification or launching can replace the rollback.", "Back up & install") {
		return
	}
	err = ui.work("Installing Phase 2", func(progress progressFunc) error { return g.rollback(p, state, source, receipt, progress) })
	if err != nil {
		problem(err)
		if ui.refresh() == nil && !g.updateGuarded() && ui.state == state {
			ui.switchPage()
		} else {
			ui.menu("")
		}
		return
	}
	ui.receipt = ""
	ui.menu("Phase 2 installed. Steam may still update when you launch or verify the game.")
}
func (ui *linuxUI) restorePage() {
	if err := ui.refresh(); err != nil {
		problem(err)
		ui.menu("")
		return
	}
	g := ui.g
	can := ui.state == phaseActive || ui.state == interrupted || g.updateGuarded()
	p, err := linuxProfile(g)
	ui.p = p
	ui.snapshots = nil
	if err == nil {
		ui.snapshots, err = p.history()
	}
	ui.begin(restore, "RESTORE BACKUP", "LOCAL BACKUPS")
	line("Original game", "head")
	desc := "No original installation is waiting to be restored."
	if can {
		desc = "Return to your original game and Steam update preference. Your player files stay as they are."
	}
	line(desc, "body")
	C.row()
	button("Restore Game Files", restoreGame, can, false)
	button("Open game backups", openGame, exists(g.vault), false)
	C.end_row()
	line("Proton player files", "head")
	available := len(ui.snapshots) > 0
	if available {
		var names []string
		for _, s := range ui.snapshots {
			names = append(names, s.caption())
		}
		C.row()
		combo(0, names, 0)
		C.end_row()
	} else if err == nil {
		line("No player backups are available for this Proton profile yet.", "body")
	}
	if err != nil {
		line(err.Error(), "sub")
	}
	C.row()
	button("Restore Game User Files", restoreUser, available, false)
	button("Open player backups", openUser, p.backups != "" && exists(p.backups), false)
	C.end_row()
	bar()
	C.end_row()
	end("Restoring player files first saves the current profile. Game and player restores are independent.")
}
func (ui *linuxUI) restoreAction(id int) {
	if err := checkIdle(); err != nil {
		problem(err)
		return
	}
	g, state := ui.g, ui.state
	var err error
	done := "Original game and Steam update preference restored."
	if id == restoreGame {
		if !ask("Restore game files?", "Restore the original installation and the previous Steam update setting. P2RT keeps the Phase 2 folder for next time when available.", "Restore game") {
			return
		}
		err = ui.work("Restoring game files", func(progress progressFunc) error { return g.restoreGame(state, progress) })
	} else {
		n := int(C.selection())
		if n < 0 || n >= len(ui.snapshots) {
			return
		}
		s := ui.snapshots[n]
		if !ask("Restore player files?", s.caption()+"\n\nThis replaces the current Saved folder after backing it up. The installed game version stays the same.", "Restore player files") {
			return
		}
		p := ui.p
		err = ui.work("Restoring player files", func(progress progressFunc) error { return p.restore(g, s.ID) })
		done = "Restored the selected player backup and saved the previous profile."
	}
	if err != nil {
		problem(err)
		ui.restorePage()
		return
	}
	ui.menu(done)
}

// The GTK loop stays responsive during long verification and copies. Never
// treat window close as permission to abandon an in-progress folder swap.
func (ui *linuxUI) work(title string, fn func(progressFunc) error) error {
	ui.begin(busy, "FILE OPERATIONS", "WORKING")
	C.gap()
	line(title, "head")
	C.make_progress()
	C.gap()
	end("Keep the drive connected and P2RT open until the operation finishes.")
	type update struct {
		label   string
		percent int
		done    bool
		err     error
	}
	events := make(chan update, 32)
	go func() {
		err := fn(func(label string, n int) {
			select {
			case events <- update{label: label, percent: n}:
				C.wake_ui()
			default:
			}
		})
		events <- update{done: true, err: err}
		C.wake_ui()
	}()
	for {
		select {
		case v := <-events:
			if v.done {
				return v.err
			}
			C.progress_update(cs(fmt.Sprintf("%s    %d%%", v.label, v.percent)), C.int(v.percent))
		default:
			C.wait_event()
			C.next_action()
		}
	}
}
func lcText(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
func (ui *linuxUI) openEditor() {
	if err := checkIdle(); err != nil {
		problem(err)
		return
	}
	p, err := linuxProfile(ui.g)
	if err != nil {
		problem(err)
		return
	}
	files, err := p.iniFiles()
	if err != nil {
		problem(err)
		return
	}
	g := ui.g
	err = ui.work("Backing up player files", func(progress progressFunc) error {
		return p.ensureEditorBackup(g, "Before editor changes")
	})
	ui.menu("")
	if err != nil {
		problem(err)
		return
	}
	ui.p = p
	ui.files = files
	f, err := p.loadINI(files[0])
	if err != nil {
		problem(err)
		return
	}
	ui.file = f
	ui.current = 0
	ui.begin(editor, "PROTON SETTINGS", "BACKUP VERIFIED")
	C.row()
	combo(changeINI, files, 0)
	button("Edit a setting…", editValue, true, false)
	button("Add wheel down + Space", wheel, true, false)
	C.end_row()
	line("Full INI    /    Edit the text below or choose an individual setting.", "sub")
	C.make_text(cs(lcText(f.Text)))
	C.row()
	button("‹   Back", back, true, false)
	C.gap()
	button("Apply", apply, true, true)
	C.end_row()
	end("Player files backed up. Apply writes only the selected INI file.")
}
func (ui *linuxUI) canDiscard() bool {
	return take(C.read_text()) == lcText(ui.file.Text) || ask("Discard unapplied changes?", "Choose Cancel to return to the editor and apply your changes first.", "Discard")
}
func (ui *linuxUI) selectFile(n int) bool {
	if n == ui.current {
		return true
	}
	if n < 0 || n >= len(ui.files) || !ui.canDiscard() {
		C.set_selection(C.int(ui.current))
		return false
	}
	f, err := ui.p.loadINI(ui.files[n])
	if err != nil {
		C.set_selection(C.int(ui.current))
		problem(err)
		return false
	}
	ui.file = f
	ui.current = n
	C.set_selection(C.int(n))
	C.update_text(cs(lcText(f.Text)))
	note("Changes stay in the editor until you choose Apply.")
	return true
}
func (ui *linuxUI) wheelJump() {
	for n, name := range ui.files {
		if strings.EqualFold(name, "Input.ini") {
			if !ui.selectFile(n) {
				return
			}
			edited, err := enableWheelJump(take(C.read_text()))
			if err != nil {
				problem(err)
				return
			}
			C.update_text(cs(lcText(edited)))
			note("Jump uses MouseScrollDown and SpaceBar. Choose Apply to save Input.ini.")
			return
		}
	}
	problem(errors.New("Input.ini is missing. Change a key binding in the game, then close the game and exit Steam."))
}
func (ui *linuxUI) field() {
	text := take(C.read_text())
	fields := parseSettings(text)
	if len(fields) == 0 {
		ask("Use the full INI editor", "This file is empty or has no supported setting list. Edit it directly in the text area.", "")
		return
	}
	C.field_start()
	for i, f := range fields {
		C.field_add(cs(fmt.Sprintf("%d    %s  /  %s", i+1, f.section, f.key)), cs(text[f.start:f.end]))
	}
	var idx C.int
	value := C.field_run(&idx)
	if value != nil {
		v := take(value)
		if int(idx) >= 0 && int(idx) < len(fields) {
			C.update_text(cs(changeValue(text, fields, int(idx), v)))
			note("Setting updated in the editor. Choose Apply to save this file.")
		}
	}
}
func (ui *linuxUI) saveINI() {
	text := take(C.read_text())
	if text == lcText(ui.file.Text) {
		note("No changes to apply.")
		return
	}
	// Steam libraries can be moved or unmounted while the editor is open.
	current, err := linuxProfile(ui.g)
	if err != nil || current != ui.p {
		problem(errors.New("The Proton profile changed or became unavailable. Reconnect your game drive and reopen the editor."))
		return
	}
	if err := ui.p.apply(ui.g, ui.file, text); err != nil {
		problem(err)
		return
	}
	f, err := ui.p.loadINI(ui.files[ui.current])
	if err != nil {
		problem(err)
		return
	}
	ui.file = f
	C.update_text(cs(lcText(f.Text)))
	note("Saved " + ui.files[ui.current] + ". Your previous settings are available in Restore Backup.")
}
func (ui *linuxUI) handle(id int) bool {
	switch id {
	case closeWindow, back:
		switch ui.page {
		case editor:
			if ui.canDiscard() {
				ui.menu("")
			}
		case notice, home:
			return false
		case missing:
			if id == closeWindow {
				return false
			}
			ui.consent()
		default:
			if id == closeWindow {
				return false
			}
			ui.menu("")
		}
	case accept, rescan:
		ui.scan("")
	case browseSteam:
		if path := take(C.browse()); path != "" {
			ui.scan(path)
		}
	case rollbackMenu:
		ui.switchPage()
	case steamConsole:
		ui.console()
	case pasteReceipt:
		C.paste()
	case installPhase:
		ui.install()
	case restoreMenu:
		ui.restorePage()
	case restoreGame, restoreUser:
		ui.restoreAction(id)
	case openGame:
		problem(launch("xdg-open", ui.g.vault))
	case openUser:
		problem(launch("xdg-open", ui.p.backups))
	case editorMenu:
		ui.openEditor()
	case changeINI:
		ui.selectFile(int(C.selection()))
	case wheel:
		ui.wheelJump()
	case apply:
		ui.saveINI()
	case editValue:
		ui.field()
	}
	return true
}
func main() {
	runtime.LockOSThread()
	defer freeTemps()
	if C.start_ui(unsafe.Pointer(&linuxIcon[0]), C.size_t(len(linuxIcon)), cs(linuxTheme)) == 0 {
		fmt.Fprintln(os.Stderr, "P2RT needs a graphical desktop. On Steam Deck, switch to Desktop Mode.")
		os.Exit(1)
	}
	if os.Geteuid() == 0 {
		problem(errors.New("Run P2RT as the desktop user who owns your Steam installation."))
		return
	}
	release, err := acquireLinuxLock()
	if err != nil {
		problem(err)
		return
	}
	defer release()
	var ui linuxUI
	ui.consent()
	for {
		freeTemps()
		id := int(C.next_action())
		if id == 0 {
			C.wait_event()
			continue
		}
		if !ui.handle(id) {
			return
		}
	}
}
