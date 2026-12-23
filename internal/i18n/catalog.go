package i18n

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

//go:embed catalogs/*.json.gz
var catalogFS embed.FS

var catalogCache sync.Map // map[string]map[string]string

func loadCatalog(lang string) map[string]string {
	norm := normalizeLang(lang)
	if norm == "" {
		norm = LangEn
	}
	if cached, ok := catalogCache.Load(norm); ok {
		return cached.(map[string]string)
	}
	path := "catalogs/" + norm + ".json.gz"
	gzBytes, err := catalogFS.ReadFile(path)
	if err != nil {
		empty := map[string]string{}
		catalogCache.Store(norm, empty)
		return empty
	}
	gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		empty := map[string]string{}
		catalogCache.Store(norm, empty)
		return empty
	}
	raw, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil {
		empty := map[string]string{}
		catalogCache.Store(norm, empty)
		return empty
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		m = map[string]string{}
	}
	actual, _ := catalogCache.LoadOrStore(norm, m)
	return actual.(map[string]string)
}

// Cat returns the localized catalog string for key in the active gateway/CLI language.
// Falls back to English, then Simplified Chinese, then key itself.
func Cat(key string) string {
	return CatFor(GetLang(), key)
}

// CatFor returns the localized catalog string for key in the specified language.
// Empty lang uses GetLang(); unsupported non-empty lang falls back to English.
func CatFor(lang, key string) string {
	resolved := ResolveLang(lang)
	if v, ok := loadCatalog(resolved)[key]; ok && v != "" {
		return v
	}
	if resolved != LangEn {
		if v, ok := loadCatalog(LangEn)[key]; ok && v != "" {
			return v
		}
	}
	if resolved != LangZh {
		if v, ok := loadCatalog(LangZh)[key]; ok && v != "" {
			return v
		}
	}
	return key
}

// CatVars looks up key in the active language and replaces named {placeholder} tokens
// in a single pass (safe against values containing braces).
func CatVars(key string, vars map[string]any) string {
	return CatVarsFor(GetLang(), key, vars)
}

// CatVarsFor looks up key in lang and replaces named {placeholder} tokens in a single pass.
func CatVarsFor(lang, key string, vars map[string]any) string {
	return Interpolate(CatFor(lang, key), vars)
}

// CatKV looks up key in the active language and replaces named {placeholder} tokens
// supplied as alternating key, value pairs: CatKV("cli.port", "port", 8080).
func CatKV(key string, kv ...any) string {
	return CatKVFor(GetLang(), key, kv...)
}

// CatKVFor looks up key in lang and replaces named {placeholder} tokens supplied as
// alternating key, value pairs.
func CatKVFor(lang, key string, kv ...any) string {
	if len(kv) == 0 {
		return CatFor(lang, key)
	}
	vars := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			vars[k] = kv[i+1]
		}
	}
	return Interpolate(CatFor(lang, key), vars)
}

// Catf formats a catalog entry using fmt.Sprintf (only for single-argument or legacy templates).
// Prefer CatKV / CatVars with named {placeholders} for all multi-argument strings.
func Catf(key string, args ...any) string {
	return fmt.Sprintf(Cat(key), args...)
}

// CatfFor formats a catalog entry for an explicit language using fmt.Sprintf.
func CatfFor(lang, key string, args ...any) string {
	return fmt.Sprintf(CatFor(lang, key), args...)
}

// PluralCategory returns the CLDR cardinal plural category ("zero", "one", "two", "few", "many", "other")
// for integer count n in lang.
func PluralCategory(lang string, n int) string {
	if n < 0 {
		n = -n
	}
	switch ResolveLang(lang) {
	case LangZh, LangZhHant, LangJa, LangKo, LangVi, LangTh, LangId, LangMs, LangTr:
		return "other"
	case LangFr:
		if n == 0 || n == 1 {
			return "one"
		}
		return "other"
	case LangEn, LangDe, LangEs, LangIt, LangPtBR:
		if n == 1 {
			return "one"
		}
		return "other"
	case LangRu, LangUk:
		return PluralUk(n, "one", "few", "many")
	case LangPl:
		return PluralPl(n, "one", "few", "many")
	case LangHe:
		return PluralHe(n, "one", "two", "other")
	case LangAr:
		return PluralAr(n, "zero", "one", "two", "few", "many", "other")
	default:
		if n == 1 {
			return "one"
		}
		return "other"
	}
}

// CatPlural selects the CLDR plural catalog key "<baseKey>.<category>" (falling back to
// "<baseKey>.other", then "<baseKey>") for count in the active language and interpolates
// "{count}" plus any additional key-value pairs.
func CatPlural(baseKey string, count int, kv ...any) string {
	return CatPluralFor(GetLang(), baseKey, count, kv...)
}

// CatPluralFor selects the CLDR plural catalog key for count in lang and interpolates
// "{count}" plus any additional key-value pairs.
func CatPluralFor(lang, baseKey string, count int, kv ...any) string {
	resolved := ResolveLang(lang)
	cat := PluralCategory(resolved, count)
	m := loadCatalog(resolved)

	var tmpl string
	if v, ok := m[baseKey+"."+cat]; ok && v != "" {
		tmpl = v
	} else if v, ok := m[baseKey+".other"]; ok && v != "" {
		tmpl = v
	} else if v, ok := m[baseKey]; ok && v != "" {
		tmpl = v
	} else {
		// Fallback to English catalog
		enCat := PluralCategory(LangEn, count)
		enMap := loadCatalog(LangEn)
		if v, ok := enMap[baseKey+"."+enCat]; ok && v != "" {
			tmpl = v
		} else if v, ok := enMap[baseKey+".other"]; ok && v != "" {
			tmpl = v
		} else if v, ok := enMap[baseKey]; ok && v != "" {
			tmpl = v
		} else {
			tmpl = baseKey
		}
	}

	vars := make(map[string]any, len(kv)/2+1)
	vars["count"] = count
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			vars[k] = kv[i+1]
		}
	}
	return Interpolate(tmpl, vars)
}

// Interpolate performs a single-pass named "{key}" replacement on tmpl.
// Literal braces can be escaped as "{{" and "}}". Unknown "{key}" tokens are preserved verbatim.
func Interpolate(tmpl string, vars map[string]any) string {
	if len(vars) == 0 || !strings.ContainsRune(tmpl, '{') {
		return tmpl
	}
	var b strings.Builder
	b.Grow(len(tmpl) + 16)
	for i := 0; i < len(tmpl); {
		if tmpl[i] == '{' {
			if i+1 < len(tmpl) && tmpl[i+1] == '{' {
				b.WriteByte('{')
				i += 2
				continue
			}
			end := strings.IndexByte(tmpl[i+1:], '}')
			if end > 0 {
				name := tmpl[i+1 : i+1+end]
				if val, ok := vars[name]; ok {
					b.WriteString(fmt.Sprint(val))
					i = i + 2 + end
					continue
				}
			}
		} else if tmpl[i] == '}' && i+1 < len(tmpl) && tmpl[i+1] == '}' {
			b.WriteByte('}')
			i += 2
			continue
		}
		b.WriteByte(tmpl[i])
		i++
	}
	return b.String()
}
