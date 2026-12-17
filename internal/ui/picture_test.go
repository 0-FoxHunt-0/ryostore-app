package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func encoded(t *testing.T, w, h int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPicturesAreShrunkForCardsAndNeverEnlarged(t *testing.T) {
	for _, tc := range []struct {
		w, h, width int
		want        image.Point
	}{{2560, 1440, smallWidth, image.Pt(1024, 576)}, {2560, 1440, 0, image.Pt(2560, 1440)}, {220, 80, smallWidth, image.Pt(220, 80)}, {2560, 1, smallWidth, image.Pt(1024, 1)}} {
		art, ok := decodePicture(encoded(t, tc.w, tc.h), tc.width)
		if !ok || art.Size() != tc.want {
			t.Errorf("%dx%d at %d became %v", tc.w, tc.h, tc.width, art.Size())
		}
	}
	if _, ok := decodePicture([]byte("not a picture"), 0); ok {
		t.Error("nonsense was taken for a picture")
	}
}

func TestOnlySoManySmallPicturesAreKept(t *testing.T) {
	a := &App{screenshots: map[string]map[int]paint.ImageOp{"whole": {0: {}, 1: {}}}}
	for i := range smallKept + 5 {
		id := fmt.Sprint(i, smallPicture)
		a.screenshots[id] = map[int]paint.ImageOp{0: {}}
		a.keepSmall(id)
	}
	a.keepSmall("whole")
	if len(a.screenshots) != smallKept+1 || a.screenshots["0"+smallPicture] != nil || a.screenshots["whole"] == nil {
		t.Errorf("%d galleries are kept", len(a.screenshots))
	}
}

// A page's whole screenshots go with it. Those of the banner on Discover stay,
// or it would come back empty for a moment.
func TestLeavingAPageDropsItsPictures(t *testing.T) {
	a := treeFixture(t)
	banner, small := desktopArtworkID(wholeEntry(t, a, "arcane")), "x"+smallPicture
	a.screenshots = map[string]map[int]paint.ImageOp{}
	for _, id := range []string{"org.example.App", "desktop:x:abc", banner, small, "ryoku:ryotunes"} {
		a.screenshots[id] = map[int]paint.ImageOp{0: {}, 1: {}}
	}
	a.dropGalleries()
	if len(a.screenshots) != 3 || len(a.screenshots[banner]) != 1 || len(a.screenshots[small]) != 2 || len(a.screenshots["ryoku:ryotunes"]) != 2 {
		t.Errorf("kept %v", a.screenshots)
	}
}

// A window drawn at twice the size still fills its widest cards: 1600 wide in
// three columns.
func TestACardsPictureFillsIt(t *testing.T) {
	size := image.Pt(1066, 600)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	src := image.NewRGBA(image.Rect(0, 0, 2560, 1440))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	art, _ := decodePicture(data.Bytes(), smallWidth)
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(size)}
	fitPicture(gtx, size, art)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(4, 4).RGBA(); r < 0xf000 {
		t.Error("the picture floats in its card")
	}
}

// A fade two pixels wide has to reach every edge at any screen scale.
func TestAFadeCoversItsWholeArea(t *testing.T) {
	size := image.Pt(300, 200)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	for _, scale := range []float32{1, 1.25, 1.333, 1.5, 2} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(size)}
		paint.Fill(&ops, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		featherScrim(gtx, size, color.NRGBA{A: 255}, 0.98, 1, true)
		featherScrim(gtx, size, color.NRGBA{A: 255}, 0.98, 1, false)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		for _, at := range []image.Point{{1, 198}, {290, 198}, {290, 100}, {150, 100}} {
			if r, _, _, _ := img.At(at.X, at.Y).RGBA(); r > 0x0800 {
				t.Errorf("scale %v: %v is not covered", scale, at)
			}
		}
	}
}

func TestTheOldestPicturesLeaveTheDisk(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"old", "middle", "new"} {
		path := filepath.Join(dir, name+".img")
		if err := os.WriteFile(path, make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(i-5) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	trimPictures(dir, 250)
	if _, err := os.Stat(filepath.Join(dir, "old.img")); err == nil {
		t.Error("the oldest is still there")
	}
	for _, name := range []string{"middle", "new"} {
		if _, err := os.Stat(filepath.Join(dir, name+".img")); err != nil {
			t.Errorf("%s is gone", name)
		}
	}
}
