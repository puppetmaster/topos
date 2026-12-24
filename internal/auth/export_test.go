package auth

// HashCalls : nombre d'appels à HashPassword depuis le début du processus.
func HashCalls() int64 { return hashCalls.Load() }
