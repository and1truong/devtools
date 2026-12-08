//go:build !e2e

package app

import (
	"log"

	"github.com/egoist/mygo"
)

// nativePrompter asks with the system's dialogs and opens with the system.
type nativePrompter struct{}

func newPrompter() prompter { return nativePrompter{} }

func (nativePrompter) confirmLink(parent *mygo.Window, _ string, question mygo.MessageOptions) bool {
	// Without its window the question would stand alone, about a page that is
	// gone.
	if parent.IsDestroyed() {
		return false
	}
	question.Parent = parent
	result, err := mygo.Dialog.Message(question)
	if err != nil {
		log.Printf("cannot ask about a link: %v", err)
		return false
	}
	return result.Button == openButton
}

func (nativePrompter) saveAs(parent *mygo.Window, defaultPath string) (string, bool) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, DefaultPath: defaultPath, CreateDirectories: true})
	if err != nil {
		log.Printf("cannot ask where to save a download: %v", err)
		return "", false
	}
	return path, path != ""
}

func (nativePrompter) openExternal(url string) error { return mygo.Shell.OpenExternal(url) }
