package statusimage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"groupguard/internal/store"
	"groupguard/internal/sysinfo"
)

const (
	canvasWidth  = 1000
	canvasHeight = 780
)

// Data 是状态图片需要的全部数据。
type Data struct {
	Now       time.Time
	StartedAt time.Time
	GroupName string
	GroupID   string
	Stats     store.GroupStats
	Info      sysinfo.Info
}

var (
	bgColor     = color.RGBA{0x0b, 0x12, 0x20, 0xff}
	cardColor   = color.RGBA{0x11, 0x1a, 0x2b, 0xff}
	borderColor = color.RGBA{0x1f, 0x2a, 0x3d, 0xff}
	fgColor     = color.RGBA{0xe5, 0xed, 0xf7, 0xff}
	mutedColor  = color.RGBA{0x94, 0xa3, 0xb8, 0xff}
	cyanColor   = color.RGBA{0x22, 0xd3, 0xee, 0xff}
	greenColor  = color.RGBA{0x4a, 0xde, 0x80, 0xff}
	blueColor   = color.RGBA{0x60, 0xa5, 0xfa, 0xff}
	amberColor  = color.RGBA{0xfb, 0xbf, 0x24, 0xff}
	trackColor  = color.RGBA{0x1e, 0x29, 0x3b, 0xff}
)

var (
	latinFontPaths = []string{
		"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
		"/usr/share/fonts/truetype/freefont/FreeMono.ttf",
	}
	cjkFontPaths = []string{
		"/usr/share/fonts/opentype/unifont/unifont.otf",
		"/usr/share/fonts/opentype/unifont/unifont_jp.otf",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
		"/System/Library/Fonts/PingFang.ttc",
		`C:\Windows\Fonts\msyh.ttc`,
	}

	fontOnce sync.Once
	fontRes  *fontResources
)

type fontResources struct {
	latin     *sfnt.Font
	latinCol  *sfnt.Collection
	latinData []byte
	cjk       *sfnt.Font
	cjkCol    *sfnt.Collection
	cjkData   []byte
}

func loadFonts() *fontResources {
	fontOnce.Do(func() {
		res := &fontResources{}
		res.latin, res.latinCol, res.latinData = loadFirst(latinFontPaths, gomono.TTF)
		res.cjk, res.cjkCol, res.cjkData = loadFirst(cjkFontPaths, nil)
		fontRes = res
	})
	return fontRes
}

func loadFirst(paths []string, fallback []byte) (*sfnt.Font, *sfnt.Collection, []byte) {
	parse := func(data []byte) (*sfnt.Font, *sfnt.Collection) {
		col, err := sfnt.ParseCollection(data)
		if err != nil {
			return nil, nil
		}
		f, err := col.Font(0)
		if err != nil {
			return nil, nil
		}
		return f, col
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			continue
		}
		if f, col := parse(data); f != nil {
			return f, col, data
		}
	}
	if len(fallback) > 0 {
		if f, col := parse(fallback); f != nil {
			return f, col, fallback
		}
	}
	return nil, nil, nil
}

type renderer struct {
	img    *image.RGBA
	fonts  *fontResources
	latin  map[float64]font.Face
	cjk    map[float64]font.Face
	closed []font.Face
}

func newRenderer() *renderer {
	r := &renderer{
		img:   image.NewRGBA(image.Rect(0, 0, canvasWidth, canvasHeight)),
		fonts: loadFonts(),
		latin: make(map[float64]font.Face),
		cjk:   make(map[float64]font.Face),
	}
	draw.Draw(r.img, r.img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)
	return r
}

func (r *renderer) face(src *sfnt.Font, cache map[float64]font.Face, size float64) font.Face {
	if src == nil {
		return nil
	}
	if f, ok := cache[size]; ok {
		return f
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	cache[size] = f
	r.closed = append(r.closed, f)
	return f
}

func (r *renderer) latinFace(size float64) font.Face {
	return r.face(r.fonts.latin, r.latin, size)
}

func (r *renderer) cjkFace(size float64) font.Face {
	if f := r.face(r.fonts.cjk, r.cjk, size); f != nil {
		return f
	}
	return r.latinFace(size)
}

func (r *renderer) faceFor(text string, size float64) font.Face {
	if containsNonASCII(text) && r.fonts.cjk != nil {
		return r.cjkFace(size)
	}
	return r.latinFace(size)
}

func (r *renderer) close() {
	for _, f := range r.closed {
		_ = f.Close()
	}
}

func containsNonASCII(s string) bool {
	for _, ru := range s {
		if ru > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func asciiFallback(s string) string {
	var b strings.Builder
	for _, ru := range s {
		if ru <= unicode.MaxASCII {
			b.WriteRune(ru)
		} else {
			b.WriteRune('?')
		}
	}
	return b.String()
}

func (r *renderer) text(x, y, size float64, s string, c color.Color) {
	if s == "" {
		return
	}
	if containsNonASCII(s) && r.fonts.cjk == nil {
		s = asciiFallback(s)
	}
	face := r.faceFor(s, size)
	if face == nil {
		return
	}
	d := font.Drawer{
		Dst:  r.img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(int(x+0.5), int(y+0.5)),
	}
	d.DrawString(s)
}

func (r *renderer) measure(s string, size float64) int {
	if s == "" {
		return 0
	}
	if containsNonASCII(s) && r.fonts.cjk == nil {
		s = asciiFallback(s)
	}
	face := r.faceFor(s, size)
	if face == nil {
		return 0
	}
	return font.MeasureString(face, s).Ceil()
}

func (r *renderer) textRight(xRight, y, size float64, s string, c color.Color) {
	r.text(xRight-float64(r.measure(s, size)), y, size, s, c)
}

func (r *renderer) fit(s string, size float64, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if r.measure(s, size) <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := strings.TrimSpace(string(runes)) + "..."
		if r.measure(candidate, size) <= maxWidth {
			return candidate
		}
	}
	return ""
}

func (r *renderer) fillRect(x, y, w, h int, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	draw.Draw(r.img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

func (r *renderer) strokeRect(x, y, w, h int, c color.Color) {
	r.fillRect(x, y, w, 1, c)
	r.fillRect(x, y+h-1, w, 1, c)
	r.fillRect(x, y, 1, h, c)
	r.fillRect(x+w-1, y, 1, h, c)
}

func (r *renderer) card(x, y, w, h int) {
	r.fillRect(x, y, w, h, cardColor)
	r.strokeRect(x, y, w, h, borderColor)
}

type barSegment struct {
	frac  float64
	color color.Color
}

func (r *renderer) bar(x, y, w, h int, segments []barSegment) {
	r.fillRect(x, y, w, h, trackColor)
	offset := x
	end := x + w
	for _, seg := range segments {
		frac := seg.frac
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		width := int(float64(w) * frac)
		if offset+width > end {
			width = end - offset
		}
		if width > 0 {
			r.fillRect(offset, y, width, h, seg.color)
			offset += width
		}
	}
}

// Render 生成状态卡片的 PNG 图片。
func Render(data Data) ([]byte, error) {
	r := newRenderer()
	defer r.close()

	// 顶部强调线与标题
	r.fillRect(0, 0, canvasWidth, 4, cyanColor)
	r.text(40, 56, 28, "服务器资源监控", fgColor)

	groupName := strings.TrimSpace(data.GroupName)
	if groupName == "" {
		groupName = data.GroupID
	}
	groupName = r.fit(groupName, 16, 360)
	r.textRight(960, 56, 16, groupName, cyanColor)
	r.text(40, 86, 16, "快照 / "+data.Now.Format("2006-01-02 15:04:05"), mutedColor)
	r.textRight(960, 86, 16, "运行 "+humanDuration(data.Now.Sub(data.StartedAt)), mutedColor)
	r.fillRect(40, 104, 920, 1, borderColor)

	cardX, cardW := 40, 920

	// CPU
	cpu := clampPercent(data.Info.CPUPercent)
	r.card(cardX, 120, cardW, 126)
	cpuTitle := "CPU 使用率"
	r.text(60, 158, 20, cpuTitle, mutedColor)
	r.text(60+float64(r.measure(cpuTitle, 20))+18, 158, 15,
		fmt.Sprintf("负载 %.2f / %.2f / %.2f", data.Info.Load1, data.Info.Load5, data.Info.Load15), mutedColor)
	r.textRight(940, 162, 30, fmt.Sprintf("%.1f%%", cpu), cyanColor)
	r.bar(60, 178, 880, 24, []barSegment{{cpu / 100, cyanColor}})
	cpuDetail := fmt.Sprintf("忙碌 %.1f%%   空闲 %.1f%%   核心 %d", cpu, 100-cpu, data.Info.CPUCores)
	if model := strings.TrimSpace(data.Info.CPUModel); model != "" {
		cpuDetail += "   " + model
	}
	r.text(60, 228, 15, r.fit(cpuDetail, 15, 880), mutedColor)

	// 内存
	memTotal, memUsed, memCached, memFree := memoryValues(data.Info)
	r.card(cardX, 262, cardW, 126)
	memTitle := "内存"
	r.text(60, 300, 20, memTitle, mutedColor)
	if memTotal > 0 {
		r.text(60+float64(r.measure(memTitle, 20))+18, 300, 15, "总量 "+humanBytes(memTotal), mutedColor)
	}
	memPercent := percent(memUsed, memTotal)
	memPercentText := "N/A"
	if memTotal > 0 {
		memPercentText = fmt.Sprintf("%.1f%%", memPercent)
	}
	r.textRight(940, 304, 30, memPercentText, greenColor)
	segments := make([]barSegment, 0, 3)
	if memTotal > 0 {
		segments = append(segments,
			barSegment{float64(memUsed) / float64(memTotal), greenColor},
			barSegment{float64(memCached) / float64(memTotal), blueColor},
		)
	}
	r.bar(60, 320, 880, 24, segments)
	memDetail := fmt.Sprintf("已用 %s   缓存 %s   空闲 %s", humanBytes(memUsed), humanBytes(memCached), humanBytes(memFree))
	if data.Info.ProcessRSS > 0 {
		memDetail += "   进程 " + humanBytes(data.Info.ProcessRSS)
	}
	r.text(60, 370, 15, r.fit(memDetail, 15, 880), mutedColor)

	// 磁盘
	diskTotal := data.Info.DiskTotal
	diskUsed := data.Info.DiskUsed
	if diskUsed > diskTotal {
		diskUsed = diskTotal
	}
	diskFree := diskTotal - diskUsed
	r.card(cardX, 404, cardW, 126)
	diskTitle := "磁盘根目录"
	r.text(60, 442, 20, diskTitle, mutedColor)
	if diskTotal > 0 {
		r.text(60+float64(r.measure(diskTitle, 20))+18, 442, 15, "总量 "+humanBytes(diskTotal), mutedColor)
	}
	diskPercent := percent(diskUsed, diskTotal)
	diskPercentText := "N/A"
	if diskTotal > 0 {
		diskPercentText = fmt.Sprintf("%.1f%%", diskPercent)
	}
	r.textRight(940, 446, 30, diskPercentText, amberColor)
	r.bar(60, 462, 880, 24, []barSegment{{diskPercent / 100, amberColor}})
	diskDetail := fmt.Sprintf("已用 %s   空闲 %s", humanBytes(diskUsed), humanBytes(diskFree))
	r.text(60, 512, 15, r.fit(diskDetail, 15, 880), mutedColor)

	// 检测统计
	stats := data.Stats
	r.card(cardX, 546, cardW, 126)
	r.text(60, 584, 20, "检测统计", mutedColor)
	r.textRight(940, 584, 16, fmt.Sprintf("总计 %d", stats.Total), fgColor)
	detectLine := fmt.Sprintf("已撤回 %d   今日 %d   关键词 %d   链接 %d   图片 %d   AI %d   昵称 %d",
		stats.Recalls, stats.Today, stats.Keyword, stats.Link, stats.Image, stats.AI, stats.Nickname)
	r.text(60, 618, 15, r.fit(detectLine, 15, 880), fgColor)
	uptimeLine := fmt.Sprintf("机器人运行 %s   系统运行 %s   进程内存 %s",
		humanDuration(data.Now.Sub(data.StartedAt)), humanDuration(data.Info.Uptime), humanBytes(data.Info.ProcessRSS))
	r.text(60, 650, 15, r.fit(uptimeLine, 15, 880), mutedColor)

	// 底部
	r.fillRect(40, 716, 920, 1, borderColor)
	r.text(40, 748, 14, fmt.Sprintf("负载均值  %.2f   %.2f   %.2f", data.Info.Load1, data.Info.Load5, data.Info.Load15), mutedColor)
	r.textRight(960, 748, 14, "守护者群管", mutedColor)

	var buf bytes.Buffer
	if err := png.Encode(&buf, r.img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func memoryValues(info sysinfo.Info) (total, used, cached, free uint64) {
	total = info.MemTotal
	if total == 0 {
		return 0, 0, 0, 0
	}
	cached = info.MemCached
	free = info.MemFree
	if cached == 0 && free == 0 {
		free = info.MemAvailable
		if free > total {
			free = total
		}
		used = total - free
		return total, used, 0, free
	}
	if cached > total {
		cached = total
	}
	if free > total {
		free = total
	}
	if cached+free > total {
		free = total - cached
	}
	used = total - cached - free
	return total, used, cached, free
}

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func percent(part, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

func humanBytes(n uint64) string {
	const unit = 1024.0
	value := float64(n)
	units := []string{"B", "K", "M", "G", "T", "P"}
	i := 0
	for value >= unit && i < len(units)-1 {
		value /= unit
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f%s", value, units[i])
}

func humanDuration(d time.Duration) string {
	if d <= 0 {
		return "未知"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%d天 %d小时", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时 %d分钟", hours, minutes)
	}
	return fmt.Sprintf("%d分钟", minutes)
}
