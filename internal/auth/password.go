package auth

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Paramètres argon2id (recommandation OWASP 2023 : m = 19 Mio, t = 2, p = 1).
const (
	argonMem     = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
)

// Bornes d'un mot de passe.
const (
	MinPassword = 10
	MaxPassword = 256
)

// ErrWeakPassword : mot de passe trop court ou trop long.
var ErrWeakPassword = i18n.Errorf("le mot de passe doit compter de %d à %d caractères", MinPassword, MaxPassword)

// hashSlots borne les calculs argon2id simultanés (19 Mio de mémoire chacun) : une rafale
// de connexions attend son tour au lieu d'épuiser la mémoire du serveur.
var hashSlots = make(chan struct{}, max(2, runtime.NumCPU()))

// argon2id : argon2.IDKey sous hashSlots.
func argon2id(pw, salt []byte, t, m uint32, p uint8, n uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey(pw, salt, t, m, p, n)
}

// hashCalls compte les appels à HashPassword (crochet des tests : un jeton invalide ne doit rien coûter).
var hashCalls atomic.Int64

// HashPassword renvoie l'empreinte argon2id de pw au format PHC
// ($argon2id$v=19$m=…,t=…,p=…$sel$empreinte).
func HashPassword(pw string) (string, error) {
	hashCalls.Add(1)
	if n := utf8.RuneCountInString(pw); n < MinPassword || len(pw) > MaxPassword {
		return "", ErrWeakPassword
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	k := argon2id([]byte(pw), salt, argonTime, argonMem, argonThreads, argonKeyLen)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMem, argonTime, argonThreads, b.EncodeToString(salt), b.EncodeToString(k)), nil
}

var errHash = i18n.New("empreinte de mot de passe illisible")

// CheckPassword compare pw à l'empreinte (temps constant) ; les paramètres sont ceux
// de l'empreinte, pour que des paramètres plus forts à l'avenir restent compatibles.
func CheckPassword(hash, pw string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errHash
	}
	var v int
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false, errHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 || m > 1<<20 || t > 20 {
		return false, errHash
	}
	b := base64.RawStdEncoding
	salt, err := b.DecodeString(parts[4])
	if err != nil {
		return false, errHash
	}
	want, err := b.DecodeString(parts[5])
	if err != nil || len(want) == 0 || len(want) > 128 {
		return false, errHash
	}
	if len(pw) > MaxPassword {
		return false, nil
	}
	got := argon2id([]byte(pw), salt, t, m, p, uint32(len(want))) //nolint:gosec // G115 : len(want) <= 128
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash : empreinte comparée quand le compte n'existe pas (même durée de réponse).
var dummyHash, _ = HashPassword("mot-de-passe-factice-0123456789")
