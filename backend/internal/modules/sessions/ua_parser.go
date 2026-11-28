package sessions

import (
	"strings"

	"github.com/mssola/user_agent"
)

type UAParser struct{}

func NewUAParser() *UAParser {
	return &UAParser{}
}

func (p *UAParser) Parse(rawUA string) (device, os, browser string) {
	if strings.TrimSpace(rawUA) == "" {
		return "Desconhecido", "Desconhecido", "Desconhecido"
	}
	ua := user_agent.New(rawUA)

	bname, _ := ua.Browser()
	browser = strings.TrimSpace(bname)
	if browser == "" {
		browser = "Desconhecido"
	}

	os = strings.TrimSpace(ua.OS())
	if os == "" {
		os = "Desconhecido"
	}

	switch {
	case ua.Bot():
		device = "Bot"
	case ua.Mobile():
		device = "Mobile"
	default:
		device = "Desktop"
	}

	return device, os, browser
}
