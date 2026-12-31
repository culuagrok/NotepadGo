package app

import "github.com/egoist/mygo"

// requestInstanceLock reports whether this is the only NotepadGo that
// runs, on its profile; when another does, it hands it the files to open.
//
// MyGo keeps the lock in the folder for temporary files, which the
// environment names: started by a program with another TEMP, as Windows
// sometimes gives C:\Windows\TEMP to those it starts at sign-in, a second
// NotepadGo would find no lock, open the same session beside the first and
// save over it. The lock is therefore always taken in the user's own.
func requestInstanceLock() bool {
	defer useOwnTemp()()
	return mygo.App.RequestSingleInstanceLock()
}
