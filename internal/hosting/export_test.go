package hosting

import "time"

// ReapIdle et OpenSpaces : accès des tests (paquet hosting_test) à l'éviction des espaces.
func (h *Host) ReapIdle(ttl time.Duration) int { return h.reapIdle(ttl) }

func (h *Host) OpenSpaces() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.wss)
}
