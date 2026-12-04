package main

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
)

// buildMenu membuat menu native macOS. Callback hanya meng-emit event Wails;
// frontend yang memutuskan aksi.
func buildMenu(b *Bridge) *menu.Menu {
	// Wails v2 tidak bisa menggelapkan menu bar Windows (selalu putih di UI gelap).
	// Di Windows menu native dihilangkan; aksinya ada di palette, menu roda gigi,
	// dan pintasan frontend (Ctrl+Shift+O, dst.).
	if runtime.GOOS == "windows" {
		return nil
	}
	emitPlain := func(name string) menu.Callback {
		return func(_ *menu.CallbackData) { b.emit(name) }
	}
	emitZoom := func(action string) menu.Callback {
		return func(_ *menu.CallbackData) {
			b.emit(EventMenuZoom, map[string]string{"action": action})
		}
	}

	m := menu.NewMenu()
	mac := runtime.GOOS == "darwin"
	if mac {
		m.Append(menu.AppMenu())
	}

	file := menu.NewMenu()
	// Windows/Linux: Ctrl polos dipakai terminal, jadi gunakan Ctrl+Shift (+Alt).
	openAcc := keys.CmdOrCtrl("o")
	newWsAcc := keys.Combo("o", keys.CmdOrCtrlKey, keys.ShiftKey)
	if !mac {
		openAcc = keys.Combo("o", keys.ControlKey, keys.ShiftKey)
		newWsAcc = keys.Combo("o", keys.ControlKey, keys.ShiftKey, keys.OptionOrAltKey)
	}
	file.Append(menu.Text("Open Folder...", openAcc, emitPlain(EventMenuOpenFolder)))
	file.Append(menu.Text("New Workspace from Folder...", newWsAcc, emitPlain(EventMenuNewWorkspaceFromFolder)))
	if !mac {
		file.Append(menu.Separator())
		file.Append(menu.Text("Exit", keys.Combo("q", keys.ControlKey, keys.ShiftKey), func(_ *menu.CallbackData) { b.quit() }))
	}
	m.Append(menu.SubMenu("File", file))

	m.Append(menu.EditMenu())

	view := menu.NewMenu()
	// Di Windows pintasan zoom (Ctrl+=, Ctrl+-, Ctrl+0) ditangani frontend, bukan akselerator menu.
	zoomAcc := func(k string) *keys.Accelerator {
		if mac {
			return keys.CmdOrCtrl(k)
		}
		return nil
	}
	view.Append(menu.Text("Zoom In", zoomAcc("="), emitZoom("in")))
	view.Append(menu.Text("Zoom Out", zoomAcc("-"), emitZoom("out")))
	view.Append(menu.Text("Actual Size", zoomAcc("0"), emitZoom("reset")))
	view.Append(menu.Separator())
	leftAcc := keys.CmdOrCtrl("b")
	rightAcc := keys.Combo("b", keys.CmdOrCtrlKey, keys.OptionOrAltKey)
	if !mac {
		leftAcc = keys.Combo("b", keys.ControlKey, keys.ShiftKey)
		rightAcc = keys.Combo("b", keys.ControlKey, keys.ShiftKey, keys.OptionOrAltKey)
	}
	view.Append(menu.Text("Toggle Left Sidebar", leftAcc, emitPlain(EventMenuToggleSidebarLeft)))
	view.Append(menu.Text("Toggle Right Sidebar", rightAcc, emitPlain(EventMenuToggleSidebarRight)))
	m.Append(menu.SubMenu("View", view))

	if mac {
		m.Append(menu.WindowMenu())
	}
	return m
}
