package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// A test build runs on a profile of its own, that of "NotepadGo Test", or,
// chosen in Help, on the one of NotepadGo: its settings, session, window
// places and single instance, to test on what is really used. One profile
// serves one app at a time: on NotepadGo's, the test build is the instance
// of NotepadGo, and while NotepadGo runs, starting it brings NotepadGo
// forward.

// quitFlag, given to a test build, makes the one running quit as from the
// menu, keeping its tabs: scripts/build-test.ps1 closes it so before it
// builds, and starts it again after.
const quitFlag = "--quit"

// stableProfile tells a test build running on NotepadGo's profile, as Run
// decides from stableProfileMark.
var stableProfile bool

// stableProfileMark is the file whose presence makes a test build run on
// NotepadGo's profile. It is in the test build's own folder of user data,
// which stays where it is whichever profile runs.
func stableProfileMark() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, Name+" Test", "use-stable-profile")
}

func markedStableProfile() bool {
	f := stableProfileMark()
	if f == "" {
		return false
	}
	_, err := os.Stat(f)
	return err == nil
}

// profileName names the profile this run uses, which names its folder of
// user data and its single instance lock.
func profileName() string {
	if stableProfile {
		return Name
	}
	return appName
}

// titleName is the app's name in window titles: a test build on NotepadGo's
// profile says so.
func titleName() string {
	if stableProfile {
		return appName + " · " + Name + " profile"
	}
	return appName
}

const (
	useStableProfileLabel = "Use " + Name + " Profile…"
	useTestProfileLabel   = "Use Test Profile…"
)

// profileLabel is the Help item of a test build that switches to the other
// profile.
func profileLabel() string {
	if stableProfile {
		return useTestProfileLabel
	}
	return useStableProfileLabel
}

// switchProfile asks, then restarts a test build on the other profile. It
// runs on a goroutine.
func switchProfile(win *mygo.Window) {
	message := "Restart " + appName + " on the profile of " + Name + "?"
	detail := "It opens with the settings, tabs and window places of " + Name + ", and saves into them. Quit " + Name + " first: while it runs, starting " + appName + " on its profile only brings " + Name + " forward."
	if stableProfile {
		message = "Restart " + appName + " on its own profile?"
		detail = "It opens with the settings, tabs and window places of " + appName + ", apart from those of " + Name + "."
	}
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: win, Type: mygo.MessageQuestion, Title: appName, Message: message, Detail: detail,
		Buttons: []string{"Restart", "Cancel"}, DefaultButton: 0, CancelButton: 1,
	})
	if err != nil || r.Button != 0 {
		return
	}
	mark := stableProfileMark()
	if mark == "" {
		err = errors.New("no folder for user data")
	} else if stableProfile {
		if err = os.Remove(mark); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else if err = os.MkdirAll(filepath.Dir(mark), 0o755); err == nil {
		err = os.WriteFile(mark, nil, 0o644)
	}
	if err != nil {
		mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageError, Title: appName, Message: "The profile could not be switched.", Detail: err.Error()})
		return
	}
	mygo.App.Relaunch()
}
