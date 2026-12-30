package desktop

// The pictures in a conversation: what the user gave, and what the model
// was shown.
//
// A picture is kept under the app's own folder and the conversation holds
// where it is, so that a conversation opened again still shows it. The
// page shows it as a small picture, not as a file name.

import (
	"os"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// aiImageQuestion is what the assistant is asked when the user sends a
// picture without saying anything: what is in it, and how does that
// stock look now.
const aiImageQuestion = "这张图里有哪只股票？帮我看看它现在怎么样。"

// aiAttachment is one picture the user gave with the message.
type aiAttachment struct {
	// Path is where the picture was saved.
	Path string
	// Name is the name the picture came with.
	Name string
	// Source is the picture itself, to show it as a thumbnail.
	Source ui.ImageSource
}

// newAIAttachment saves a picture and keeps it for the page to show.
func newAIAttachment(data []byte, name string) (aiAttachment, error) {
	path, err := saveAttachment(data, name)
	if err != nil {
		return aiAttachment{}, err
	}
	source, err := ui.DecodeImage(data)
	if err != nil {
		return aiAttachment{}, err
	}
	return aiAttachment{Path: path, Name: name, Source: source}, nil
}

// attachmentPaths are the paths of the pictures the user gave.
func attachmentPaths(list []aiAttachment) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.Path)
	}
	return out
}

// aiImageThumb shows one picture small: the size of a thumbnail in the
// composer, or of a picture in the conversation.
func aiImageThumb(path string, size float32) {
	data, err := os.ReadFile(path)
	if err != nil {
		ui.Text("图片读不出来").Style(shellMutedText)
		return
	}
	source, err := ui.DecodeImage(data)
	if err != nil {
		ui.Text("图片读不出来").Style(shellMutedText)
		return
	}
	ui.Image(func() ui.ImageSource { return source }).Style(style.Of(
		style.Width(size),
		style.Height(size),
		style.Radius(shell.Radius8),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
	))
}
