package view

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
)

type iconSet struct {
	waiting, running, done, idle string
	shown, hidden                string
}

func (s iconSet) all() []string {
	return []string{s.waiting, s.running, s.done, s.idle, s.shown, s.hidden}
}

var (
	nerdIcons = iconSet{
		waiting: "\uf06a", running: "\uf110", done: "\uf058", idle: "\uf10c",
		shown: "\U000f0132", hidden: "\U000f0131",
	}
	plainIcons = iconSet{
		waiting: "!", running: "●", done: "◉", idle: "○",
		shown: "■", hidden: "□",
	}
)

var icons = sync.OnceValue(func() iconSet {
	// NOTE: over SSH the text is drawn with the fonts of the other machine, which cannot be asked.
	remote := os.Getenv("SSH_CONNECTION") != ""
	return chooseIcons(os.Getenv("SLARM_ICONS"), remote, func() bool { return fontHas(nerdIcons) })
})

func chooseIcons(setting string, remote bool, nerdFont func() bool) iconSet {
	switch {
	case setting == "nerd":
		return nerdIcons
	case setting != "plain" && !remote && nerdFont():
		return nerdIcons
	default:
		return plainIcons
	}
}

func fontHas(set iconSet) bool {
	out, err := exec.Command("fc-list", charsetPattern(set), "family").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func charsetPattern(set iconSet) string {
	var codes []string
	for _, r := range strings.Join(set.all(), "") {
		codes = append(codes, fmt.Sprintf("%x", r))
	}
	return ":charset=" + strings.Join(codes, " ")
}
