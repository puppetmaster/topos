package i18n

import (
	"context"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

// CookieName : le cookie du choix de langue de l'interface (éditeur, service hébergé).
const CookieName = "croquis-lang"

var current atomic.Value // langue de l'interface du processus (ligne de commande, bureau)

// SetLang fixe la langue de l'interface du processus (ignorée si non gérée).
func SetLang(lang string) {
	if Supported(lang) {
		current.Store(lang)
	}
}

// Lang : la langue de l'interface du processus (français par défaut).
func Lang() string {
	if l, ok := current.Load().(string); ok {
		return l
	}
	return Default
}

// S : T dans la langue du processus.
func S(key string, args ...any) string { return T(Lang(), key, args...) }

// Match : la première langue gérée d'une liste de préférences : en-tête Accept-Language
// (« en-GB,en;q=0.9,fr;q=0.8 ») ou variable d'environnement (« en_US.UTF-8 », « en:fr »).
// Vide si aucune n'est gérée.
func Match(prefs string) string {
	type pref struct {
		lang string
		q    float64
		i    int
	}
	var ps []pref
	for i, part := range strings.FieldsFunc(prefs, func(r rune) bool { return r == ',' || r == ':' }) {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		tag, _, _ = strings.Cut(tag, ".") // en_US.UTF-8
		tag, _, _ = strings.Cut(tag, "@")
		l := strings.ToLower(strings.FieldsFunc(tag+"-", func(r rune) bool { return r == '-' || r == '_' })[0])
		if q > 0 {
			ps = append(ps, pref{l, q, i})
		}
	}
	sort.SliceStable(ps, func(a, b int) bool { return ps[a].q > ps[b].q })
	for _, p := range ps {
		if Supported(p.lang) {
			return p.lang
		}
	}
	return ""
}

// FromEnv : la langue de l'interface d'après l'environnement : CROQUIS_LANG, puis la
// première de LC_ALL, LC_MESSAGES, LANGUAGE, LANG qui est définie ; français sinon.
func FromEnv() string {
	if l := Match(os.Getenv("CROQUIS_LANG")); l != "" {
		return l
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if s := os.Getenv(v); s != "" && s != "C" && s != "POSIX" && !strings.HasPrefix(s, "C.") {
			if l := Match(s); l != "" {
				return l
			}
			return Default
		}
	}
	return Default
}

// FromRequest : la langue de l'interface d'une requête : le cookie de choix, sinon
// Accept-Language, sinon fallback (langue du processus).
func FromRequest(r *http.Request, fallback string) string {
	if c, err := r.Cookie(CookieName); err == nil && Supported(c.Value) {
		return c.Value
	}
	if l := Match(r.Header.Get("Accept-Language")); l != "" {
		return l
	}
	if fallback == "" {
		return Default
	}
	return fallback
}

type ctxKey struct{}

// WithLang : ctx portant la langue de l'interface.
func WithLang(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, ctxKey{}, lang)
}

// FromContext : la langue portée par ctx (celle du processus sinon).
func FromContext(ctx context.Context) string {
	if l, ok := ctx.Value(ctxKey{}).(string); ok {
		return l
	}
	return Lang()
}

// Middleware : met la langue de chaque requête (FromRequest) dans son contexte et dans
// l'en-tête Content-Language de la réponse (WriterLang la relit : utile là où seule la
// réponse est à portée).
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l := FromRequest(r, Lang())
		w.Header().Set("Content-Language", l)
		w.Header().Add("Vary", "Cookie, Accept-Language")
		next.ServeHTTP(w, r.WithContext(WithLang(r.Context(), l)))
	})
}

// WriterLang : la langue de la réponse (posée par Middleware), celle du processus sinon.
func WriterLang(w http.ResponseWriter) string {
	if l := w.Header().Get("Content-Language"); Supported(l) {
		return l
	}
	return Lang()
}

// R : T dans la langue de la requête (Middleware, sinon FromRequest).
func R(r *http.Request, key string, args ...any) string {
	if l, ok := r.Context().Value(ctxKey{}).(string); ok {
		return T(l, key, args...)
	}
	return T(FromRequest(r, Lang()), key, args...)
}

// ReqLang : la langue de la requête (Middleware, sinon FromRequest).
func ReqLang(r *http.Request) string {
	if l, ok := r.Context().Value(ctxKey{}).(string); ok {
		return l
	}
	return FromRequest(r, Lang())
}
