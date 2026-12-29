package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const voiceRest = 3 * time.Minute // close the voice program after this long without work

// voice turns text into sound with a separate program: her own voice in Python, or the
// Windows voice if hers is not installed. It takes one request at a time: a line in
// ("output file<TAB>text" as base64), a line out (READY, then OK or FAIL).
type voice struct {
	home     string
	program  *exec.Cmd
	input    io.WriteCloser
	ready    bool
	waiting  []job // the first one is being made
	made     int
	asked    bool
	unwanted bool // she was told to stop while a sentence was being made
	until    time.Time
}

type job struct {
	text, file string
	aloud      bool // play it as soon as it is made
}

func exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

func (v *voice) own() bool {
	return exists(v.home, "voice", "env", "Scripts", "python.exe") && exists(v.home, "voice", "model", "READY")
}

var spokenFiles = filepath.Join(os.TempDir(), fmt.Sprint("desk-companion-says-", os.Getpid(), "-"))

// madeByVoice tells her own spoken files, which are deleted after use, from the user's.
func (c *character) madeByVoice(file string) bool {
	return strings.HasPrefix(file, spokenFiles) || filepath.Dir(file) == filepath.Join(c.home, "reminders")
}

// say makes and plays a text piece by piece, so that a long one starts soon.
func (v *voice) say(text string) {
	pieces := sentences(text, 200)
	for _, piece := range pieces {
		v.made++
		v.waiting = append(v.waiting, job{piece, fmt.Sprint(spokenFiles, v.made, ".wav"), true})
	}
	if len(pieces) > 0 {
		v.start()
	}
}

// prepare only makes the file.
func (v *voice) prepare(text, file string) {
	v.waiting = append(v.waiting, job{text, file, false})
	v.start()
}

// sentences cuts a text into whole sentences, joined up to a number of letters.
func sentences(text string, limit int) (parts []string) {
	one := ""
	for _, word := range strings.Fields(text) {
		if one != "" && len(one)+len(word) >= limit {
			parts, one = append(parts, one), ""
		}
		one = strings.TrimSpace(one + " " + word)
		if strings.HasSuffix(word, ".") || strings.HasSuffix(word, "!") || strings.HasSuffix(word, "?") {
			parts, one = append(parts, one), ""
		}
	}
	if one != "" {
		parts = append(parts, one)
	}
	var joined []string
	for _, part := range parts {
		if last := len(joined) - 1; last >= 0 && len(joined[last])+len(part) < limit {
			joined[last] += " " + part
		} else {
			joined = append(joined, part)
		}
	}
	return joined
}

// speaking says whether something is on its way that will be played.
func (v *voice) speaking() bool {
	for i, one := range v.waiting {
		if one.aloud && !(i == 0 && v.unwanted) {
			return true
		}
	}
	return false
}

// working says whether the voice keeps the processor busy.
func (v *voice) working() bool { return len(v.waiting) > 0 || v.program != nil && !v.ready }

func (v *voice) start() {
	v.until = time.Now().Add(voiceRest)
	if v.program != nil {
		return
	}
	program := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", filepath.Join(v.home, "voice", "windows-voice.ps1"))
	if v.own() {
		program = exec.Command(filepath.Join(v.home, "voice", "env", "Scripts", "python.exe"),
			"-u", filepath.Join(v.home, "voice", "speak.py"))
	}
	program.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	input, err := program.StdinPipe()
	if err != nil {
		v.failed(err)
		return
	}
	output, err := program.StdoutPipe()
	if err == nil {
		err = program.Start()
	}
	if err != nil {
		v.failed(err)
		return
	}
	v.program, v.input, v.ready = program, input, false
	go func() {
		lines := bufio.NewScanner(output)
		for lines.Scan() {
			word := strings.TrimSpace(lines.Text())
			later(func() {
				if v.program == program {
					v.heard(word)
				}
			})
		}
		err := program.Wait()
		later(func() {
			if v.program == program { // it ended by itself
				v.failed(err)
			}
		})
	}()
}

func (v *voice) heard(word string) {
	switch {
	case word == "READY":
		v.ready = true
	case v.asked && (word == "OK" || word == "FAIL"):
		v.asked = false
		one := v.waiting[0]
		v.waiting = v.waiting[1:]
		switch {
		case one.aloud && v.unwanted || !one.aloud && !her.reminderUses(one.file):
			os.Remove(one.file)
		case word == "FAIL":
			her.play(step{"skeptical", 1500 * time.Millisecond})
		case one.aloud:
			her.queue = append(her.queue, one.file)
			her.tick()
		}
		v.unwanted = false
	}
}

// mind hands over the next text, and lets the program go in the end.
func (v *voice) mind(now time.Time) {
	if v.program != nil {
		if len(v.waiting) > 0 || typeBoxOpen() {
			v.until = now.Add(voiceRest)
		} else if now.After(v.until) {
			v.stop()
		}
		if len(v.waiting) > 0 && v.ready && !v.asked {
			v.asked = true
			request := base64.StdEncoding.EncodeToString([]byte(v.waiting[0].file + "\t" + v.waiting[0].text))
			if _, err := io.WriteString(v.input, request+"\n"); err != nil {
				v.failed(err)
			}
		}
	}
	switch {
	case !typeBoxOpen() || box.reminder || v.program == nil:
	case !v.own():
		setTypeNote("Using the Windows voice.")
	case !v.ready:
		setTypeNote("Loading her voice, up to a minute...")
	case len(v.waiting) > 0:
		setTypeNote("Working on it...")
	default:
		setTypeNote("Ready.")
	}
}

func (v *voice) forget() {
	var kept []job
	for i, one := range v.waiting {
		if !one.aloud || i == 0 && v.asked {
			kept = append(kept, one)
		}
	}
	v.unwanted = v.asked && v.waiting[0].aloud
	v.waiting = kept
}

func (v *voice) failed(err error) {
	log.Print("the voice program stopped: ", err)
	v.stop()
	v.waiting = nil
	setTypeNote("The voice did not start.")
	her.play(step{"concerned", 1500 * time.Millisecond})
}

func (v *voice) stop() {
	if program := v.program; program != nil {
		v.input.Close()
		program.Process.Kill()
	}
	v.program, v.ready, v.asked, v.unwanted = nil, false, false, false
}
