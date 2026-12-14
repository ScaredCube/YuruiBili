package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yuruibili/app"
)

func main() {
	biliApp := app.NewBiliApp()
	biliApp.EnableWindowController()

	mygo.App.WhenReady(func() {
		if biliApp.Cfg.ThemeDark {
			mygo.Theme.SetSource(mygo.ThemeDark)
		} else {
			mygo.Theme.SetSource(mygo.ThemeLight)
		}

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             "YuruiBili — B站视频下载器",
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			TitleBarHeight:    38,
			BackgroundColor:   "#191113",
			Width:             1120,
			Height:            740,
			MinWidth:          860,
			MinHeight:         580,
			Content:           ui.View(biliApp.View),
		})
		biliApp.AttachWindow(win)
		biliApp.StartAsyncInit()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
