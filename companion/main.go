// Desk Companion: a small animated character on the Windows desktop.
//
// Everything about her runs on one thread, the one that owns her window. Slow work
// (loading, the voice program) happens beside it and reports back through later().
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var her *character

// logName is the file in the temp folder where problems are written down.
var logName = "desk-companion.log"

func main() {
	runtime.LockOSThread() // a window belongs to the thread that made it
	words := os.Args[1:]
	if tellRunningCopy(words) {
		return
	}
	exe, err := os.Executable()
	check(err)
	home := filepath.Dir(exe)
	if file, err := os.Create(filepath.Join(os.TempDir(), logName)); err == nil {
		log.SetOutput(file)
	}

	her = newCharacter(home)
	her.window = openWindow("Desk Companion")
	her.setPicture()
	if her.ReadKey {
		her.readKeyTaken = !registerReadKey(her.window)
	}
	addTrayIcon(her.window, filepath.Join(her.art, "pose-stand.png"))
	if len(words) > 0 {
		her.obey(words)
	} else {
		her.arrive()
	}
	her.tick()
	runMessages()
}

func check(err error) {
	if err != nil {
		showError(err.Error())
		os.Exit(1)
	}
}

// extraCommand is only filled in by trial builds.
var extraCommand = func(*character, []string) {}

// obey carries out a command from the start file, for example: say "Hello there"
func (c *character) obey(words []string) {
	value := ""
	if len(words) == 0 {
		words = []string{"show"}
	}
	if len(words) > 1 {
		value = words[1]
	}
	switch words[0] {
	case "show":
		c.setAway(false)
	case "hide":
		c.setAway(true)
	case "peek":
		c.setPeeking(true)
	case "wave":
		c.startWave()
	case "mood":
		c.setMood(value)
	case "pose":
		c.setPose(value)
	case "hair":
		c.setHair(hair{value, c.HairDye})
	case "colour":
		c.setHair(hair{c.Haircut, value})
	case "size":
		if pixels, err := strconv.Atoi(value); err == nil {
			c.setSize(pixels)
		}
	case "play":
		c.playFile(value)
	case "say":
		c.voice.say(value)
	case "remind":
		if at, what, ok := readReminder(strings.Join(words[1:], " "), time.Now()); ok {
			c.remind(at, what)
		}
	case "type":
		openTypeBox(false)
	case "quit":
		c.quit()
	default:
		extraCommand(c, words)
	}
}
