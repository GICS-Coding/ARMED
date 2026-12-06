package imageproc

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func samplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码测试图片失败：%v", err)
	}
	return buf.Bytes()
}

func TestProcessResizesAndStripsMetadata(t *testing.T) {
	data := samplePNG(t, 1920, 1080)
	out, err := Process(data)
	if err != nil {
		t.Fatalf("Process 返回错误：%v", err)
	}
	if out.Width != 1920 || out.Height != 1080 {
		t.Errorf("尺寸 = %d×%d，期望 1920×1080", out.Width, out.Height)
	}
	if out.Ext != ".png" {
		t.Errorf("扩展名 = %q，期望 .png", out.Ext)
	}
	thumb, _, err := image.Decode(bytes.NewReader(out.Thumb))
	if err != nil {
		t.Fatalf("缩略图无法解码：%v", err)
	}
	if b := thumb.Bounds(); b.Dx() > ThumbMaxWidth || b.Dy() > ThumbMaxHeight {
		t.Errorf("缩略图尺寸超限：%d×%d", b.Dx(), b.Dy())
	}
	medium, _, err := image.Decode(bytes.NewReader(out.Medium))
	if err != nil {
		t.Fatalf("中图无法解码：%v", err)
	}
	if b := medium.Bounds(); b.Dx() > MediumMaxSide || b.Dy() > MediumMaxSide {
		t.Errorf("中图尺寸超限：%d×%d", b.Dx(), b.Dy())
	}
}

func TestProcessJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("编码 JPEG 失败：%v", err)
	}
	out, err := Process(buf.Bytes())
	if err != nil {
		t.Fatalf("Process JPEG 返回错误：%v", err)
	}
	if out.Ext != ".jpg" {
		t.Errorf("扩展名 = %q，期望 .jpg", out.Ext)
	}
	if out.Width != 800 || out.Height != 600 {
		t.Errorf("尺寸 = %d×%d，期望 800×600", out.Width, out.Height)
	}
}

func TestProcessRejectsUnknownFormat(t *testing.T) {
	if _, err := Process([]byte("not an image")); err == nil {
		t.Fatal("非法内容应返回错误")
	}
}

func TestWatermarkAndRenderBoxes(t *testing.T) {
	data := samplePNG(t, 640, 480)
	wm, err := Watermark(data, "ARMED TEST")
	if err != nil {
		t.Fatalf("Watermark 返回错误：%v", err)
	}
	if _, _, err := image.Decode(bytes.NewReader(wm)); err != nil {
		t.Fatalf("水印图无法解码：%v", err)
	}
	boxed, err := RenderBoxes(data, []ExportBox{{X: 10, Y: 10, W: 20, H: 30, Label: "HELMET", Pending: true}})
	if err != nil {
		t.Fatalf("RenderBoxes 返回错误：%v", err)
	}
	if _, _, err := image.Decode(bytes.NewReader(boxed)); err != nil {
		t.Fatalf("方框图无法解码：%v", err)
	}
}
