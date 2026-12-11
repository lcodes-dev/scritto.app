package screens

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func pictureOf(width int, height int, encode func(*bytes.Buffer, image.Image) error) []byte {
	var encoded bytes.Buffer
	if err := encode(&encoded, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		panic(err)
	}
	return encoded.Bytes()
}

func TestLargePicturesAreScaledDownToTheirLongerSide(t *testing.T) {
	asJPEG := func(buffer *bytes.Buffer, picture image.Image) error { return jpeg.Encode(buffer, picture, nil) }
	scaled := scaledDown(emailFile{name: "photo.jpeg", contentType: "image/jpeg", data: pictureOf(3200, 2000, asJPEG)})
	config, _, err := image.DecodeConfig(bytes.NewReader(scaled.data))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 1600 || config.Height != 1000 || scaled.name != "photo.jpg" || scaled.contentType != "image/jpeg" {
		t.Fatalf("got %dx%d %s %s", config.Width, config.Height, scaled.name, scaled.contentType)
	}
}

func TestPNGsStayPNGsAndSmallPicturesStayAsTheyAre(t *testing.T) {
	asPNG := func(buffer *bytes.Buffer, picture image.Image) error { return png.Encode(buffer, picture) }
	large := scaledDown(emailFile{name: "screen.png", contentType: "image/png", data: pictureOf(1000, 2400, asPNG)})
	config, format, _ := image.DecodeConfig(bytes.NewReader(large.data))
	if format != "png" || config.Width != 666 || config.Height != 1600 || large.name != "screen.png" {
		t.Fatalf("got %s %dx%d %s", format, config.Width, config.Height, large.name)
	}
	small := emailFile{name: "icon.png", contentType: "image/png", data: pictureOf(64, 64, asPNG)}
	if !bytes.Equal(scaledDown(small).data, small.data) {
		t.Fatal("a small picture changed")
	}
}

func TestFilePathsAreReadFromAURIList(t *testing.T) {
	paths := filePathsOf("# copied\nfile:///Users/lorenzo/Quote%20Q4.pdf\r\nfile://localhost/tmp/a.png\nhttps://example.com\n")
	if len(paths) != 2 || paths[0] != "/Users/lorenzo/Quote Q4.pdf" || paths[1] != "/tmp/a.png" {
		t.Fatalf("got %q", paths)
	}
}
