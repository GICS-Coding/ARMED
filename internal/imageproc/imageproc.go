// Package imageproc 负责上传图片的解码、EXIF 剥离与缩略图生成。
package imageproc

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	// MaxPixels 限制解码后的总像素数，避免解压缩炸弹。
	MaxPixels = 50_000_000
	// MaxSide 限制单边像素数。
	MaxSide = 12000
	// ThumbMaxWidth / ThumbMaxHeight 是列表缩略图的最大尺寸。
	ThumbMaxWidth  = 640
	ThumbMaxHeight = 480
	// MediumMaxSide 是详情页中图的最大边长。
	MediumMaxSide = 1600
)

// ErrUnsupportedFormat 表示上传的文件不是受支持的 JPEG/PNG。
var ErrUnsupportedFormat = errors.New("仅支持 JPEG 或 PNG 图片")

// Output 是处理后的图片数据。
type Output struct {
	Original []byte
	Thumb    []byte
	Medium   []byte
	Ext      string
	Width    int
	Height   int
}

// Process 解码图片、剥离 EXIF（含方向信息）、生成缩略图与中图。
func Process(data []byte) (*Output, error) {
	if len(data) == 0 {
		return nil, errors.New("图片内容为空")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupportedFormat
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxSide || cfg.Height > MaxSide ||
		int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, fmt.Errorf("图片尺寸过大（%d×%d）", cfg.Width, cfg.Height)
	}
	var encFormat imaging.Format
	switch format {
	case "jpeg":
		encFormat = imaging.JPEG
	case "png":
		encFormat = imaging.PNG
	default:
		return nil, ErrUnsupportedFormat
	}

	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("解码图片失败：%w", err)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New("图片尺寸无效")
	}

	var original bytes.Buffer
	quality := 92
	if err := imaging.Encode(&original, img, encFormat, imaging.JPEGQuality(quality)); err != nil {
		return nil, fmt.Errorf("重新编码原图失败：%w", err)
	}
	thumb, err := encodeJPEG(fit(img, ThumbMaxWidth, ThumbMaxHeight), 85)
	if err != nil {
		return nil, err
	}
	medium, err := encodeJPEG(fit(img, MediumMaxSide, MediumMaxSide), 88)
	if err != nil {
		return nil, err
	}
	ext := ".jpg"
	if encFormat == imaging.PNG {
		ext = ".png"
	}
	return &Output{
		Original: original.Bytes(),
		Thumb:    thumb,
		Medium:   medium,
		Ext:      ext,
		Width:    width,
		Height:   height,
	}, nil
}

func fit(img image.Image, maxW, maxH int) image.Image {
	b := img.Bounds()
	if b.Dx() <= maxW && b.Dy() <= maxH {
		return img
	}
	return imaging.Fit(img, maxW, maxH, imaging.Lanczos)
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(quality)); err != nil {
		return nil, fmt.Errorf("编码缩略图失败：%w", err)
	}
	return buf.Bytes(), nil
}

// Watermark 在图片上平铺半透明水印并输出 JPEG。
func Watermark(data []byte, text string) ([]byte, error) {
	src, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("解码图片失败：%w", err)
	}
	if text == "" {
		text = "ARMED ARCHIVE"
	}
	img := imaging.Clone(src)
	drawTiledText(img, text)
	return encodeJPEG(img, 88)
}

func drawTiledText(dst draw.Image, text string) {
	face := basicfont.Face7x13
	stepX, stepY := 220, 70
	b := dst.Bounds()
	row := 0
	for y := b.Min.Y + 40; y < b.Max.Y; y += stepY {
		offset := 0
		if row%2 == 1 {
			offset = stepX / 2
		}
		for x := b.Min.X + 30 - offset; x < b.Max.X; x += stepX {
			drawText(dst, face, x, y, text)
		}
		row++
	}
}

func drawText(dst draw.Image, face font.Face, x, y int, text string) {
	shadow := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.RGBA{R: 0, G: 0, B: 0, A: 70}),
		Face: face,
		Dot:  fixed.P(x+1, y+1),
	}
	shadow.DrawString(text)
	ink := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.RGBA{R: 255, G: 255, B: 255, A: 90}),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	ink.DrawString(text)
}

// ExportBox 是导出叠加图时使用的方框。
type ExportBox struct {
	X, Y, W, H float64
	Label      string
	Pending    bool
}

// RenderBoxes 在图片上叠加方框并输出 JPEG。
func RenderBoxes(data []byte, boxes []ExportBox) ([]byte, error) {
	src, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("解码图片失败：%w", err)
	}
	img := imaging.Clone(src)
	drawTiledText(img, "ARMED ARCHIVE")
	b := img.Bounds()
	cw, ch := b.Dx(), b.Dy()
	if cw <= 0 || ch <= 0 {
		return nil, errors.New("图片尺寸无效")
	}
	stroke := 3
	if cw < 800 {
		stroke = 2
	}
	for i, box := range boxes {
		x0 := b.Min.X + int(box.X/100*float64(cw))
		y0 := b.Min.Y + int(box.Y/100*float64(ch))
		x1 := x0 + int(box.W/100*float64(cw))
		y1 := y0 + int(box.H/100*float64(ch))
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		col := color.RGBA{R: 218, G: 64, B: 48, A: 255}
		if box.Pending {
			col = color.RGBA{R: 191, G: 138, B: 40, A: 255}
		}
		for i := 0; i < stroke; i++ {
			drawRectOutline(img, image.Rect(x0+i, y0+i, x1-i, y1-i), col)
		}
		label := box.Label
		if label == "" {
			label = fmt.Sprintf("#%d", i+1)
		}
		drawLabel(img, x0, y0, label, col)
	}
	return encodeJPEG(img, 88)
}

func drawRectOutline(dst draw.Image, r image.Rectangle, col color.Color) {
	draw.Draw(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), image.NewUniform(col), image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), image.NewUniform(col), image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), image.NewUniform(col), image.Point{}, draw.Src)
	draw.Draw(dst, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), image.NewUniform(col), image.Point{}, draw.Src)
}

func drawLabel(dst draw.Image, x, y int, text string, col color.Color) {
	face := basicfont.Face7x13
	w := font.MeasureString(face, text).Ceil() + 8
	h := 17
	if y-h >= 0 {
		y -= h
	}
	draw.Draw(dst, image.Rect(x, y, x+w, y+h), image.NewUniform(col), image.Point{}, draw.Src)
	white := image.NewUniform(color.White)
	d := &font.Drawer{Dst: dst, Src: white, Face: face, Dot: fixed.P(x+4, y+13)}
	d.DrawString(text)
}
