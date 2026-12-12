package main

import (
	"fmt"
	"unsafe"
)

const (
	winWidth  = 800
	winHeight = 590
	navy      = 0x0c1623
	panel     = 0x14263a
	plate     = 0x1c3248
	edge      = 0x334e65
	pale      = 0xb4cbda
	white     = 0xfaf5e8
	cyan      = 0x54dce7
	gold      = 0xffce4d
	red       = 0xff6a60
	green     = 0x75e5b2
	black     = 0x060e17
	center    = 0x25
	single    = 0x8024
	wrap      = 0x10
	right     = 0x8026
)
const (
	body = iota
	small
	bold
	heading
	title
	label
	mono
	giant
)

type canvas uintptr

func (dc canvas) text(f int, c uintptr, x, y, w, h int, s string, flags uintptr) {
	writeText(uintptr(dc), ui.fonts[f], c, box(x, y, w, h), s, flags)
}
func (dc canvas) block(x, y, w, h int, color uintptr) { paint(uintptr(dc), box(x, y, w, h), color) }
func (dc canvas) curve(x, y, w, h, r int, c uintptr)  { round(uintptr(dc), box(x, y, w, h), r, c) }
func (dc canvas) poly(color uintptr, values ...int) {
	var pts []point
	for i := 0; i < len(values); i += 2 {
		pts = append(pts, point{px(values[i]), px(values[i+1])})
	}
	brush, _, _ := makeBrush.Call(rgb(color))
	pen, _, _ := gdi.NewProc("GetStockObject").Call(8)
	prevPen, _, _ := selectObject.Call(uintptr(dc), pen)
	prev, _, _ := selectObject.Call(uintptr(dc), brush)
	gdi.NewProc("Polygon").Call(uintptr(dc), uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	selectObject.Call(uintptr(dc), prev)
	selectObject.Call(uintptr(dc), prevPen)
	drop.Call(brush)
}
func (dc canvas) stripe(x, y, width int) {
	dc.block(x, y, width, 8, black)
	for i := x; i < x+width-16; i += 20 {
		dc.poly(gold, i, y+8, i+8, y, i+18, y, i+10, y+8)
	}
}
func (dc canvas) screw(x, y int) {
	dc.curve(x-5, y-5, 11, 11, 6, black)
	dc.curve(x-4, y-5, 9, 9, 5, 0x54748b)
	dc.poly(0x182f43, x-3, y+1, x+1, y-3, x+3, y-2, x-1, y+2)
}
func (dc canvas) plate(x, y, width, height int) {
	dc.curve(x, y+4, width, height, 13, black)
	dc.curve(x, y, width, height, 13, edge)
	dc.curve(x+1, y+1, width-2, height-2, 12, panel)
}
func (dc canvas) header(editor bool) {
	dc.block(0, 0, winWidth, winHeight, navy)
	dc.block(0, 0, winWidth, 96, panel)
	dc.stripe(0, 96, winWidth)
	for i := 0; i < 9; i++ {
		dc.poly(0x172c42, 520+i*36, 0, 533+i*36, 0, 490+i*36, 96, 477+i*36, 96)
	}
	user.NewProc("DrawIconEx").Call(uintptr(dc), u(24), u(9), ui.icon, u(78), u(78), 0, 0, 3)
	line := "PHASE 2 ROLLBACK TOOL"
	if editor {
		line = "PROJECT PLAYTIME EDITOR"
	}
	dc.text(label, gold, 118, 14, 435, 22, "MPGA   /   MAKE PROJECT GREAT AGAIN", single)
	dc.text(title, white, 116, 32, 480, 49, line, single)
	dc.curve(602, 20, 169, 56, 8, black)
	dc.text(label, cyan, 604, 25, 165, 21, "INCINERATION", center)
	dc.text(small, white, 604, 45, 165, 22, "JUL 25   /   2023", center)
}
func (dc canvas) footer(text string, color uintptr) {
	dc.block(0, 520, 800, 1, edge)
	dc.block(0, 521, 800, 69, panel)
	dc.curve(29, 550, 11, 11, 6, color)
	dc.text(small, pale, 50, 535, 502, 40, text, single)
}
func (dc canvas) mainPage(a *app) {
	dc.header(false)
	switch a.page {
	case welcome:
		dc.text(label, cyan, 39, 122, 710, 25, "P2RT   /   BEFORE YOU START", single)
		dc.text(giant, white, 36, 150, 724, 49, "Rewind to Incineration.", single)
		dc.text(body, pale, 39, 210, 706, 60, "P2RT finds your Steam copy of Project: Playtime and lets you switch to the final Phase 2 build, restore a backup or edit your local settings.", wrap)
		dc.plate(35, 271, 730, 155)
		dc.block(36, 286, 4, 126, red)
		dc.text(heading, red, 58, 285, 677, 31, "Use at your own risk", single)
		dc.text(body, white, 58, 327, 678, 88, "This unofficial tool can change game files, saved data and the Steam update preference. Its authors are not responsible for lost data, damaged files or other problems. Keep your own backup. Online play is not guaranteed.", wrap)
		dc.text(small, pale, 39, 450, 710, 47, "Choosing “I agree” accepts these risks and starts a local scan. You choose what to change.", wrap)
		dc.footer("No files have been scanned or changed.", cyan)
	case missing:
		dc.text(label, red, 38, 130, 717, 24, "STEAM   /   INSTALLATION CHECK", single)
		dc.text(giant, white, 36, 164, 730, 55, "Game folder unavailable", single)
		dc.text(body, pale, 39, 233, 710, 72, "Unable to locate the Steam game directory for Project: Playtime. Install it from your Steam Library, wait for the download to finish, then click Rescan.", wrap)
		dc.plate(35, 312, 730, 122)
		dc.text(bold, gold, 58, 325, 684, 29, "Already installed?", single)
		dc.text(body, white, 58, 362, 680, 65, "Select the library with Browse. If you never added the game to your library, Steam has unlisted it and P2RT cannot add it to your account.", wrap)
		dc.footer("Waiting for a valid Steam installation.", red)
	case mainMenu:
		dc.text(label, cyan, 33, 112, 375, 24, "PROJECT: PLAYTIME   /   MAIN MENU", single)
		dc.text(bold, white, 32, 143, 614, 25, a.game.live, 0x4024)
		dc.text(label, gold, 446, 111, 318, 26, a.stateText(), right)
		dc.footer(a.noticeOr("Select an action. Your backups stay on this PC."), green)
	case rolling:
		dc.text(label, gold, 35, 122, 707, 24, "01   /   PHASE 2 ROLLBACK", single)
		if a.state == cached {
			dc.text(giant, white, 32, 161, 730, 49, "Use your saved Phase 2 copy", single)
			dc.text(body, pale, 36, 228, 711, 80, "P2RT will check your cached files, back up your current game and player data, then switch folders. You can restore either backup later.", wrap)
		} else {
			dc.text(heading, white, 35, 159, 454, 34, "1. Download the July 25 build", single)
			dc.text(body, pale, 36, 201, 712, 52, "Click Copy & open Steam. In the Console tab, press Ctrl+V and Enter. Wait for Steam to finish downloading the depot.", wrap)
			dc.text(heading, white, 35, 266, 715, 34, "2. Paste the completion line", single)
			dc.text(body, pale, 36, 306, 718, 47, "Copy the entire “Depot download complete” line from Steam, including the path and manifest. You can skip this if Steam cached the manifest.", wrap)
		}
		dc.plate(33, 408, 734, 91)
		dc.text(bold, white, 52, 416, 697, 29, "Close the game and choose Steam > Exit before switching.", single)
		dc.text(small, pale, 52, 448, 692, 45, "P2RT backs up your installation and player files. It defers background updates, but Steam can still update on launch or when you verify files.", wrap)
		dc.footer("", cyan)
		dc.text(small, pale, 175, 533, 372, 43, a.noticeOr("Your original installation will be saved."), single)
	case restoring:
		dc.text(label, cyan, 34, 121, 686, 26, "02   /   RESTORE BACKUP", single)
		dc.plate(33, 163, 734, 120)
		dc.text(heading, white, 54, 177, 400, 31, "Game files", single)
		msg := "No original game backup is waiting."
		if a.canRestore() {
			msg = "Return to your original installation and restore Steam’s previous update preference."
		}
		dc.text(body, pale, 54, 219, 447, 54, msg, wrap)
		dc.plate(33, 303, 734, 188)
		dc.text(heading, white, 54, 318, 420, 33, "Game user files", single)
		dc.text(body, pale, 54, 364, 684, 48, "Pick a snapshot of saves and settings. Your current files are backed up first.", wrap)
		if len(a.history) == 0 {
			dc.text(small, gold, 55, 418, 676, 36, "No player backups found for this Windows profile.", single)
		}
		dc.footer("", cyan)
		dc.text(small, pale, 164, 534, 194, 41, "Exit Steam first.", single)
	case busy:
		dc.text(label, cyan, 40, 149, 713, 23, "P2RT   /   WORK IN PROGRESS", single)
		dc.text(giant, white, 37, 200, 720, 59, a.status, single)
		dc.curve(40, 291, 720, 20, 9, black)
		if a.percent > 0 {
			dc.curve(42, 293, max(4, 716*a.percent/100), 16, 8, gold)
		}
		dc.text(bold, gold, 40, 327, 720, 27, fmt.Sprintf("%d%%", a.percent), right)
		dc.text(body, pale, 40, 380, 718, 68, "Keep the game and Steam closed. This window will return to the menu when the operation finishes.", wrap)
		dc.footer("Please leave this window open.", gold)
	}
}
func (dc canvas) actionCard(d drawItem, kind int) {
	accent := []uintptr{gold, cyan, red}[kind]
	back := uintptr(plate)
	if d.state&1 != 0 {
		back = 0x29465d
	}
	dc.block(0, 0, 736, 99, navy)
	dc.curve(0, 4, 736, 94, 13, black)
	border := uintptr(edge)
	if d.state&0x10 != 0 {
		border = accent
	}
	dc.curve(0, 0, 736, 94, 13, border)
	dc.curve(2, 2, 732, 90, 11, back)
	dc.curve(15, 13, 68, 68, 10, black)
	dc.curve(15, 11, 68, 67, 10, accent)
	switch kind {
	case 0:
		for _, x := range []int{25, 46} {
			dc.poly(navy, x, 45, x+20, 28, x+20, 62)
		}
	case 1:
		dc.curve(31, 30, 36, 32, 4, navy)
		dc.block(29, 27, 40, 9, navy)
		dc.block(31, 36, 36, 3, cyan)
		dc.curve(42, 44, 14, 5, 2, cyan)
	case 2:
		for i, v := range []int{40, 57, 45} {
			y := 31 + 13*i
			dc.curve(30, y, 39, 5, 2, navy)
			dc.curve(v-5, y-4, 12, 13, 6, navy)
			dc.curve(v-2, y-1, 6, 7, 3, red)
		}
	}
	dc.text(heading, white, 104, 14, 555, 34, getText(d.hwnd), single)
	detail := []string{"Install the last build before Forsaken.", "Bring back your game or your saved settings.", "Edit INI settings and bring back wheel jump."}[kind]
	if kind == 0 && ui.state == cached {
		detail = "Switch to your saved copy of Incineration."
	}
	if kind == 0 && ui.state == phaseActive {
		detail = "Your original installation is backed up."
	}
	dc.text(body, pale, 104, 49, 565, 29, detail, single)
	dc.poly(accent, 691, 35, 698, 35, 709, 46, 698, 57, 691, 57, 702, 46)
	dc.screw(724, 12)
	dc.screw(724, 81)
}
func (dc canvas) button(d drawItem) {
	id := int(d.id)
	if id >= idRollback && id <= idEditor {
		dc.actionCard(d, id-idRollback)
		return
	}
	r := d.area
	bg, fg, under := uintptr(plate), uintptr(white), uintptr(panel)
	if id == idSteam || id == idBrowse || id == idPick || id == idWheel || id == idMode {
		under = navy
	}
	if id == idAgree || id == idRescan || id == idInstall || id == idApply || id == idGame || id == idSteam {
		bg = gold
		fg = navy
	}
	if id == idWheel || id == idUsers {
		bg = cyan
		fg = navy
	}
	if d.state&4 != 0 {
		bg = 0x293c4e
		fg = 0x8da1b3
	} else if d.state&1 != 0 {
		bg = white
		fg = navy
	}
	paint(d.dc, r, under)
	border := uintptr(black)
	if d.state&0x10 != 0 {
		border = white
	}
	r.bottom -= px(1)
	round(d.dc, r, 9, border)
	r.top += px(2)
	r.left += px(2)
	r.right -= px(2)
	r.bottom -= px(4)
	round(d.dc, r, 7, bg)
	writeText(d.dc, ui.fonts[bold], fg, r, getText(d.hwnd), center)
}
