package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type reminder struct {
	At   time.Time
	Text string
	File string `json:",omitempty"` // her voice saying it, made in advance
}

// readReminder understands "20 stretch" (minutes) and "18:30 dinner" (a time).
func readReminder(typed string, now time.Time) (at time.Time, what string, ok bool) {
	first, rest, _ := strings.Cut(strings.TrimSpace(typed), " ")
	rest = strings.TrimSpace(rest)
	for _, unit := range []string{"minutes", "minute", "mins", "min", "m"} {
		if word, after, _ := strings.Cut(rest, " "); strings.EqualFold(word, unit) {
			rest = strings.TrimSpace(after)
			break
		}
	}
	if clock, err := time.Parse("15:04", first); err == nil {
		at = time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
		if !at.After(now) {
			at = at.AddDate(0, 0, 1)
		}
		return at, rest, true
	}
	minutes, err := strconv.ParseFloat(strings.TrimSuffix(strings.ReplaceAll(first, ",", "."), "m"), 64)
	if err != nil || !(minutes > 0 && minutes <= 7*24*60) {
		return at, "", false
	}
	return now.Add(time.Duration(minutes * float64(time.Minute))), rest, true
}

func (r reminder) label() string {
	text := r.At.Format("15:04")
	if r.Text != "" {
		letters := []rune(r.Text)
		if len(letters) > 28 {
			letters = append(letters[:27], '…')
		}
		text += "  " + string(letters)
	}
	return text
}

func (c *character) remind(at time.Time, text string) {
	one := reminder{At: at, Text: text}
	if text != "" {
		folder := filepath.Join(c.home, "reminders")
		if os.MkdirAll(folder, 0o755) == nil {
			one.File = filepath.Join(folder, fmt.Sprint(time.Now().UnixNano(), ".wav"))
			c.voice.prepare(spokenReminder(text), one.File)
		}
	}
	c.Reminders = append(c.Reminders, one)
	c.save(c.home)
	if !c.busy() {
		c.react("reminder_set")
	}
}

func (c *character) forgetReminder(i int) {
	if i < len(c.Reminders) {
		if file := c.Reminders[i].File; file != "" {
			os.Remove(file)
		}
		c.Reminders = append(c.Reminders[:i:i], c.Reminders[i+1:]...)
		c.save(c.home)
	}
}

// checkReminders speaks up when one is due, even if she is hidden or minimised.
func (c *character) checkReminders(now time.Time) {
	for i, one := range c.Reminders {
		if now.Before(one.At) {
			continue
		}
		c.Reminders = append(c.Reminders[:i:i], c.Reminders[i+1:]...)
		c.save(c.home)
		what := one.Text
		if what == "" {
			what = "Time is up."
		}
		showNote("Reminder", what)
		if c.away {
			c.setAway(false)
		}
		if c.speech != nil {
			stopSound()
			c.speech = nil
		}
		c.react("reminder")
		switch {
		case one.Text == "":
		case one.File != "" && exists(one.File):
			c.queue = append([]string{one.File}, c.queue...)
		default:
			c.voice.say(spokenReminder(one.Text))
		}
		return // the next one at the next look
	}
}

func spokenReminder(text string) string { return "You wanted me to remind you: " + text }

func (c *character) reminderUses(file string) bool {
	for _, one := range c.Reminders {
		if one.File == file {
			return true
		}
	}
	return false
}
