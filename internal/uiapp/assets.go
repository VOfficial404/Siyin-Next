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

// PreloadAssets kicks off concurrent decoding of embedded UI bitmaps so
// first-frame rendering in View() has zero image-decoding latency.
func PreloadAssets() {
	loadAssets()
}

func loadAssets() {
	assetsOnce.Do(func() {
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			bmpLogo, _ = ui.DecodeBitmap(logoBytes)
		}()
		go func() {
			defer wg.Done()
			bmpBanner, _ = ui.DecodeBitmap(bannerBytes)
		}()
		go func() {
			defer wg.Done()
			bmpCharacter, _ = ui.DecodeBitmap(characterBytes)
		}()
		wg.Wait()
	})
}
