package rules

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	// 带协议或以 www. 开头的链接。遇到中文/日文或中文标点即视为链接结束。
	urlRe = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>"'“”‘’()（）\[\]【】{}，。！？；：、\p{Han}\p{Hiragana}\p{Katakana}]+`)

	// 不带协议的裸域名，覆盖常见顶级域，避免把 1.2.3 这类版本号误判为链接。
	domainRe = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:com|net|org|cn|io|me|tv|cc|top|xyz|site|club|vip|info|live|shop|app|dev|co|us|uk|jp|kr|hk|tw|ai|link|pro|fun|online|work|biz|art|icu|cyou|ltd|store|tech|space|website|press|host|wang|xin|ren)\b(?:/[^\s<>"'“”‘’()（）\[\]【】{}，。！？；：、\p{Han}\p{Hiragana}\p{Katakana}]*)?`)

	zeroWidth = strings.NewReplacer(
		"\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "",
	)

	dotWordRe = regexp.MustCompile(`(?i)([a-z0-9])dot([a-z0-9])`)

	// “abc c o m”这类把顶级域字母拆开的写法，要求字母之间确实有空白。
	spacedTLDRe = regexp.MustCompile(`(?i)\b([a-z0-9][a-z0-9-]{1,61})\s+((?:c\s+o\s+m|n\s+e\s+t|o\s+r\s+g|c\s+n|v\s+i\s+p|t\s+o\s+p|x\s+y\s+z|c\s+c|i\s+o|m\s+e))\b`)
)

const urlTrailing = ".,!?;:，。！？；：、…)]}）》」』\"'"

// DetectLinks extracts candidate URLs from plain text.
func DetectLinks(text string) []string {
	text = zeroWidth.Replace(text)
	found := make([]string, 0, 2)
	seen := make(map[string]struct{}, 2)
	add := func(links []string) {
		for _, link := range links {
			if link == "" {
				continue
			}
			if _, ok := seen[link]; ok {
				continue
			}
			seen[link] = struct{}{}
			found = append(found, link)
		}
	}

	add(detectLinkStrings(text))
	if normalized := normalizeLinkText(text); normalized != text {
		add(detectLinkStrings(normalized))
	}
	return found
}

func detectLinkStrings(text string) []string {
	found := make([]string, 0, 2)

	for _, m := range spacedTLDRe.FindAllStringSubmatch(text, -1) {
		tld := strings.Join(strings.Fields(m[2]), "")
		if link := trimURL(m[1] + "." + tld); link != "" {
			found = append(found, link)
		}
	}

	urlSpans := urlRe.FindAllStringIndex(text, -1)
	for _, span := range urlSpans {
		if link := trimURL(text[span[0]:span[1]]); link != "" {
			found = append(found, link)
		}
	}

	// 把已识别的 URL 区域抹掉，避免裸域名规则重复命中同一个链接。
	if len(urlSpans) > 0 {
		masked := []byte(text)
		for _, span := range urlSpans {
			for i := span[0]; i < span[1] && i < len(masked); i++ {
				masked[i] = ' '
			}
		}
		maskedText := string(masked)
		for _, m := range domainRe.FindAllString(maskedText, -1) {
			if link := trimURL(m); link != "" {
				found = append(found, link)
			}
		}
	} else {
		for _, m := range domainRe.FindAllString(text, -1) {
			if link := trimURL(m); link != "" {
				found = append(found, link)
			}
		}
	}

	return found
}

// normalizeLinkText removes the separators used to disguise URLs, so that
// "abc . c o m", "abc点com" and "h t t p s : / / x . com" can still be parsed.
func normalizeLinkText(text string) string {
	var compact strings.Builder
	compact.Grow(len(text))
	for _, r := range text {
		if r >= '\uFF01' && r <= '\uFF5E' {
			r -= 0xFEE0
		}
		if r == '\u3000' || unicode.IsSpace(r) || isInvisible(r) || isBracket(r) {
			continue
		}
		compact.WriteRune(r)
	}

	s := compact.String()
	for i := 0; i < 3; i++ {
		next := dotWordRe.ReplaceAllString(s, "$1.$2")
		if next == s {
			break
		}
		s = next
	}

	runes := []rune(s)
	for i := 1; i < len(runes)-1; i++ {
		if isDotLike(runes[i]) && isASCIIAlnum(runes[i-1]) && isASCIIAlnum(runes[i+1]) {
			runes[i] = '.'
		}
	}

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range runes {
		if r == 0 {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || isLinkPunct(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isBracket(r rune) bool {
	switch r {
	case '(', ')', '[', ']', '{', '}', '（', '）', '【', '】', '〈', '〉', '《', '》',
		'「', '」', '『', '』', '<', '>', '“', '”', '‘', '’', '"', '\'':
		return true
	}
	return false
}

func isDotLike(r rune) bool {
	switch r {
	case '.', '。', '·', '•', '●', '○', '◦', '・', '･', '｡', '点', '點':
		return true
	}
	return false
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isLinkPunct(r rune) bool {
	switch r {
	case '.', '/', ':', '?', '=', '&', '#', '%', '@', '-', '_', '~', '+':
		return true
	}
	return false
}

// FindBlockedLinks returns links whose host is not covered by the whitelist.
func FindBlockedLinks(text string, whitelist []string) []string {
	links := DetectLinks(text)
	if len(links) == 0 {
		return nil
	}
	allowed := normalizeWhitelist(whitelist)
	blocked := make([]string, 0, len(links))
	for _, link := range links {
		host := linkHost(link)
		if host == "" {
			continue
		}
		if hostAllowed(host, allowed) {
			continue
		}
		blocked = append(blocked, link)
	}
	return blocked
}

func trimURL(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, urlTrailing)
	return s
}

func linkHost(link string) string {
	raw := link
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func normalizeWhitelist(domains []string) []string {
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "http://")
		d = strings.TrimPrefix(d, "https://")
		if i := strings.IndexAny(d, "/?#"); i >= 0 {
			d = d[:i]
		}
		d = strings.TrimPrefix(d, "*.")
		if d == "" {
			continue
		}
		out = append(out, d)
	}
	return out
}

func hostAllowed(host string, whitelist []string) bool {
	for _, d := range whitelist {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}
