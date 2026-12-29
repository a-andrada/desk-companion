package main

import (
	"math/rand/v2"
	"strings"
	"time"
)

// Now and then she talks by herself: a remark, a story or a long rant.

var chatters = []choice{{"off", "Off"}, {"rare", "Now and then"}, {"normal", "Regularly"}, {"often", "Chatterbox"}}

// The shortest and longest silence between two of them, in minutes.
var silences = map[string][2]float64{"rare": {20, 40}, "normal": {5, 12}, "often": {1.5, 4}}

const nobodyThere = 5 * time.Minute // no mouse or keyboard for so long: nobody is listening

// planChatter decides when she will talk next.
func (c *character) planChatter() {
	if long, on := silences[c.Chatter]; on {
		c.nextChat = time.Now().Add(between(long[0]*60, long[1]*60))
	}
}

// chatter talks when it is time and nothing speaks against it.
func (c *character) chatter(now time.Time, talking bool) {
	if c.Chatter == "off" || now.Before(c.nextChat) {
		return
	}
	if talking || c.busy() || c.senses.want != "" {
		return // as soon as she is free
	}
	c.planChatter()
	if c.Peeking || c.Pose == "sleep" || !c.Sound || idleTime() > nobodyThere {
		return // not now, but she tries again later
	}
	c.monologue()
}

// monologue says something of her own: mostly short, sometimes long.
func (c *character) monologue() {
	kinds := []string{"idle_short", "idle_story", "idle_rant"}
	switch dice := rand.Float64(); {
	case dice < 0.15:
		kinds = []string{"idle_rant", "idle_story", "idle_short"}
	case dice < 0.4:
		kinds = []string{"idle_story", "idle_short", "idle_rant"}
	}
	if c.trustLevel() >= 3 && rand.IntN(8) == 0 { // only for people she trusts
		kinds = append([]string{"idle_secret"}, kinds...)
	}
	for _, kind := range kinds { // the next kind if there are no recordings of this one
		if len(soundsIn(c.linesFor(kind))) > 0 {
			c.react(kind)
			return
		}
	}
}

// changeFace keeps her face alive during a long story.
func (c *character) changeFace(now time.Time) {
	if s := c.speech; s != nil && strings.HasPrefix(s.kind, "idle_") && now.After(s.nextFace) {
		s.nextFace = now.Add(between(3, 7))
		faces := []string{"", "smirk", "happy", "thinking", "excited", "skeptical", "attentive", "flirty"}
		s.face = faces[rand.IntN(len(faces))]
	}
}
