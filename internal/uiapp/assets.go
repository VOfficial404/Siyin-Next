package uiapp

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed embed/banner.jpg
var bannerBytes []byte

//go:embed embed/character.jpg
var characterBytes []byte

//go:embed embed/ink-landscape.png
var inkLandscapeBytes []byte

var (
	assetsOnce     sync.Once
	bmpBanner      *ui.Bitmap
	bmpCharacter   *ui.Bitmap
	bmpInkBackdrop *ui.Bitmap
)

func loadAssets() {
	assetsOnce.Do(func() {
		bmpBanner, _ = ui.DecodeBitmap(bannerBytes)
		bmpCharacter, _ = ui.DecodeBitmap(characterBytes)
		bmpInkBackdrop, _ = ui.DecodeBitmap(inkLandscapeBytes)
	})
}
