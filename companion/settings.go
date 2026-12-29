package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
)

type choice struct{ id, label string }

var moods = []choice{
	{"relaxed", "Relaxed"}, {"happy", "Happy"}, {"attentive", "Attentive"}, {"smirk", "Smirk"},
	{"flirty", "Flirty"}, {"excited", "Excited"}, {"laughing", "Laughing"}, {"thinking", "Thinking"},
	{"focused", "Focused"}, {"skeptical", "Skeptical"}, {"surprised", "Surprised"},
	{"embarrassed", "Embarrassed"}, {"concerned", "Concerned"}, {"sad", "Sad"},
	{"annoyed", "Annoyed"}, {"sleepy", "Sleepy"},
}

var poses = []choice{
	{"stand", "Stand"}, {"sit-floor", "Sit on the floor"}, {"sit-edge", "Sit on an edge"},
	{"crouch", "Crouch"}, {"sleep", "Sleep"}, {"ceiling", "Hang by the hands"},
	{"ceiling-upside-down", "Hang upside down"}, {"dock-left", "Hold on to the left"},
	{"dock-right", "Hold on to the right"},
}

var sizes = []choice{{"260", "Tiny"}, {"340", "Small"}, {"440", "Medium"}, {"580", "Large"}, {"780", "Huge"}}
var rates = []choice{{"60", "60 fps"}, {"120", "120 fps (smoother)"}}
var smallPaces = []choice{{"0", "Still"}, {"10", "Very slow"}, {"20", "Slow"}, {"40", "Medium"}, {"100", "Fast"}} // percent
var smallRates = []choice{{"0", "Same as normal"}, {"30", "30 fps"}, {"60", "60 fps"}, {"120", "120 fps"}}
var volumes = []choice{{"100", "100 %"}, {"75", "75 %"}, {"50", "50 %"}, {"25", "25 %"}, {"10", "10 %"}}

func find(list []choice, id string) int {
	for i, one := range list {
		if one.id == id {
			return i
		}
	}
	return -1
}

// settings are what she remembers between starts.
type settings struct {
	Mood        string
	Pose        string
	Haircut     string
	HairDye     string
	Size        int
	Feet        *point `json:",omitempty"` // where she stands on the desktop
	OnTop       bool
	Peeking     bool
	HideInGames bool // gone while another program fills the screen
	Sound       bool
	Volume      int
	Follow      bool   // go after the cursor
	StayShapes  bool   // follow the cursor as shapes all the time
	FPS         int    // pictures a second while she moves
	Chatter     string // how often she talks by herself
	DropPose    bool   // take another pose after being dragged

	SmallFPS     int    // the same while minimised; 0 is the same as FPS. Nothing else may change it
	SmallPace    int    // how fast the shapes change while minimised, in percent
	SmallAt      *point `json:",omitempty"` // where the middle of her is while minimised
	Aware        bool   // remarks about long work, late hours, the processor and so on
	Dance        bool   // to music
	Glitches     bool
	SitOnWindows bool
	OnWindow     bool // she sat on one when she was closed
	ReadKey      bool // Ctrl+Alt+R reads the selected text aloud
	Trust        int
	TrustTold    int    // the last level she spoke about
	Morning      string // the date of her last good morning
	Reminders    []reminder
}

func loadSettings(home string) settings {
	s := settings{Mood: "relaxed", Pose: "stand", FPS: 60, Chatter: "normal", Haircut: "wild", HairDye: "red", Size: 440, OnTop: true, HideInGames: true, DropPose: true, Sound: true, Volume: 75,
		SmallPace: 20, Aware: true, Dance: true, Glitches: true, SitOnWindows: true, ReadKey: true}
	if data, err := os.ReadFile(filepath.Join(home, "settings.json")); err == nil {
		if err := json.Unmarshal(data, &s); err != nil {
			log.Print("settings.json: ", err)
		}
	}
	if find(moods, s.Mood) < 0 {
		s.Mood = "relaxed"
	}
	if find(poses, s.Pose) < 0 {
		s.Pose = "stand"
	}
	if find(rates, strconv.Itoa(s.FPS)) < 0 {
		s.FPS = 60
	}
	if find(smallPaces, strconv.Itoa(s.SmallPace)) < 0 {
		s.SmallPace = 20
	}
	if find(smallRates, strconv.Itoa(s.SmallFPS)) < 0 {
		s.SmallFPS = 0
	}
	if find(chatters, s.Chatter) < 0 {
		s.Chatter = "normal"
	}
	if find(cuts, s.Haircut) < 0 {
		s.Haircut = "wild"
	}
	if find(dyes, s.HairDye) < 0 {
		s.HairDye = "red"
	}
	if find(sizes, strconv.Itoa(s.Size)) < 0 {
		s.Size = 440
	}
	s.Volume = min(max(s.Volume, 0), 100)
	return s
}

func (s settings) save(home string) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(home, "settings.json"), data, 0o644)
	}
	if err != nil {
		log.Print("could not save the settings: ", err)
	}
}
