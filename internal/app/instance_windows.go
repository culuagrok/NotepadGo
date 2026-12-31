package app

import (
	"log"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// useOwnTemp makes the user's own Temp folder, that of their local app
// data, the one for temporary files, whatever the environment says, until
// restore is called.
func useOwnTemp() (restore func()) {
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		log.Println("instance lock:", err)
		return func() {}
	}
	dir := filepath.Join(local, "Temp")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return func() {}
	}
	// Windows looks at TMP before TEMP.
	old, set := os.LookupEnv("TMP")
	if err := os.Setenv("TMP", dir); err != nil {
		log.Println("instance lock:", err)
		return func() {}
	}
	return func() {
		if set {
			os.Setenv("TMP", old)
		} else {
			os.Unsetenv("TMP")
		}
	}
}
