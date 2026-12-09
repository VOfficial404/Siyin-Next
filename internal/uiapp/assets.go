package uiapp

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed embed/logo.png
var logoBytes []byte

//go:embed embed/banner.jpg
var bannerBytes []byte

//go:embed embed/character.jpg
var characterBytes []byte

var (
	assetsOnce   sync.Once
	bmpLogo      *ui.Bitmap
	bmpBanner    *ui.Bitmap
	bmpCharacter *ui.Bitmap
)

func loadAssets() {
	assetsOnce.Do(func() {
		bmpLogo, _ = ui.DecodeBitmap(logoBytes)
		bmpBanner, _ = ui.DecodeBitmap(bannerBytes)
		bmpCharacter, _ = ui.DecodeBitmap(characterBytes)
	})
}
