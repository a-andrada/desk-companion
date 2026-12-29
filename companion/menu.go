package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	menuType = 1 + iota
	menuWave
	menuTell
	menuPick
	menuFolder
	menuStop
	menuSound
	menuPeek
	menuOnTop
	menuGames
	menuFollow
	menuStayShapes
	menuDropPose
	menuAware
	menuDance
	menuGlitches
	menuSit
	menuReadKey
	menuRemind
	menuHide
	menuQuit

	menuMoods   = 100
	menuPoses   = 200
	menuSizes   = 300
	menuVolumes = 400
	menuCuts    = 500
	menuDyes    = 600
	menuRates   = 700
	menuChats   = 800
	menuSmall   = 900
	menuPaces   = 910
	menuMinutes = 920
	menuCancel  = 940
	menuFiles   = 1000
)

var quickReminders = []int{5, 10, 20, 30, 60}

func (c *character) openMenu() {
	files := soundsIn(c.lines)
	sounds := newMenu()
	for i, file := range files {
		sounds.add(menuFiles+i, strings.TrimSuffix(file, filepath.Ext(file)), false)
	}
	if len(files) > 0 {
		sounds.line()
	}
	sounds.add(menuPick, "Choose a sound file...", false)
	sounds.add(menuFolder, "Open the voice lines folder", false)
	sounds.add(menuStop, "Stop talking", false)

	colours := newMenu()
	for i, one := range dyes {
		if level := earned[one.id]; level > c.trustLevel() {
			colours.locked(one.label + "  [" + trustLevels[level].name + "]")
		} else {
			colours.add(menuDyes+i, one.label, one.id == c.HairDye)
		}
	}
	look := newMenu()
	look.sub("Mood", list(moods, menuMoods, c.Mood))
	look.sub("Pose", list(poses, menuPoses, c.Pose))
	look.sub("Hairstyle", list(cuts, menuCuts, c.Haircut))
	look.sub("Hair colour", colours)
	look.sub("Size", list(sizes, menuSizes, strconv.Itoa(c.Size)))

	remind := newMenu()
	for i, minutes := range quickReminders {
		remind.add(menuMinutes+i, fmt.Sprint("In ", minutes, " minutes"), false)
	}
	remind.add(menuRemind, "With a note or a time...", false)
	if len(c.Reminders) > 0 {
		remind.line()
		remind.info("Click one to cancel it")
		for i, one := range c.Reminders[:min(len(c.Reminders), 20)] {
			remind.add(menuCancel+i, one.label(), false)
		}
	}

	habits := newMenu()
	habits.sub("Idle chatter", list(chatters, menuChats, c.Chatter))
	habits.add(menuAware, "Notice what is going on", c.Aware)
	habits.add(menuDance, "Dance to music", c.Dance)
	habits.add(menuSit, "Sit on windows", c.SitOnWindows)
	habits.add(menuGlitches, "Glitch now and then", c.Glitches)
	habits.add(menuDropPose, "New pose after dragging", c.DropPose)
	habits.line()
	habits.add(menuFollow, "Follow the cursor", c.Follow)
	habits.add(menuStayShapes, "Stay abstract while following", c.StayShapes)

	display := newMenu()
	display.sub("Smoothness", list(rates, menuRates, strconv.Itoa(c.FPS)))
	display.sub("Smoothness when minimised", list(smallRates, menuSmall, strconv.Itoa(c.SmallFPS)))
	display.sub("Idle speed when minimised", list(smallPaces, menuPaces, strconv.Itoa(c.SmallPace)))
	display.add(menuOnTop, "Keep on top", c.OnTop)
	display.add(menuGames, "Hide during fullscreen games", c.HideInGames)

	sounds.line()
	sounds.sub("Volume", list(volumes, menuVolumes, strconv.Itoa(c.Volume)))
	sounds.add(menuSound, "Sound on", c.Sound)

	m := newMenu()
	m.title("COMPANION // ONLINE")
	m.info("Trust: " + trustLevels[c.trustLevel()].name + c.trustLeft())
	m.sub("Look", look)
	m.sub("Habits", habits)
	m.sub("Sound", sounds)
	m.sub("Display", display)
	m.line()
	m.add(menuTell, "Tell me something", false)
	m.add(menuWave, "Wave", false)
	m.add(menuType, "Type something to say...", false)
	reading := "Read selected text (Ctrl+Alt+R)"
	if c.ReadKey && c.readKeyTaken {
		reading = "Read selected text (shortcut is taken)"
	}
	m.add(menuReadKey, reading, c.ReadKey && !c.readKeyTaken)
	m.sub("Remind me", remind)
	m.line()
	m.add(menuPeek, "Minimise (just shapes)", c.Peeking)
	if c.away {
		m.add(menuHide, "Show", false)
	} else {
		m.add(menuHide, "Hide", false)
	}
	m.add(menuQuit, "Quit", false)
	if id := m.ask(c.window); id != 0 {
		c.choose(id, files)
	}
}

func list(choices []choice, first int, chosen string) menu {
	m := newMenu()
	for i, one := range choices {
		m.add(first+i, one.label, one.id == chosen)
	}
	return m
}

func (c *character) choose(id int, files []string) {
	switch {
	case id >= menuFiles:
		c.playFile(filepath.Join(c.lines, files[id-menuFiles]))
	case id >= menuCancel:
		c.forgetReminder(id - menuCancel)
	case id >= menuMinutes:
		c.remind(time.Now().Add(time.Duration(quickReminders[id-menuMinutes])*time.Minute), "")
	case id >= menuPaces:
		c.SmallPace, _ = strconv.Atoi(smallPaces[id-menuPaces].id)
		c.save(c.home)
	case id >= menuSmall:
		c.SmallFPS, _ = strconv.Atoi(smallRates[id-menuSmall].id)
		c.save(c.home)
	case id >= menuChats:
		c.Chatter = chatters[id-menuChats].id
		c.planChatter()
		c.save(c.home)
	case id >= menuRates:
		c.FPS, _ = strconv.Atoi(rates[id-menuRates].id)
		c.save(c.home)
	case id >= menuDyes:
		c.setHair(hair{c.Haircut, dyes[id-menuDyes].id})
	case id >= menuCuts:
		c.setHair(hair{cuts[id-menuCuts].id, c.HairDye})
	case id >= menuVolumes:
		c.Volume, _ = strconv.Atoi(volumes[id-menuVolumes].id)
		c.changeLoudness()
	case id >= menuSizes:
		pixels, _ := strconv.Atoi(sizes[id-menuSizes].id)
		c.setSize(pixels)
	case id >= menuPoses:
		c.setPose(poses[id-menuPoses].id)
	case id >= menuMoods:
		c.setMood(moods[id-menuMoods].id)
	case id == menuSound:
		c.Sound = !c.Sound
		c.changeLoudness()
	case id == menuWave:
		c.startWave()
	case id == menuTell:
		c.monologue()
	case id == menuType:
		openTypeBox(false)
	case id == menuRemind:
		openTypeBox(true)
	case id == menuAware:
		c.Aware = !c.Aware
		c.save(c.home)
	case id == menuDance:
		c.Dance = !c.Dance
		c.dirty = true
		c.save(c.home)
	case id == menuGlitches:
		c.Glitches = !c.Glitches
		c.save(c.home)
	case id == menuSit:
		c.SitOnWindows = !c.SitOnWindows
		if !c.SitOnWindows && c.perch.window != 0 {
			c.fall()
		}
		c.save(c.home)
	case id == menuReadKey:
		c.ReadKey = !c.ReadKey || c.readKeyTaken
		unregisterReadKey(c.window)
		c.readKeyTaken = c.ReadKey && !registerReadKey(c.window)
		c.save(c.home)
	case id == menuPick:
		if file := askForSound(c.window, c.lines); file != "" {
			c.playFile(file)
		}
	case id == menuFolder:
		openFolder(c.lines)
	case id == menuStop:
		c.stopTalking()
	case id == menuPeek:
		c.setPeeking(!c.Peeking)
	case id == menuOnTop:
		c.OnTop = !c.OnTop
		c.putInPlace()
		c.save(c.home)
	case id == menuFollow:
		c.Follow = !c.Follow
		c.putInPlace()
		c.save(c.home)
	case id == menuStayShapes:
		c.StayShapes = !c.StayShapes
		if c.StayShapes && !c.Follow { // it means nothing without following
			c.Follow = true
			c.putInPlace()
		}
		c.save(c.home)
	case id == menuDropPose:
		c.DropPose = !c.DropPose
		c.save(c.home)
	case id == menuGames:
		c.HideInGames = !c.HideInGames
		c.save(c.home)
	case id == menuHide:
		c.setAway(!c.away)
	case id == menuQuit:
		c.quit()
		return
	}
	c.tick()
}

// changeLoudness also reaches the sound that is playing: Windows is still reading it.
func (c *character) changeLoudness() {
	if c.speech != nil {
		copy(playing, c.speech.sound.wav(c.loudness()))
	}
	c.save(c.home)
}
