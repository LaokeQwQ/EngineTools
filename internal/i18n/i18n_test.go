package i18n

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// extractPrintfVerbs extracts ordered Go fmt format verbs (e.g. "%s", "%d") from
// a translation string, ignoring escaped literal "%%".
func extractPrintfVerbs(s string) []string {
	var verbs []string
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 >= len(s) {
			verbs = append(verbs, "%")
			break
		}
		if s[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		// Skip optional flags, width, precision, and argument index.
		for j < len(s) {
			c := s[j]
			if (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '#' || c == ' ' || c == '.' || c == '[' || c == ']' || c == '*' {
				j++
				continue
			}
			break
		}
		if j < len(s) {
			verbs = append(verbs, s[i:j+1])
			i = j
		} else {
			verbs = append(verbs, s[i:])
			break
		}
	}
	return verbs
}

func TestAllLocalesCompleteAndConsistent(t *testing.T) {
	locales := AvailableLangs()
	if len(locales) != 4 {
		t.Fatalf("expected 4 locales, got %d: %v", len(locales), locales)
	}

	msgType := reflect.TypeOf(Messages{})
	seenJSON := make(map[string]string, msgType.NumField())

	// Collect reflect.Value per locale.
	localeVals := make(map[Lang]reflect.Value, len(locales))
	for _, lang := range locales {
		m, ok := translations[lang]
		if !ok {
			t.Fatalf("missing translation table for locale %q", lang)
		}
		localeVals[lang] = reflect.ValueOf(m)
	}

	for i := 0; i < msgType.NumField(); i++ {
		field := msgType.Field(i)
		if field.Type.Kind() != reflect.String {
			t.Errorf("field %s has unexpected kind %s (expected string)", field.Name, field.Type.Kind())
			continue
		}

		jsonTag := strings.Split(field.Tag.Get("json"), ",")[0]
		if jsonTag == "" || jsonTag == "-" {
			t.Errorf("field %s is missing a valid json tag", field.Name)
		} else if prev, dup := seenJSON[jsonTag]; dup {
			t.Errorf("duplicate json tag %q on fields %s and %s", jsonTag, prev, field.Name)
		} else {
			seenJSON[jsonTag] = field.Name
		}

		var baselineLang Lang
		var baselineVerbs []string
		for _, lang := range locales {
			val := localeVals[lang].Field(i).String()
			if strings.TrimSpace(val) == "" {
				t.Errorf("locale %q has empty translation for field %s (json:%q)", lang, field.Name, jsonTag)
				continue
			}

			verbs := extractPrintfVerbs(val)
			if baselineLang == "" {
				baselineLang = lang
				baselineVerbs = verbs
				continue
			}
			if !reflect.DeepEqual(verbs, baselineVerbs) {
				t.Errorf("format verb mismatch for field %s: %s has %v (%q), %s has %v (%q)",
					field.Name, baselineLang, baselineVerbs, localeVals[baselineLang].Field(i).String(),
					lang, verbs, val)
			}
		}
	}
}

func TestUSBUnlockDescriptionNotMSICopy(t *testing.T) {
	for _, lang := range AvailableLangs() {
		m := Get(lang)
		if m.USBUnlockDescription == m.MSICleanupDescription {
			t.Errorf("locale %q USBUnlockDescription duplicates MSICleanupDescription", lang)
		}
		lower := strings.ToLower(m.USBUnlockDescription)
		if strings.Contains(lower, "uninstall") || strings.Contains(lower, "安装/卸载") || strings.Contains(lower, "アンインストール") || strings.Contains(lower, "설치/제거") {
			t.Errorf("locale %q USBUnlockDescription still contains stale installer text: %q", lang, m.USBUnlockDescription)
		}
	}
}

func TestPrimaryLangToLangMask10Bit(t *testing.T) {
	tests := []struct {
		name   string
		langID uint16
		want   Lang
		ok     bool
	}{
		{"zh-CN", 0x0804, ZH, true},
		{"zh-TW", 0x0404, ZH, true},
		{"ja-JP", 0x0411, JA, true},
		{"ko-KR", 0x0412, KO, true},
		{"en-US", 0x0409, "", false},
		// 0x0104 has low byte 0x04 but 10-bit PRIMARYLANGID 0x104 != 0x04;
		// verifies & 0x3FF instead of broken & 0xFF.
		{"high-primary-bits-not-zh", 0x0104, "", false},
		{"high-primary-bits-not-ja", 0x0211, "", false},
		{"high-primary-bits-not-ko", 0x0312, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := primaryLangToLang(tc.langID)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("primaryLangToLang(0x%04x) = (%q, %v), want (%q, %v)", tc.langID, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParseLangAndFallbacks(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Lang
		ok   bool
	}{
		{"zh", ZH, true},
		{" ZH ", ZH, true},
		{"en", EN, true},
		{"ja", JA, true},
		{"ko", KO, true},
		{"", "", false},
		{"fr", "", false},
		{"zh-CN", "", false},
	} {
		got, ok := ParseLang(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseLang(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	if Get(Lang("unknown")).AppTitle != Get(EN).AppTitle {
		t.Errorf("Get(unknown) did not fall back to EN")
	}
	for _, lang := range AvailableLangs() {
		if strings.TrimSpace(LangDisplayName(lang)) == "" {
			t.Errorf("empty LangDisplayName for %q", lang)
		}
	}
}

func TestDetectLangFromEnv(t *testing.T) {
	prev := detectSystemLangFunc
	detectSystemLangFunc = func() (Lang, bool) { return "", false }
	t.Cleanup(func() { detectSystemLangFunc = prev })

	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("LANGUAGE", "")
	if got := DetectLang(); got != JA {
		t.Errorf("DetectLang() with LANG=ja_JP.UTF-8 = %q, want %q", got, JA)
	}

	t.Setenv("LANG", "ko_KR.UTF-8")
	if got := DetectLang(); got != KO {
		t.Errorf("DetectLang() with LANG=ko_KR.UTF-8 = %q, want %q", got, KO)
	}

	t.Setenv("LANG", "zh_CN.UTF-8")
	if got := DetectLang(); got != ZH {
		t.Errorf("DetectLang() with LANG=zh_CN.UTF-8 = %q, want %q", got, ZH)
	}
}

func TestMessagesSyncedWithModelsTS(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "frontend", "wailsjs", "go", "models.ts"))
	if err != nil {
		t.Fatalf("failed to read models.ts: %v", err)
	}
	content := string(data)

	nsIdx := strings.Index(content, "export namespace i18n")
	if nsIdx < 0 {
		t.Fatal("export namespace i18n not found in models.ts")
	}
	endIdx := strings.Index(content[nsIdx:], "\nexport namespace ")
	block := content[nsIdx:]
	if endIdx > 0 {
		block = block[:endIdx]
	}

	msgType := reflect.TypeOf(Messages{})
	expected := make(map[string]bool, msgType.NumField())
	for i := 0; i < msgType.NumField(); i++ {
		jsonTag := strings.Split(msgType.Field(i).Tag.Get("json"), ",")[0]
		expected[jsonTag] = true

		decl := jsonTag + ": string;"
		if !strings.Contains(block, decl) {
			t.Errorf("models.ts i18n.Messages missing property declaration %q", decl)
		}
		assign := "this." + jsonTag + ` = source["` + jsonTag + `"];`
		if !strings.Contains(block, assign) {
			t.Errorf("models.ts i18n.Messages constructor missing assignment %q", assign)
		}
	}

	// Ensure no stale extra fields remain in models.ts i18n.Messages.
	for _, line := range strings.Split(block, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasSuffix(trimmed, ": string;") {
			name := strings.TrimSuffix(trimmed, ": string;")
			if !expected[name] {
				t.Errorf("models.ts i18n.Messages has unexpected stale field %q", name)
			}
		}
	}
}
