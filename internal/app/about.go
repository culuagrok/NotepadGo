package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

const (
	// Name is the app's name, as mygo.json gives it.
	Name        = "NotepadGo"
	appSummary  = "A simple plain-text editor with encoding and line ending control."
	appHomepage = "https://github.com/culuagrok/NotepadGo"
)

// appName is what the app is called: Name, or "NotepadGo Test" in a test
// build (testBuild).
const appName = Name + buildSuffix

// aboutMessage returns the title, message and detail of the About dialog.
func aboutMessage(version string) (title, message, detail string) {
	return "About " + appName, appName + " " + version, appSummary + "\n" + appHomepage
}

// showAbout shows the About dialog without blocking the main thread.
func showAbout(win *mygo.Window) {
	title, message, detail := aboutMessage(mygo.App.Version())
	go mygo.Dialog.Message(mygo.MessageOptions{
		Parent: win, Type: mygo.MessageInfo, Title: title, Message: message, Detail: detail,
	})
}

// helpMenu is Help > About and Check for Updates. The update window is the
// one of the updater plugin: it asks before it downloads, and offers a
// restart once the update is installed. A test build never updates; it
// offers to switch its profile instead (profile.go).
func helpMenu() *mygo.MenuItem {
	items := []*mygo.MenuItem{
		{Label: "About " + appName, Click: func(_ *mygo.MenuItem, win *mygo.Window) { showAbout(win) }},
	}
	if !testBuild {
		items = append(items, updater.MenuItem())
	} else {
		items = append(items, &mygo.MenuItem{Label: profileLabel(), Click: func(_ *mygo.MenuItem, win *mygo.Window) { go switchProfile(win) }})
	}
	return &mygo.MenuItem{Label: "Help", Submenu: items}
}
