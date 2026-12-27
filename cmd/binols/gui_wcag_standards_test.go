//go:build windows

// Accessibility (WCAG 2.1 AA) & Internationalization (36 languages) standards verification for Binols 7.2.2 GUI.
package main

import (
	"math"
	"testing"
)

func srgbLinear(c uint8) float64 {
	v := float64(c) / 255.0
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func wcagRelativeLuminance(c rgbColor) float64 {
	return 0.2126*srgbLinear(c.r) + 0.7152*srgbLinear(c.g) + 0.0722*srgbLinear(c.b)
}

func wcagContrastRatio(a, b rgbColor) float64 {
	la := wcagRelativeLuminance(a)
	lb := wcagRelativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestWCAG21_AA_All18Themes(t *testing.T) {
	if len(supportedThemes) != 18 {
		t.Fatalf("expected 18 official themes, got %d", len(supportedThemes))
	}
	for _, th := range supportedThemes {
		rTextBg := wcagContrastRatio(th.Text, th.Bg)
		rTextPanel := wcagContrastRatio(th.Text, th.Panel)
		rTextSurf := wcagContrastRatio(th.Text, th.Surface)
		rAccentBg := wcagContrastRatio(th.Accent, th.Bg)
		rAccentSurf := wcagContrastRatio(th.Accent, th.Surface)
		rMutedBg := wcagContrastRatio(th.Muted, th.Bg)
		rMutedSurf := wcagContrastRatio(th.Muted, th.Surface)

		t.Logf("%-15s Text/Bg=%.2f Text/Panel=%.2f Text/Surf=%.2f Accent/Bg=%.2f Accent/Surf=%.2f Muted/Bg=%.2f Muted/Surf=%.2f",
			th.ID, rTextBg, rTextPanel, rTextSurf, rAccentBg, rAccentSurf, rMutedBg, rMutedSurf)

		// WCAG 2.1 AA normal text >= 4.5:1
		if rTextBg < 4.5 {
			t.Errorf("WCAG AA FAIL [%s]: Text/Bg=%.2f (<4.5)", th.ID, rTextBg)
		}
		if rTextPanel < 4.5 {
			t.Errorf("WCAG AA FAIL [%s]: Text/Panel=%.2f (<4.5)", th.ID, rTextPanel)
		}
		if rTextSurf < 4.5 {
			t.Errorf("WCAG AA FAIL [%s]: Text/Surface=%.2f (<4.5)", th.ID, rTextSurf)
		}
		// WCAG 2.1 AA UI components / large text >= 3.0:1
		if rAccentBg < 3.0 {
			t.Errorf("WCAG AA FAIL [%s]: Accent/Bg=%.2f (<3.0)", th.ID, rAccentBg)
		}
		if rAccentSurf < 3.0 {
			t.Errorf("WCAG AA FAIL [%s]: Accent/Surface=%.2f (<3.0)", th.ID, rAccentSurf)
		}
		if rMutedBg < 3.0 {
			t.Errorf("WCAG AA FAIL [%s]: Muted/Bg=%.2f (<3.0)", th.ID, rMutedBg)
		}
		if rMutedSurf < 3.0 {
			t.Errorf("WCAG AA FAIL [%s]: Muted/Surface=%.2f (<3.0)", th.ID, rMutedSurf)
		}
	}
}

func TestIndustryStandard_I18N_36Languages(t *testing.T) {
	if len(supportedLangs) != 36 {
		t.Fatalf("expected 36 supported languages, got %d", len(supportedLangs))
	}
	seen := make(map[string]bool, len(supportedLangs))
	for _, l := range supportedLangs {
		if seen[l.Code] {
			t.Errorf("duplicate language code: %s", l.Code)
		}
		seen[l.Code] = true
		if l.Code == "es" {
			continue
		}
		tbl, ok := i18nTable[l.Code]
		if !ok || len(tbl) == 0 {
			t.Errorf("language %s (%s) has empty i18nTable", l.Code, l.Name)
		}
	}
	// Verificar que todos los idiomas tienen cobertura completa de las claves de "en"
	enTbl := i18nTable["en"]
	if len(enTbl) == 0 {
		t.Fatalf("en i18nTable empty")
	}
	for _, l := range supportedLangs {
		if l.Code == "es" || l.Code == "en" {
			continue
		}
		tbl := i18nTable[l.Code]
		missing := 0
		for k := range enTbl {
			if tbl[k] == "" {
				missing++
			}
		}
		if missing > 0 {
			t.Errorf("i18n coverage [%s]: %d/%d keys missing vs en", l.Code, missing, len(enTbl))
		}
	}
}

func TestToastDonateWidget_GeometryAndWCAG(t *testing.T) {
	if toastDonateURL != "https://ko-fi.com/vsg402036" {
		t.Fatalf("toastDonateURL=%q, want https://ko-fi.com/vsg402036", toastDonateURL)
	}
	rcClose := toastCloseRect(toastWidth)
	rcMsg := toastDonateMsgRect(toastWidth)
	rcBtn := toastDonateRect(toastWidth)

	if rcMsg.Right >= rcBtn.Left {
		t.Fatalf("donate message (%v) overlaps or touches donate button (%v)", rcMsg, rcBtn)
	}
	if rcBtn.Right > toastWidth-12 || rcBtn.Bottom >= toastHeight-20 {
		t.Fatalf("donate button out of safe bounds: %v in %dx%d", rcBtn, toastWidth, toastHeight)
	}
	if rcClose.Bottom >= rcMsg.Top {
		t.Fatalf("close button (%v) overlaps donate message (%v)", rcClose, rcMsg)
	}
	// Contraste WCAG AA (>=4.5:1) del texto del botón Support on Ko-fi en los 18 temas
	for _, th := range supportedThemes {
		ink := toastAccentInk(th.Accent)
		ratio := wcagContrastRatio(ink, th.Accent)
		if ratio < 4.5 {
			t.Errorf("WCAG AA FAIL on donate button [%s]: ratio=%.2f (<4.5)", th.ID, ratio)
		}
	}
}
