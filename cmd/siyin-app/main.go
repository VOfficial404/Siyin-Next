package main

import (
	"log"

	"github.com/VOfficial404/Siyin-Next/internal/uiapp"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("Siyin-Next")
	go uiapp.PreloadAssets()
	host, opts := initHost()
	opts.SetThemeSource = mygo.Theme.SetSource
	app := uiapp.New(opts)

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "祀音 · Siyin-Next",
			Width:           1280,
			Height:          840,
			MinWidth:        360,
			MinHeight:       620,
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  52,
			BackgroundColor: "light-dark(#F6F6F4, #111214)",
			Content:         ui.View(app.View),
		})
		host.attachWindow(win)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
