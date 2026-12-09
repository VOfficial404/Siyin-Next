package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Deliberate 4px-grid design tokens: quiet neutral chrome, hairline borders,
// single celadon accent, zero box-in-box nesting or glowing shadows.
var (
	stRoot     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Position(s.Relative))
	stGrow     = s.Grow(1)
	stGrowZero = s.Of(s.Grow(1), s.MinWidth(0))
	stGrowFill = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))
	stFullW    = s.Width(s.Fill)
	stFullWH   = s.Of(s.Width(s.Fill), s.Height(s.Fill))

	// Unified full-height desktop sidebar extending seamlessly to y=0 (integrated titlebar)
	stSidebar = s.Of(
		s.Width(220), s.Height(s.Fill), s.Padding(0, 12, 16, 12), s.Gap(4),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
	)
	stLogoBox = s.Of(
		s.Width(24), s.Height(24), s.Radius(6), s.Overflow(s.Clip),
	)
	stBrandPill = s.Of(
		s.Padding(6, 12, 6, 8), s.Gap(8), s.Radius(10), s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)

	// Quiet integrated top header bar (merged with OS window controls via DragWindow)
	stTopBar = s.Of(
		s.Width(s.Fill), s.Height(52), s.Gap(10), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	stIconBtn = s.Of(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)

	// Equal-width segmented track & segments (fixes MyGo ui.Segmented trailing dead space)
	stSegTrack = s.Of(
		s.Width(s.Fill), s.Padding(3), s.Gap(3), s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stSegItemActive = s.Of(
		s.Grow(1), s.MinWidth(0), s.Padding(5, 8), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.Cursor(s.CursorPointer),
	)
	stSegItemIdle = s.Of(
		s.Grow(1), s.MinWidth(0), s.Padding(5, 8), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)

	// Slim single-line top install strip (~40px) that never crowds content
	stInstallStrip = s.Of(
		s.Width(s.Fill), s.Padding(8, 24), s.Gap(12), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	stInstallDrawer = s.Of(
		s.Width(s.Fill), s.Padding(12, 24), s.Gap(10),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)

	// Clean flat panels: depth from surface step + quiet 1px hairline (no glowing shadows)
	stPanel = s.Of(
		s.Width(s.Fill), s.Padding(20), s.Gap(14), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stSettingsPanel = s.Of(
		s.Width(s.Fill), s.Padding(16, 18), s.Gap(10), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stSettingsCol = s.Of(
		s.Width(s.Fill), s.Padding(6, 0, 16, 0), s.Gap(12),
	)
	stUpdatePill = s.Of(
		s.Padding(5, 11), s.Radius(99), s.Gap(6), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)
	stProfileRowActive = s.Of(
		s.Width(s.Fill), s.Padding(9, 12), s.Gap(10), s.Radius(8), s.Align(s.Center),
		s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
		s.Cursor(s.CursorPointer),
	)
	stProfileRowIdle = s.Of(
		s.Width(s.Fill), s.Padding(9, 12), s.Gap(10), s.Radius(8), s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)
	stPanelFlush = s.Of(
		s.Width(s.Fill), s.Radius(12), s.Overflow(s.Clip),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stStatTile = s.Of(
		s.Grow(1), s.MinWidth(0), s.Padding(16, 18), s.Gap(6), s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stCodeBox = s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(4), s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stNoticePill = s.Of(
		s.Width(s.Fill), s.Padding(8, 14), s.Gap(10), s.Radius(8), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
	)

	// Slim bottom player dock (shown only on Studio/Library or during active playback)
	stPlayerDock = s.Of(
		s.Width(s.Fill), s.Height(60), s.Padding(0, 24), s.Gap(16), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)

	// Mobile header & bottom bar
	stMobHeader = s.Of(
		s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	stMobBar = s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Gap(6),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)

	// Quiet native navigation rows (surface step + slim accent bar instead of loud green slab)
	stNavActive = s.Of(
		s.Width(s.Fill), s.Height(36), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Gap(10),
		s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
	)
	stNavIdle = s.Of(
		s.Width(s.Fill), s.Height(36), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Gap(10),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)

	// Quiet target pill switcher (used at top of Bot Wizard)
	stTabPillActive = s.Of(
		s.Padding(7, 14), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
	)
	stTabPillIdle = s.Of(
		s.Padding(7, 14), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	// CJK typography hierarchy (weights 400 / 500 / 600 / 700, zero italic)
	stH1      = s.Of(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stH2      = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	stStatNum = s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stBody    = s.Of(s.FontSize(13), s.TextColor(s.Palette.Text))
	stBold13  = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	stMuted   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmall   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	stAccent  = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
	stSuccess = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Success))
	stWarn    = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning))
	stDanger  = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))

	// Spacing helpers (all multiples of 4px)
	stRowC   = s.Of(s.Gap(8), s.Align(s.Center))
	stRow12  = s.Of(s.Gap(12), s.Align(s.Center))
	stRowGap = s.Gap(8)
	stColGap = s.Of(s.Width(s.Fill), s.Gap(16))
	stKVRow  = s.Of(s.Width(s.Fill), s.Padding(10, 0), s.Gap(12), s.Align(s.Center))
)

// equalSegmented renders an equal-width segmented control filling its container cleanly
// (avoiding the trailing empty gap produced by MyGo's intrinsic-width ui.Segmented).
func equalSegmented(sig *ui.Signal[int], labels ...string) {
	ui.Row().Style(stSegTrack).Children(func() {
		for idx, lbl := range labels {
			i := idx
			label := lbl
			ui.Row().Style(s.Dynamic(func() s.Attr {
				if sig.Get() == i {
					return stSegItemActive
				}
				return stSegItemIdle
			})).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
				sig.Set(i)
			}).Children(func() {
				ui.Text(label).Style(s.Dynamic(func() s.Attr {
					if sig.Get() == i {
						return s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
					}
					return s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
				}))
			})
		}
	})
}
