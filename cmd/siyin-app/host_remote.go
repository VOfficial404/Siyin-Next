//go:build js || android || ios

package main

import (
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/uiapp"
	"github.com/egoist/mygo"
)

type hostRuntime struct{}

func initHost() (*hostRuntime, uiapp.Options) {
	return &hostRuntime{}, uiapp.Options{
		StorePath:      config.DefaultClientStorePath(),
		DefaultBaseURL: "http://127.0.0.1:9890",
		DesktopHost:    false,
	}
}

func (h *hostRuntime) attachWindow(win *mygo.Window) {}
