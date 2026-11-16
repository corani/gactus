package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
)

func TestCLIValidation(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, "expected a command"},
		{[]string{"unknown"}, "unknown command"},
		{[]string{"photo.jpg"}, "unknown command"},
		{[]string{"-pretty", "mirage", "photo.jpg"}, "flag provided but not defined"},
		{[]string{"mirage"}, "expected one image"},
		{[]string{"mirage", "a", "b"}, "expected one image"},
		{[]string{"mirage", "-options", "null", "-"}, "JSON object"},
		{[]string{"mirage", "-options", "[]", "-"}, "JSON object"},
		{[]string{"mirage", "-options", "{", "-"}, "JSON object"},
		{[]string{"mirage", "-language", "xx", "-"}, "unsupported language"},
		{[]string{"mirage", "-keywords", "a\x00b", "-"}, "NUL"},
		{[]string{"mirage", "-"}, "decode image"},
		{[]string{"mirage", "/nonexistent/gactus/image.png"}, "open image"},
		{[]string{"mirage", "--", "-nonexistent.png"}, "open image"},
		{[]string{"mirage", "-version"}, "flag provided but not defined"},
		{[]string{"mirage", "-licenses"}, "flag provided but not defined"},
	} {
		var out bytes.Buffer
		err := run(tt.args, strings.NewReader("not an image"), &out, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: got %v; want %q", tt.args, err, tt.want)
		}
		if out.Len() != 0 {
			t.Errorf("errors must leave stdout empty: %q", out.String())
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, tt := range []struct {
		args         []string
		want, absent string
		stdout       bool
	}{
		{[]string{"-help"}, "COMMAND [args]", "-options", false},
		{[]string{"mirage", "-help"}, "gactus mirage [flags] IMAGE", "-version", false},
		{[]string{"mirage", "--help"}, "-options", "-licenses", false},
		{[]string{"-version"}, "Cactus 4.0.0 WASM/wazero", "", true},
		{[]string{"-licenses"}, "Apache License", "", true},
	} {
		var out, diag bytes.Buffer
		if err := run(tt.args, nil, &out, &diag); err != nil {
			t.Fatal(err)
		}
		got, other := diag.String(), out.String()
		if tt.stdout {
			got, other = out.String(), diag.String()
		}
		if !strings.Contains(got, tt.want) || tt.absent != "" && strings.Contains(got, tt.absent) || other != "" {
			t.Errorf("%q: unexpected output stdout=%q stderr=%q", tt.args, out.String(), diag.String())
		}
	}
}

func TestImageFormats(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	for _, format := range []string{"png", "jpeg", "gif"} {
		t.Run(format, func(t *testing.T) {
			var b bytes.Buffer
			var err error
			switch format {
			case "png":
				err = png.Encode(&b, img)
			case "jpeg":
				err = jpeg.Encode(&b, img, nil)
			case "gif":
				err = gif.Encode(&b, img, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			rgb, w, h, err := readImage(&b)
			if err != nil || w != 2 || h != 1 || len(rgb) != 6 {
				t.Fatalf("%d x %d %v", w, h, err)
			}
			if format == "png" && !bytes.Equal(rgb, []byte{255, 0, 0, 255, 255, 255}) {
				t.Fatalf("wrong alpha conversion: %v", rgb)
			}
		})
	}
}

func TestOrientations(t *testing.T) {
	src := []byte{1, 0, 0, 2, 0, 0, 3, 0, 0, 4, 0, 0, 5, 0, 0, 6, 0, 0}
	wants := [][]byte{{1, 2, 3, 4, 5, 6}, {3, 2, 1, 6, 5, 4}, {6, 5, 4, 3, 2, 1}, {4, 5, 6, 1, 2, 3}, {1, 4, 2, 5, 3, 6}, {4, 1, 5, 2, 6, 3}, {6, 3, 5, 2, 4, 1}, {3, 6, 2, 5, 1, 4}}
	for i, want := range wants {
		out, w, h := orientRGB(src, 3, 2, i+1)
		got := []byte{}
		for j := 0; j < len(out); j += 3 {
			got = append(got, out[j])
		}
		if !bytes.Equal(got, want) {
			t.Errorf("orientation %d: %v want %v", i+1, got, want)
		}
		if i < 4 && (w != 3 || h != 2) || i >= 4 && (w != 2 || h != 3) {
			t.Error("dimensions not rotated")
		}
	}
}

func TestEXIF(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := make([]byte, 26)
		copy(data, "II")
		if order == binary.BigEndian {
			copy(data, "MM")
		}
		order.PutUint16(data[2:], 42)
		order.PutUint32(data[4:], 8)
		order.PutUint16(data[8:], 1)
		order.PutUint16(data[10:], 0x112)
		order.PutUint16(data[12:], 3)
		order.PutUint32(data[14:], 1)
		order.PutUint16(data[18:], 6)
		jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0}, data...)
		if got := jpegOrientation(jpeg); got != 6 {
			t.Fatalf("got %d", got)
		}
		for n := 0; n < len(jpeg); n++ {
			_ = jpegOrientation(jpeg[:n])
		}
		order.PutUint32(data[4:], 0xffffffff)
		if got := tiffOrientation(data); got != 1 {
			t.Fatal(got)
		}
	}
}

// Opt in to actual embedded-model inference: GACTUS_INTEGRATION=1 go test ./...
func TestEmbeddedInference(t *testing.T) {
	if os.Getenv("GACTUS_INTEGRATION") != "1" {
		t.Skip("set GACTUS_INTEGRATION=1 to run WASM inference")
	}
	var input bytes.Buffer
	if err := png.Encode(&input, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"mirage", "-options", `{"sections":["objects"]}`, "-"}, &input, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("stdout is not a JSON object: %v", err)
	}
	if _, ok := result["objects"]; !ok {
		t.Fatalf("missing objects in %s", out.Bytes())
	}
}
