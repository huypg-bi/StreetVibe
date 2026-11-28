package imagegrid

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func solid(width, height int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, c)
		}
	}
	var out bytes.Buffer
	png.Encode(&out, img)
	return out.Bytes()
}

func TestCompose(t *testing.T) {
	red := solid(300, 500, color.RGBA{R: 255, A: 255})
	for count, want := range map[int]image.Point{1: {1024, 1024}, 2: {1280, 640}, 3: {1280, 1280}, 4: {1280, 1280}, 5: {1920, 1280}} {
		images := make([][]byte, count)
		for i := range images {
			images[i] = red
		}
		grid, err := Compose(images)
		if err != nil {
			t.Fatal(err)
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(grid.JPEG))
		if err != nil || format != "jpeg" || config.Width != want.X || config.Height != want.Y {
			t.Errorf("%d ảnh: %s %dx%d %v, muốn %v", count, format, config.Width, config.Height, err, want)
		}
	}

	var decodeError DecodeError
	if _, err := Compose([][]byte{red, []byte("không phải ảnh")}); !errors.As(err, &decodeError) || decodeError.Index != 2 {
		t.Errorf("phải báo ảnh số 2 lỗi: %v", err)
	}
	if _, err := Compose(nil); err == nil {
		t.Error("không có ảnh phải lỗi")
	}
	if _, err := Compose(make([][]byte, 6)); err == nil {
		t.Error("quá 5 ảnh phải lỗi")
	}
}
