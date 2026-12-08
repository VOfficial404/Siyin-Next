package uiapp

import s "github.com/egoist/mygo/style"

// Curated visual tokens combining MyGo's crisp native feel with Siyin's ink-wash identity.
var (
	stRoot      = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Position(s.Relative))
	stGrow      = s.Grow(1)
	stGrowZero  = s.Of(s.Grow(1), s.MinWidth(0))
	stGrowFill  = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))
	stFullW     = s.Width(s.Fill)
	stFullWH    = s.Of(s.Width(s.Fill), s.Height(s.Fill))

	// Floating translucent rail on desktop
	stRailOuter = s.Of(s.Width(232), s.Height(s.Fill), s.Padding(16, 0, 16, 16), s.Gap(12))
	stRailCard  = s.Of(
		s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Color: s.RGBA(24, 42, 36, 0.06)}),
	)
	stSealBox = s.Of(
		s.Width(38), s.Height(38), s.Radius(10),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent),
	)

	// Top header strip inside main pane
	stTopBar = s.Of(
		s.Width(s.Fill), s.Padding(14, 24), s.Gap(12), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)

	// Workspace surface cards
	stCard = s.Of(
		s.Width(s.Fill), s.Padding(18), s.Gap(12), s.Radius(18),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 24, Color: s.RGBA(24, 42, 36, 0.05)}),
	)
	stQuietCard = s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(8), s.Radius(14),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stCodeBox = s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(4), s.Radius(10),
		s.Background(s.Palette.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	stBannerWrap = s.Of(
		s.Width(s.Fill), s.Height(112), s.Radius(18),
		s.Overflow(s.Clip), s.Position(s.Relative),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(24, 42, 36, 0.07)}),
	)
	stInstallBanner = s.Of(
		s.Width(s.Fill), s.Padding(14, 18), s.Gap(10), s.Radius(16),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5), s.BorderColor(s.Palette.Accent),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(67, 122, 108, 0.12)}),
	)
	stNoticePill = s.Of(
		s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Radius(12), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
	)

	// Persistent bottom audio player dock
	stPlayerDock = s.Of(
		s.Width(s.Fill), s.Padding(10, 22), s.Gap(14), s.Align(s.Center),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: -4, Blur: 18, Color: s.RGBA(24, 42, 36, 0.05)}),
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

	// Navigation items (MyGo native pill feel)
	stNavActive = s.Of(
		s.Width(s.Fill), s.Padding(10, 12), s.Radius(12), s.Align(s.Center), s.Gap(8),
		s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Cursor(s.CursorPointer),
	)
	stNavIdle = s.Of(
		s.Width(s.Fill), s.Padding(10, 12), s.Radius(12), s.Align(s.Center), s.Gap(8),
		s.Background(s.Transparent), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Cursor(s.CursorPointer),
	)

	// Typography hierarchy
	stDisplay = s.Of(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stH1      = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stH2      = s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	stBody    = s.Of(s.FontSize(13), s.TextColor(s.Palette.Text))
	stBold13  = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	stMuted   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmall   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	stAccent  = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
	stSuccess = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Success))
	stWarn    = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Warning))
	stDanger  = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))

	// Spacing helpers
	stRowC   = s.Of(s.Gap(8), s.Align(s.Center))
	stRow12  = s.Of(s.Gap(12), s.Align(s.Center))
	stRowGap = s.Gap(8)
	stColGap = s.Of(s.Width(s.Fill), s.Gap(16))
	stStepNo = s.Of(
		s.Width(24), s.Height(24), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Accent),
	)
)
