// Command ccviewer is the CC Viewer desktop app.
package main

import (
	"log"

	"github.com/egoist/mygo"
)

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "CC Viewer",
			Width:     1200,
			Height:    800,
			MinWidth:  480,
			MinHeight: 360,
			URL:       "/",
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
