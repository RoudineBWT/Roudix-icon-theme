package template

import "github.com/duxlabs-dev/dux-icons/internal/color"

const (
	FinishStrength     = color.FinishStrength
	RingWidth          = color.RingWidth
	HighlightWidth     = color.HighlightWidth
	HighlightShade     = color.HighlightShade
	HighlightFade      = color.HighlightFade
	HighlightLightTile = color.HighlightLightTile

	ShadowScale  = 0.9
	ShadowLift   = 2.0
	ShadowLayers = 6
	ShadowSpread = 0.01

	ReachMargin  = 2.0
	InsetDefault = 28.0

	SmallFill      = 0.8
	SmallMargin    = 1.0
	SmallGlyphSize = 0.72

	BareTemplate = color.BareTemplate

	GlassSheenBase = color.GlassSheenBase
	GlassSheenFade = color.GlassSheenFade

	ColorFill       = color.ColorFill
	ColorRim        = color.ColorRim
	FolderMarkScale = 2.65
)

var (
	GradientTones   = color.GradientTones
	HighlightTop    = color.HighlightTop
	HighlightCap    = color.HighlightCap
	ShadowDrop      = [2]float64{1.5, 3.0}
	ShadowAlpha     = [2]float64{0.3, 0.55}
	ReachScaleRange = [2]float64{1.0, 2.0}
	GlassRim        = color.GlassRim
	GlassRimCap     = color.GlassRimCap
	FolderMarkFrom  = [2]float64{12.0, 13.75}
	FolderMarkTo    = [2]float64{32.0, 39.0}

	// InsetRadii maps each shipped tile shape name to the largest centered circle radius inside it.
	InsetRadii = map[string]float64{
		"circle":   31.0,
		"clover":   25.6,
		"cookie":   28.8,
		"hexagon":  28.3,
		"rounded":  32.0,
		"square":   32.0,
		"squircle": 32.0,
	}
)

const (
	FolderBack = "M8.5 8H22.6C26 8 27.1 13.5 31 13.5H55.5A4.5 4.5 0 0 1 60 18V49.5A5.5 5.5 0 0 1 54.5 55H9.5" +
		"A5.5 5.5 0 0 1 4 49.5V12.5A4.5 4.5 0 0 1 8.5 8Z"
	FolderFront    = "M8 21.5H56A4 4 0 0 1 60 25.5V50.5A5.5 5.5 0 0 1 54.5 56H9.5A5.5 5.5 0 0 1 4 50.5V25.5A4 4 0 0 1 8 21.5Z"
	FolderOpenBack = "M8.5 8H22.2C25.5 8 26.6 13.2 30.3 13.2H52.5A4.5 4.5 0 0 1 57 17.7V50.5A5.5 5.5 0 0 1 51.5 56H9.5" +
		"A5.5 5.5 0 0 1 4 50.5V12.5A4.5 4.5 0 0 1 8.5 8Z"
	FolderOpenFront = "M12.2 28.5H57.8C60.5 28.5 62 30.8 61.2 33.4L55.8 51.4C55 54.1 52.5 56 49.7 56H9.5C6.3 56 3.9 53.3 4.5 50.2" +
		"L8.5 32C9 29.9 10.5 28.5 12.2 28.5Z"
)

const (
	folderBackLayer  = `<path d="{back}" fill="url(#back)" stroke="{back_rim}" stroke-width="4" stroke-linejoin="round" mask="url(#m-back)"/>`
	folderFrontLayer = `<path d="{front}" fill="url(#front)" stroke="url(#rim)" stroke-width="5.6" stroke-linejoin="round" mask="url(#m-front)"/>`
)

func folderShineLayer(x0, y, x1 string) string {
	return `<path d="M` + x0 + ` ` + y + `H` + x1 + `" fill="none" stroke="{shine}" stroke-width="1.3" stroke-linecap="round" opacity="0.58" mask="url(#m-front)"/>`
}

// GradientStop defines a stop within a folder or color-icon linear gradient.
type GradientStop struct {
	Offset     float64
	Role       string
	HasOpacity bool
	Opacity    float64
}

// GradientDef describes a linearGradient in userSpaceOnUse coordinates.
type GradientDef struct {
	ID     string
	X1, Y1 float64
	X2, Y2 float64
	Stops  []GradientStop
}

// FolderDef describes the paths, gradients, and layer templates of a color-style folder.
type FolderDef struct {
	Back      string
	Front     string
	Gradients []GradientDef
	Layers    []string
}

var folderShadowStops = []GradientStop{
	{Offset: 0, Role: "shadow", HasOpacity: true, Opacity: 0.0},
	{Offset: 1, Role: "shadow", HasOpacity: true, Opacity: 0.34},
}

// Folders defines the layered "closed" and "open" folder color-style geometry.
var Folders = map[string]FolderDef{
	"closed": {
		Back:  FolderBack,
		Front: FolderFront,
		Gradients: []GradientDef{
			{ID: "back", X1: 32, Y1: 8, X2: 32, Y2: 55, Stops: []GradientStop{{Offset: 0, Role: "back_top"}, {Offset: 1, Role: "back_bottom"}}},
			{ID: "paper", X1: 32, Y1: 16.8, X2: 32, Y2: 22.5, Stops: []GradientStop{{Offset: 0, Role: "paper_top"}, {Offset: 1, Role: "paper_bottom"}}},
			{ID: "shadow", X1: 32, Y1: 19.3, X2: 32, Y2: 21.8, Stops: folderShadowStops},
			{ID: "front", X1: 10, Y1: 21.5, X2: 54, Y2: 56, Stops: []GradientStop{{Offset: 0, Role: "front_top"}, {Offset: 1, Role: "front_bottom"}}},
			{ID: "rim", X1: 32, Y1: 21.5, X2: 32, Y2: 56, Stops: []GradientStop{{Offset: 0, Role: "rim_top"}, {Offset: 0.18, Role: "rim_mid"}, {Offset: 1, Role: "rim_bottom"}}},
		},
		Layers: []string{
			folderBackLayer,
			`<path d="M11 16.8H53A2.5 2.5 0 0 1 55.5 19.3V30H8.5V19.3A2.5 2.5 0 0 1 11 16.8Z" fill="url(#paper)"/>`,
			`<rect x="8.5" y="19.3" width="47" height="2.6" fill="url(#shadow)"/>`,
			folderFrontLayer,
			folderShineLayer("9.5", "22.6", "54.5"),
		},
	},
	"open": {
		Back:  FolderOpenBack,
		Front: FolderOpenFront,
		Gradients: []GradientDef{
			{ID: "back", X1: 30, Y1: 8, X2: 30, Y2: 56, Stops: []GradientStop{{Offset: 0, Role: "back_top"}, {Offset: 1, Role: "back_bottom"}}},
			{ID: "cavity", X1: 30, Y1: 15.8, X2: 30, Y2: 52, Stops: []GradientStop{{Offset: 0, Role: "cavity_top"}, {Offset: 1, Role: "cavity_bottom"}}},
			{ID: "paper2", X1: 30, Y1: 16.2, X2: 30, Y2: 33, Stops: []GradientStop{{Offset: 0, Role: "paper2_top"}, {Offset: 1, Role: "paper2_bottom"}}},
			{ID: "paper", X1: 32, Y1: 20.4, X2: 32, Y2: 34, Stops: []GradientStop{{Offset: 0, Role: "paper_top"}, {Offset: 1, Role: "paper_bottom"}}},
			{ID: "shadow", X1: 32, Y1: 25.5, X2: 32, Y2: 29, Stops: folderShadowStops},
			{ID: "front", X1: 14, Y1: 28.5, X2: 54, Y2: 56, Stops: []GradientStop{{Offset: 0, Role: "front_top"}, {Offset: 1, Role: "front_bottom"}}},
			{ID: "rim", X1: 32, Y1: 28.5, X2: 32, Y2: 56, Stops: []GradientStop{{Offset: 0, Role: "rim_top"}, {Offset: 0.22, Role: "rim_mid"}, {Offset: 1, Role: "rim_bottom"}}},
		},
		Layers: []string{
			folderBackLayer,
			`<path d="M10 15.8H51A3 3 0 0 1 54 18.8V52H7V18.8A3 3 0 0 1 10 15.8Z" fill="url(#cavity)"/>`,
			`<path d="M12 16.2H47.5A2.5 2.5 0 0 1 50 18.7V35H9.5V18.7A2.5 2.5 0 0 1 12 16.2Z" fill="url(#paper2)"/>`,
			`<path d="M14.5 20.4H50.5A2.5 2.5 0 0 1 53 22.9V38H12V22.9A2.5 2.5 0 0 1 14.5 20.4Z" fill="url(#paper)"/>`,
			`<rect x="12" y="25.5" width="41" height="3.8" fill="url(#shadow)"/>`,
			folderFrontLayer,
			folderShineLayer("12.8", "29.6", "57.4"),
		},
	},
}

// ElementRole identifies how a leading element of a color-style icon is painted.
type ElementRole string

const (
	RoleBody  ElementRole = "body"
	RoleBack  ElementRole = "back"
	RoleFold  ElementRole = "fold"
	RoleSolid ElementRole = "solid"
	RoleDrop  ElementRole = "drop"
)

// ColorRule controls color-style rendering for matching own icons.
type ColorRule struct {
	Folder string
	Split  bool
	Frame  []ElementRole
	Box    *[4]float64
}

// ColorRuleEntry pairs glob patterns on "context/name" with a ColorRule.
type ColorRuleEntry struct {
	Patterns []string
	Rule     ColorRule
}

// ColorRules lists color-style rules in priority order (first matching glob wins).
var ColorRules = []ColorRuleEntry{
	{Patterns: []string{"status/folder-open"}, Rule: ColorRule{Folder: "open"}},
	{Patterns: []string{"places/folder", "places/folder-*", "places/user-home", "places/user-desktop"}, Rule: ColorRule{Folder: "closed"}},
	{Patterns: []string{"places/user-trash"}, Rule: ColorRule{Split: true, Frame: []ElementRole{RoleSolid, RoleSolid, RoleBody, RoleDrop}, Box: &[4]float64{4.0, 3.0, 20.0, 21.0}}},
	{Patterns: []string{"status/user-trash-full"}, Rule: ColorRule{Split: true, Frame: []ElementRole{RoleSolid, RoleSolid, RoleBody}, Box: &[4]float64{4.0, 3.0, 20.0, 21.0}}},
	{Patterns: []string{"places/network-workgroup"}, Rule: ColorRule{Split: true, Frame: []ElementRole{RoleBody, RoleBody, RoleBody, RoleSolid, RoleSolid}, Box: &[4]float64{3.0, 3.0, 21.0, 21.0}}},
	{Patterns: []string{"places/start-here"}, Rule: ColorRule{Frame: []ElementRole{RoleSolid}, Box: &[4]float64{3.0, 3.0, 21.0, 21.0}}},
	{Patterns: []string{"places/user-bookmarks"}, Rule: ColorRule{Frame: []ElementRole{RoleBack, RoleBody}, Box: &[4]float64{3.0, 3.0, 21.0, 21.25}}},
	{Patterns: []string{"mimetypes/*"}, Rule: ColorRule{Frame: []ElementRole{RoleBody, RoleFold}, Box: &[4]float64{4.5, 2.0, 19.5, 22.0}}},
	{Patterns: []string{"*"}, Rule: ColorRule{Frame: []ElementRole{RoleBody}, Box: &[4]float64{3.0, 3.0, 21.0, 21.0}}},
}
