package browser

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand"
	"sort"
)

// ──────────────────── Chrome Multi-Version Support ────────────────────

type chromeVersion struct {
	Version string
	SecUA   string
}

// genChromeVersion dynamically generates Chrome version info
func genChromeVersion() chromeVersion {
	versions := []string{
		"120", "121", "122", "123", "124", "125", "126", "127", "128", "129",
		"130", "131", "132", "133", "134", "135", "136", "137", "138", "139",
		"140", "141", "142", "143", "144",
	}
	v := versions[rand.Intn(len(versions))]

	greaseBrands := []string{"Not_A Brand", "Not(A:Brand", "Not-A.Brand", "Not)A;Brand", "Not/A)Brand", "Not A;Brand", "Not?A_Brand"}
	greaseBrand := greaseBrands[rand.Intn(len(greaseBrands))]
	greaseVer := fmt.Sprintf("%d", 8+rand.Intn(92)) // 8~99

	secUA := fmt.Sprintf(`"%s";v="%s", "Chromium";v="%s", "Google Chrome";v="%s"`, greaseBrand, greaseVer, v, v)
	return chromeVersion{
		Version: v + ".0.0.0",
		SecUA:   secUA,
	}
}

// ──────────────────── lsUbid Prefix Pool ────────────────────

var lsubidPrefixes = []string{"X10", "X19", "X42", "X55", "X73", "X81", "X96"}

// ──────────────────── WebGL Extensions ────────────────────

var webglExtCore = []string{
	"ANGLE_instanced_arrays", "EXT_blend_minmax", "EXT_color_buffer_half_float",
	"EXT_float_blend", "EXT_frag_depth", "EXT_shader_texture_lod",
	"EXT_texture_filter_anisotropic", "EXT_sRGB", "KHR_parallel_shader_compile",
	"OES_element_index_uint", "OES_fbo_render_mipmap", "OES_standard_derivatives",
	"OES_texture_float", "OES_texture_float_linear", "OES_texture_half_float",
	"OES_texture_half_float_linear", "OES_vertex_array_object",
	"WEBGL_color_buffer_float", "WEBGL_compressed_texture_s3tc",
	"WEBGL_compressed_texture_s3tc_srgb", "WEBGL_debug_renderer_info",
	"WEBGL_debug_shaders", "WEBGL_depth_texture", "WEBGL_draw_buffers",
	"WEBGL_lose_context", "WEBGL_multi_draw",
}

var webglExtOptional = []string{
	"EXT_disjoint_timer_query", "EXT_texture_compression_bptc",
	"EXT_texture_compression_rgtc", "WEBGL_compressed_texture_astc",
	"WEBGL_compressed_texture_etc", "OES_draw_buffers_indexed",
	"EXT_color_buffer_float",
}

// ──────────────────── Plugins (Chrome Built-in) ────────────────────

var pluginsPool = []map[string]string{
	{"name": "PDF Viewer", "filename": "internal-pdf-viewer", "description": "Portable Document Format"},
	{"name": "Chrome PDF Viewer", "filename": "internal-pdf-viewer", "description": "Portable Document Format"},
	{"name": "Chromium PDF Viewer", "filename": "internal-pdf-viewer", "description": "Portable Document Format"},
	{"name": "Microsoft Edge PDF Viewer", "filename": "internal-pdf-viewer", "description": "Portable Document Format"},
	{"name": "WebKit built-in PDF", "filename": "internal-pdf-viewer", "description": "Portable Document Format"},
}

// ──────────────────── Data Structures ────────────────────

// ScreenInfo screen information
type ScreenInfo struct {
	Width, Height, AvailWidth, AvailHeight, ColorDepth int
}

// BrowserIdentity browser identity
type BrowserIdentity struct {
	ChromeVer           string
	UA                  string
	SecUA               string
	GPUVendor           string
	GPUModel            string
	WebGLExts           []string
	CanvasHash          int32
	HistogramBase       [256]int
	MathTan             string
	MathSin             string
	MathCos             string
	Plugins             []map[string]string
	Screen              ScreenInfo
	DeviceMemory        int
	HardwareConcurrency int
	Platform            string
	LsubidPrefixSignin  string
	LsubidPrefixProfile string
	WebpackHash         string
}

// ──────────────────── Algorithm: GPU Config Generation ────────────────────
// Pattern: Vendor = "Google Inc. ({chip vendor})"
//          Model  = "ANGLE ({chip vendor}, {chip model} Direct3D11 vs_5_0 ps_5_0, D3D11)"

func genGPU() (vendor, model string) {
	type gpuFamily struct {
		chipVendor string
		prefix     string
		models     []string
	}

	families := []gpuFamily{
		{
			chipVendor: "Intel",
			prefix:     "Intel(R) ",
			models: []string{
				"UHD Graphics 630", "UHD Graphics 730", "UHD Graphics 770",
				"HD Graphics 530", "HD Graphics 620", "HD Graphics 630",
				"Iris(R) Xe Graphics", "Iris(R) Xe Graphics (0x000046A6)",
				"Iris(R) Plus Graphics", "UHD Graphics", "HD Graphics 520",
				"UHD Graphics 620", "Iris(R) Plus Graphics 655", "Iris(R) Plus Graphics 640",
				"HD Graphics 4600", "HD Graphics 5500",
			},
		},
		{
			chipVendor: "NVIDIA",
			prefix:     "NVIDIA ",
			models: []string{
				"GeForce GTX 960", "GeForce GTX 970", "GeForce GTX 980 Ti",
				"GeForce GTX 1050 Ti", "GeForce GTX 1060 6GB", "GeForce GTX 1070",
				"GeForce GTX 1080", "GeForce GTX 1080 Ti", "GeForce GTX 1650",
				"GeForce GTX 1660 Super", "GeForce RTX 2060", "GeForce RTX 2070",
				"GeForce RTX 2080", "GeForce RTX 3050 Laptop GPU", "GeForce RTX 3060",
				"GeForce RTX 3060 Ti", "GeForce RTX 3070", "GeForce RTX 3080",
				"GeForce RTX 4060", "GeForce RTX 4070", "GeForce RTX 4080", "GeForce RTX 4090",
			},
		},
		{
			chipVendor: "AMD",
			prefix:     "AMD ",
			models: []string{
				"Radeon RX 580", "Radeon RX 5600 XT", "Radeon RX 5700 XT",
				"Radeon RX 6600 XT", "Radeon RX 6700 XT", "Radeon RX 6800 XT",
				"Radeon RX 7600", "Radeon RX 7800 XT", "Radeon RX 7900 XTX",
				"Radeon Vega 8 Graphics", "Radeon(TM) Graphics", "Radeon RX Vega 11 Graphics",
				"Radeon RX 5500 XT", "Radeon R9 390", "Radeon RX 480",
			},
		},
	}

	f := families[rand.Intn(len(families))]
	m := f.models[rand.Intn(len(f.models))]

	vendor = fmt.Sprintf("Google Inc. (%s)", f.chipVendor)
	model = fmt.Sprintf("ANGLE (%s, %s%s Direct3D11 vs_5_0 ps_5_0, D3D11)", f.chipVendor, f.prefix, m)
	return
}

// ──────────────────── Algorithm: Screen Resolution Generation ────────────────────
// Pattern: AvailHeight = Height - taskbar(32~48), AvailWidth = Width, ColorDepth = 24

func genScreen() ScreenInfo {
	type resolution struct {
		w, h int
	}

	// Common resolutions grouped by aspect ratio
	r16x9 := []resolution{
		{1366, 768}, {1536, 864}, {1600, 900},
		{1920, 1080}, {2560, 1440}, {3840, 2160},
	}
	r16x10 := []resolution{
		{1440, 900}, {1680, 1050}, {1920, 1200}, {2560, 1600},
	}
	r21x9 := []resolution{
		{2560, 1080}, {3440, 1440},
	}
	rOther := []resolution{
		{1280, 720}, {1360, 768}, {2880, 1800},
	}

	// Weighted by market share: 16:9 is most common
	pools := [][]resolution{r16x9, r16x9, r16x9, r16x10, r21x9, rOther}
	pool := pools[rand.Intn(len(pools))]
	res := pool[rand.Intn(len(pool))]

	// Taskbar height 32~48 pixels
	taskbar := 32 + rand.Intn(17) // 32-48
	// Round to multiple of 8 (common on Windows)
	taskbar = (taskbar / 8) * 8
	if taskbar < 32 {
		taskbar = 32
	}

	colorDepths := []int{24, 24, 24, 24, 30} // 24 is common, 30 is HDR

	return ScreenInfo{
		Width:       res.w,
		Height:      res.h,
		AvailWidth:  res.w,
		AvailHeight: res.h - taskbar,
		ColorDepth:  colorDepths[rand.Intn(len(colorDepths))],
	}
}

// ──────────────────── Algorithm: Math Precision Generation ────────────────────
// Pattern: Math.tan/sin/cos(-1e300) differs only in last 1-2 digits across hardware
// tan baseline: "-1.4214488238747245"  last digits 3~7
// sin baseline: "0.8178819121159085"   last digits 3~7
// cos has two families:
//   Family A: "-0.5753861119575491"   last digits 89~93
//   Family B: "-0.5765775004286854"   last digits 53~55

func genMath() (tan, sin, cos string) {
	tanEnd := 3 + rand.Intn(100) // amplified truncation randomness
	sinEnd := 3 + rand.Intn(100)
	tan = fmt.Sprintf("-1.42144882387472%03d", tanEnd)
	sin = fmt.Sprintf("0.81788191211590%03d", sinEnd)

	// cos has two families, Family A is more common (~70%)
	if rand.Intn(10) < 7 {
		cosEnd := 89 + rand.Intn(15) // wider range
		cos = fmt.Sprintf("-0.5753861119575%03d", cosEnd)
	} else {
		cosEnd := 53 + rand.Intn(10)
		cos = fmt.Sprintf("-0.5765775004286%03d", cosEnd)
	}
	return
}

// ──────────────────── Algorithm: Canvas Histogram Simulation ────────────────────
// Analysis of collect_histogram.html rendering logic (150×60 canvas, 36000 RGBA samples):
//
// 1. Large transparent background → bins[0] very large (R=0,G=0,B=0,A=0 → each transparent pixel contributes 4 zeros)
// 2. Draw area alpha=255 → bins[255] very large
// 3. #f60 = RGB(255,102,0) rectangle → bins[102] spike (~500-700)
// 4. multiply/difference blend mode + circle → produces spike near ~153 (~400-700)
// 5. Text anti-aliasing + gradient + curves → middle bins scattered across 4-120

func generateCanvasData() (int32, [256]int) {
	var bins [256]int
	const totalSamples = 36000 // 150×60×4(RGBA)

	// ── Main peaks: transparent background + Alpha channel ──
	bins[0] = 5000 + rand.Intn(10001)   // 5000~15000
	bins[255] = 6000 + rand.Intn(10001) // 6000~16000

	// ── Secondary spikes: from specific color values ──
	// #f60 rectangle G channel = 102
	spike1Pos := 100 + rand.Intn(6) // 100~105, around 102
	bins[spike1Pos] = 500 + rand.Intn(200)

	// Value from multiply blend, around 153
	spike2Pos := 150 + rand.Intn(8) // 150~157, around 153
	bins[spike2Pos] = 400 + rand.Intn(300)

	// ── Calculate assigned sample count ──
	assigned := bins[0] + bins[255] + bins[spike1Pos] + bins[spike2Pos]
	remaining := totalSamples - assigned

	// ── Feature color region (medium values, from drawing operations) ──
	// These are value ranges commonly produced by circle/gradient/text rendering
	featureBins := []struct {
		lo, hi   int // bin range
		avgCount int // average count per bin
	}{
		{1, 30, 30},    // Dark region (dark anti-aliasing)
		{31, 70, 20},   // Medium-dark region (curves/gradients)
		{71, 99, 25},   // Middle region (blended colors)
		{106, 149, 15}, // Medium-high region (text/gradient transitions)
		{158, 200, 18}, // Highlight region (circle coloring)
		{201, 254, 25}, // Bright region (near white)
	}

	for _, fb := range featureBins {
		for i := fb.lo; i <= fb.hi; i++ {
			if remaining <= 0 {
				break
			}
			// Normal distribution style: more at center, less at edges
			center := (fb.lo + fb.hi) / 2
			dist := abs(i - center)
			maxDist := (fb.hi - fb.lo) / 2
			if maxDist == 0 {
				maxDist = 1
			}
			// Decay factor
			scale := float64(maxDist-dist) / float64(maxDist)
			if scale < 0.2 {
				scale = 0.2
			}
			base := int(float64(fb.avgCount) * scale)
			v := max(2, base+rand.Intn(max(1, base/2+1))-base/4)
			if v > remaining {
				v = remaining
			}
			bins[i] = v
			remaining -= v
		}
	}

	// ── Fill unassigned bins with small noise ──
	for i := 1; i < 255; i++ {
		if bins[i] == 0 && remaining > 0 {
			v := 2 + rand.Intn(8) // 2-9 small noise
			if v > remaining {
				v = remaining
			}
			bins[i] = v
			remaining -= v
		}
	}

	// ── Remainder goes to bins[0] (adjusting largest bin doesn't affect distribution shape) ──
	if remaining > 0 {
		bins[0] += remaining
	} else if remaining < 0 {
		// If exceeded, deduct from bins[0]
		bins[0] += remaining // remaining is negative
		if bins[0] < 10000 {
			bins[0] = 10000
		}
	}

	// ── Calculate hash: SHA256(bins LE byte sequence) truncate first 4 bytes → int32 ──
	raw := make([]byte, 256*4)
	for i, v := range bins {
		binary.LittleEndian.PutUint32(raw[i*4:], uint32(v))
	}
	digest := sha256.Sum256(raw)
	hash := int32(binary.LittleEndian.Uint32(digest[:4]))
	return hash, bins
}

// abs integer absolute value
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ──────────────────── Core: Random Identity Generation ────────────────────

// RandomIdentity creates a random browser identity
func RandomIdentity() *BrowserIdentity {
	// Chrome version
	cv := genChromeVersion()

	// GPU
	gpuVendor, gpuModel := genGPU()

	// Screen
	screen := genScreen()

	// Hardware parameters
	memories := []int{2, 4, 6, 8, 12, 16, 24, 32, 64}
	deviceMemory := memories[rand.Intn(len(memories))]

	concurrencies := []int{2, 4, 6, 8, 10, 12, 14, 16, 20, 24, 32}
	hardwareConcurrency := concurrencies[rand.Intn(len(concurrencies))]

	platform := "Win32"

	// Math precision
	mathTan, mathSin, mathCos := genMath()

	// Canvas data
	canvasHash, histogram := generateCanvasData()

	// WebGL extensions
	exts := make([]string, len(webglExtCore))
	copy(exts, webglExtCore)
	nOpt := rand.Intn(5)
	if nOpt > 0 && nOpt <= len(webglExtOptional) {
		perm := rand.Perm(len(webglExtOptional))
		for i := 0; i < nOpt; i++ {
			exts = append(exts, webglExtOptional[perm[i]])
		}
	}
	sort.Strings(exts)

	// Plugins (Chrome built-in PDF plugins, randomly shuffled)
	plugins := make([]map[string]string, len(pluginsPool))
	copy(plugins, pluginsPool)
	rand.Shuffle(len(plugins), func(i, j int) { plugins[i], plugins[j] = plugins[j], plugins[i] })

	ua := fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s Safari/537.36", cv.Version)

	return &BrowserIdentity{
		ChromeVer:           cv.Version,
		UA:                  ua,
		SecUA:               cv.SecUA,
		GPUVendor:           gpuVendor,
		GPUModel:            gpuModel,
		WebGLExts:           exts,
		CanvasHash:          canvasHash,
		HistogramBase:       histogram,
		MathTan:             mathTan,
		MathSin:             mathSin,
		MathCos:             mathCos,
		Plugins:             plugins,
		Screen:              screen,
		DeviceMemory:        deviceMemory,
		HardwareConcurrency: hardwareConcurrency,
		Platform:            platform,
		LsubidPrefixSignin:  lsubidPrefixes[rand.Intn(len(lsubidPrefixes))],
		LsubidPrefixProfile: lsubidPrefixes[rand.Intn(len(lsubidPrefixes))],
		WebpackHash:         fmt.Sprintf("%x", rand.Int63())[:10],
	}
}
