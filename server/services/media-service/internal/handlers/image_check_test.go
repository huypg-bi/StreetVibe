package handlers

import (
	"strings"
	"testing"
)

func TestDetectImage(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"png", "\x89PNG\r\n\x1a\n....", ".png"},
		{"jpeg", "\xff\xd8\xff\xe0....", ".jpg"},
		{"gif", "GIF89a....", ".gif"},
		{"webp", "RIFF\x00\x00\x00\x00WEBPVP8 ....", ".webp"},
		{"html giả ảnh", "<html><script>alert(1)</script></html>", ""},
		{"svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", ""},
		{"rỗng", "", ""},
	}
	for _, c := range cases {
		ext, err := detectImage(strings.NewReader(c.content))
		if ext != c.want || (c.want == "") != (err != nil) {
			t.Errorf("%s: ext=%q err=%v", c.name, ext, err)
		}
	}
}
