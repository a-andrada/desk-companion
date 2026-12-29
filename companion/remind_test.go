package main

import (
	"strings"
	"testing"
	"time"
)

func TestReadReminder(t *testing.T) {
	now := time.Date(2030, 1, 1, 17, 0, 0, 0, time.Local)
	for typed, want := range map[string]string{
		"20 stretch":          "01 17:20 stretch",
		"5":                   "01 17:05 ",
		"15 min check pasta":  "01 17:15 check pasta",
		"10 minutes":          "01 17:10 ",
		"18:30 dinner":        "01 18:30 dinner",
		"9:00 call the bank":  "02 09:00 call the bank",
		"2,5 tea":             "01 17:02 tea",
		"30m stand up please": "01 17:30 stand up please",
		"stretch":             "", "": "", "-5 x": "", "0 x": "", "NaN x": "", "99999 x": "", "25:00 x": "",
	} {
		got := ""
		if at, what, ok := readReminder(typed, now); ok {
			got = at.Format("02 15:04 ") + what
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
}

func TestSentences(t *testing.T) {
	long := strings.Repeat("One two three four. ", 40) + strings.Repeat("word ", 200)
	parts := sentences(long, 200)
	for _, part := range parts {
		if len(part) > 200 || part == "" {
			t.Errorf("a part of %d letters", len(part))
		}
	}
	if strings.Join(parts, " ") != strings.Join(strings.Fields(long), " ") {
		t.Error("something got lost")
	}
	if len(sentences("  ", 200)) != 0 {
		t.Error("nothing should stay nothing")
	}
}
