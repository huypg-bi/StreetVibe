// Package imagegrid ghép tối đa 5 ảnh sản phẩm thành một ảnh lưới để chỉ tốn số token của một ảnh.
package imagegrid

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

const (
	cellSize   = 640
	singleSize = 1024
	maxPixels  = 40_000_000 // chặn ảnh nén cực lớn làm cạn bộ nhớ
	border     = 6
)

// DecodeError cho biết ảnh thứ mấy (từ 1) không đọc được.
type DecodeError struct{ Index int }

func (e DecodeError) Error() string {
	return fmt.Sprintf("không đọc được ảnh số %d", e.Index)
}

type Grid struct {
	JPEG    []byte
	Columns int
	Rows    int
}

func decode(data []byte) (image.Image, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxPixels {
		return nil, fmt.Errorf("kích thước ảnh không hợp lệ")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func layout(count int) (columns, rows int) {
	switch count {
	case 1:
		return 1, 1
	case 2:
		return 2, 1
	case 3, 4:
		return 2, 2
	default:
		return 3, 2
	}
}

// fit đặt ảnh vào giữa khung, giữ tỷ lệ, không phóng to ảnh nhỏ quá 2 lần.
func fit(target draw.Image, area image.Rectangle, source image.Image) {
	bounds := source.Bounds()
	scale := min(float64(area.Dx())/float64(bounds.Dx()), float64(area.Dy())/float64(bounds.Dy()), 2)
	width, height := max(1, int(float64(bounds.Dx())*scale)), max(1, int(float64(bounds.Dy())*scale))
	x := area.Min.X + (area.Dx()-width)/2
	y := area.Min.Y + (area.Dy()-height)/2
	xdraw.CatmullRom.Scale(target, image.Rect(x, y, x+width, y+height), source, bounds, xdraw.Over, nil)
}

// label vẽ số thứ tự ô ở góc trên trái để AI chỉ ra đúng ảnh vi phạm.
func label(target draw.Image, at image.Point, number int) {
	small := image.NewRGBA(image.Rect(0, 0, 13, 15))
	draw.Draw(small, small.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	drawer := font.Drawer{Dst: small, Src: image.NewUniform(color.White), Face: basicfont.Face7x13, Dot: fixed.P(3, 12)}
	drawer.DrawString(fmt.Sprint(number))
	xdraw.NearestNeighbor.Scale(target, image.Rect(at.X, at.Y, at.X+39, at.Y+45), small, small.Bounds(), xdraw.Src, nil)
}

// Compose ghép ảnh theo thứ tự trái sang phải, trên xuống dưới trên nền trắng.
func Compose(images [][]byte) (Grid, error) {
	if len(images) == 0 || len(images) > 5 {
		return Grid{}, fmt.Errorf("cần từ 1 đến 5 ảnh, nhận %d", len(images))
	}
	decoded := make([]image.Image, len(images))
	for i, data := range images {
		img, err := decode(data)
		if err != nil {
			return Grid{}, DecodeError{Index: i + 1}
		}
		decoded[i] = img
	}

	columns, rows := layout(len(decoded))
	size := cellSize
	if len(decoded) == 1 {
		size = singleSize
	}
	canvas := image.NewRGBA(image.Rect(0, 0, columns*size, rows*size))
	// Đường kẻ xám là nền, mỗi ô là một khung trắng bên trong
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.Gray{Y: 120}), image.Point{}, draw.Src)
	for i := range columns * rows {
		x, y := (i%columns)*size, (i/columns)*size
		cell := image.Rect(x+border/2, y+border/2, x+size-border/2, y+size-border/2)
		draw.Draw(canvas, cell, image.NewUniform(color.White), image.Point{}, draw.Src)
		if i < len(decoded) {
			fit(canvas, cell, decoded[i])
			if len(decoded) > 1 {
				label(canvas, cell.Min, i+1)
			}
		}
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, canvas, &jpeg.Options{Quality: 85}); err != nil {
		return Grid{}, err
	}
	return Grid{JPEG: out.Bytes(), Columns: columns, Rows: rows}, nil
}
