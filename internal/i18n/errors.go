package i18n

import (
	"errors"
	"fmt"
	"strings"
)

// Msg : une erreur dont le texte se traduit à l'affichage. Error() donne le français
// (journaux, tests) ; Localize la traduit. Elle se comporte comme fmt.Errorf : %w
// enveloppe une cause (errors.Is / errors.As la voient).
type Msg struct {
	Format string
	Args   []any
	err    error
}

// Errorf : comme fmt.Errorf, mais le texte se traduira à l'affichage (Localize).
func Errorf(format string, args ...any) error {
	return &Msg{Format: format, Args: args, err: fmt.Errorf(format, args...)}
}

// New : comme errors.New, traduisible.
func New(text string) error { return &Msg{Format: text, err: errors.New(text)} }

func (m *Msg) Error() string { return m.err.Error() }

func (m *Msg) Unwrap() []error {
	switch u := m.err.(type) { //nolint:errorlint // erreur produite par fmt.Errorf juste au-dessus, jamais enveloppée
	case interface{ Unwrap() error }:
		if e := u.Unwrap(); e != nil {
			return []error{e}
		}
	case interface{ Unwrap() []error }:
		return u.Unwrap()
	}
	return nil
}

// Localize : le texte de err dans lang. Les *Msg sont traduits (leurs arguments qui
// sont des erreurs aussi) ; ailleurs dans la chaîne, le texte d'un *Msg enveloppé par
// une erreur ordinaire est remplacé par sa traduction.
func Localize(err error, lang string) string {
	if err == nil {
		return ""
	}
	if lang == Default {
		return err.Error()
	}
	if m, ok := err.(*Msg); ok { //nolint:errorlint // seulement err lui-même ; un *Msg enveloppé est traité plus bas
		args := make([]any, len(m.Args))
		for i, a := range m.Args {
			if e, ok := a.(error); ok {
				args[i] = Localize(e, lang)
			} else {
				args[i] = a
			}
		}
		f, _ := lookup(lang, m.Format, 0)
		if len(args) == 0 {
			return f
		}
		return fmt.Sprintf(strings.ReplaceAll(f, "%w", "%v"), args...)
	}
	var m *Msg
	if errors.As(err, &m) {
		s := err.Error()
		return strings.Replace(s, m.Error(), Localize(m, lang), 1)
	}
	return err.Error()
}
