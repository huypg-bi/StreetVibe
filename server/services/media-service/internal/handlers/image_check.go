package handlers

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
)

var imageExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

var errNotImage = errors.New("nội dung file không phải ảnh jpg, png, webp hoặc gif")

// detectImage đọc phần đầu file để biết đó có thật là ảnh không; đuôi file do client đặt nên không tin được.
// Trả về đuôi file đúng với nội dung.
func detectImage(r io.Reader) (string, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	if ext, ok := imageExtensions[http.DetectContentType(head[:n])]; ok {
		return ext, nil
	}
	return "", errNotImage
}

func detectUpload(file *multipart.FileHeader) (string, error) {
	opened, err := file.Open()
	if err != nil {
		return "", err
	}
	defer opened.Close()
	return detectImage(opened)
}
