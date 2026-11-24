package urlpolicy

import "testing"

// N07 : le site accepte relatifs, ancres et chemins nus, mais jamais un schéma dangereux.
func TestAllowedSite(t *testing.T) {
	good := []string{
		"https://a.org", "http://a.org/p?q=1", "mailto:a@b.org", "secteurs/x.html", "../x.html", "./a:b",
		"#ancre", "x.html#id", "page", "?q=1", "/absolu/chemin", "a%20b.html",
	}
	for _, u := range good {
		if !AllowedSite(u) {
			t.Errorf("AllowedSite(%q) = false", u)
		}
	}
	bad := []string{
		"", " ", "javascript:alert(1)", "JaVaScRiPt:x", " javascript:x", "&#106;avascript:x", "java&#x09;script:x",
		"javascript&colon;x", "&amp;#106;avascript:x", "%6Aavascript:x", "data:text/html,a", "vbscript:x", "file:///etc/passwd",
		"smb://h/s", "ftp://h/f", "//evil.com/x", "\\\\evil.com", "\\evil", "/\\evil.com", "java\tscript:x", "java\nscript:x",
		"javascript\\:x", "a:b", "http:///x", "x\x00y", "\u0001javascript:x", "jav&Tab;ascript:x", "&NewLine;javascript:x",
	}
	for _, u := range bad {
		if AllowedSite(u) {
			t.Errorf("AllowedSite(%q) = true", u)
		}
	}
}

func TestAllowedAbsoluteOnly(t *testing.T) {
	for _, u := range []string{"secteurs/x.html", "#a", "javascript:x", "ftp://h"} {
		if Allowed(u) {
			t.Errorf("Allowed(%q) = true", u)
		}
	}
	for _, u := range []string{"https://a.org", "mailto:a@b.org"} {
		if !Allowed(u) {
			t.Errorf("Allowed(%q) = false", u)
		}
	}
}
