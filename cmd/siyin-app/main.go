package main

import (
	"log"

	"github.com/Arutoria2024/Siyin-Next/internal/uiapp"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("Siyin-Next")
	host, opts := initHost()
	opts.SetThemeSource = mygo.Theme.SetSource
	app := uiapp.New(opts)

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "祀音 · Siyin-Next",
			Width:           1180,
			Height:          820,
			MinWidth:        360,
			MinHeight:       600,
			BackgroundColor: "light-dark(#F4F3EC, #131817)",
			Content:         ui.View(app.View),
		})
		host.attachWindow(win)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
