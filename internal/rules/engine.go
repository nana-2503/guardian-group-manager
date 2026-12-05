package rules

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"groupguard/internal/store"
)

type compiledRule struct {
	rule store.Rule
	re   *regexp.Regexp
}

type Engine struct {
	mu    sync.RWMutex
	rules []compiledRule
}

func New() *Engine {
	return &Engine{}
}

// Reload compiles and swaps in the rule set. Invalid regex is reported so the
// web layer can reject bad input before it reaches the engine.
func (e *Engine) Reload(rules []store.Rule) error {
	compiled := make([]compiledRule, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		cr := compiledRule{rule: r}
		switch r.MatchType {
		case "regex":
			re, err := regexp.Compile(regexExpr(r.Pattern, r.CaseSensitive))
			if err != nil {
				return fmt.Errorf("规则 #%d 正则无效: %w", r.ID, err)
			}
			cr.re = re
		case "contains", "exact", "":
		default:
			return fmt.Errorf("规则 #%d 的匹配方式不支持: %s", r.ID, r.MatchType)
		}
		compiled = append(compiled, cr)
	}
	e.mu.Lock()
	e.rules = compiled
	e.mu.Unlock()
	return nil
}

func ValidatePattern(matchType, pattern string, caseSensitive bool) error {
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("匹配内容不能为空")
	}
	switch matchType {
	case "regex":
		if _, err := regexp.Compile(regexExpr(pattern, caseSensitive)); err != nil {
			return fmt.Errorf("正则表达式无效: %w", err)
		}
	case "contains", "exact":
	default:
		return fmt.Errorf("不支持的匹配方式: %s", matchType)
	}
	return nil
}

func regexExpr(pattern string, caseSensitive bool) string {
	if caseSensitive {
		return pattern
	}
	return "(?i)" + pattern
}

func (e *Engine) Match(text string) (store.Rule, bool) {
	return e.MatchFiltered(text, nil)
}

// MatchFiltered 返回第一条满足 keep 的规则；keep 为 nil 时等同于 Match。
// 用于对指定高风险规则做优先匹配，不受其他规则先后顺序影响。
func (e *Engine) MatchFiltered(text string, keep func(store.Rule) bool) (store.Rule, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if rule, ok := e.matchLocked(text, keep); ok {
		return rule, true
	}
	compact := compactText(text)
	if compact == "" || compact == text {
		return store.Rule{}, false
	}
	return e.matchLocked(compact, keep)
}

func (e *Engine) matchLocked(text string, keep func(store.Rule) bool) (store.Rule, bool) {
	for _, cr := range e.rules {
		if !cr.matches(text) {
			continue
		}
		if keep != nil && !keep(cr.rule) {
			continue
		}
		return cr.rule, true
	}
	return store.Rule{}, false
}

func isInvisible(r rune) bool {
	switch r {
	case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
		return true
	}
	return unicode.Is(unicode.Cf, r)
}

// compactText strips the separators commonly used to dodge keyword matching:
// whitespace, zero-width characters, punctuation, symbols and full-width forms.
func compactText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '\uFF01' && r <= '\uFF5E' {
			r -= 0xFEE0
		}
		if r == '\u3000' || unicode.IsSpace(r) || isInvisible(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (e *Engine) Count() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.rules)
}

func (cr *compiledRule) matches(text string) bool {
	switch cr.rule.MatchType {
	case "regex":
		return cr.re.MatchString(text)
	case "exact":
		if cr.rule.CaseSensitive {
			return strings.TrimSpace(text) == cr.rule.Pattern
		}
		return strings.EqualFold(strings.TrimSpace(text), cr.rule.Pattern)
	default: // contains
		if cr.rule.CaseSensitive {
			return strings.Contains(text, cr.rule.Pattern)
		}
		return strings.Contains(strings.ToLower(text), strings.ToLower(cr.rule.Pattern))
	}
}
