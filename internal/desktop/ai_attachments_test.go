package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

// testHome points the app's own folder at a temporary one, so that a test
// writes its pictures where the user's own data is not.
func testHome(t *testing.T) {
	t.Helper()
	old := os.Getenv("HOME")
	if err := os.Setenv("HOME", t.TempDir()); err != nil {
		t.Fatalf("换家目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Setenv("HOME", old) })
}

// A picture the user gave is kept under the app's own folder, and read
// back as the model reads it.
func TestAPictureIsSavedUnderTheAppsFolderAndReadBack(t *testing.T) {
	testHome(t)
	path, err := saveAttachment([]byte{1, 2, 3}, "shot.png")
	if err != nil {
		t.Fatalf("存图片失败: %v", err)
	}
	if filepath.Dir(path) != attachmentDir() {
		t.Fatalf("图片存在 %q，不在应用自己的目录里", path)
	}
	image, err := readAttachment(path)
	if err != nil {
		t.Fatalf("读图片失败: %v", err)
	}
	if image.Mime != "image/png" {
		t.Errorf("图片类型 = %q", image.Mime)
	}
	if len(image.Data) != 3 {
		t.Errorf("图片有 %d 个字节", len(image.Data))
	}
}

// Only pictures are taken from what is dropped on the page: a file of
// another kind is not the model's to read.
func TestOnlyPicturesAreTakenFromWhatIsDropped(t *testing.T) {
	for _, path := range []string{"/tmp/a.png", "/tmp/a.PNG", "/tmp/a.jpg", "/tmp/a.jpeg", "/tmp/a.webp"} {
		if !isImageFile(path) {
			t.Errorf("%q 该被当成图片", path)
		}
	}
	for _, path := range []string{"/tmp/a.txt", "/tmp/a.pdf", "/tmp/a"} {
		if isImageFile(path) {
			t.Errorf("%q 不该被当成图片", path)
		}
	}
}

// A picture with no name is kept as a picture all the same.
func TestAPictureWithoutANameIsStillAPicture(t *testing.T) {
	testHome(t)
	path, err := saveAttachment([]byte{1}, "")
	if err != nil {
		t.Fatalf("存图片失败: %v", err)
	}
	if filepath.Ext(path) != ".png" {
		t.Errorf("图片 %q 的后缀不对", path)
	}
}
