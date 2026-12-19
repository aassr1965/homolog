package api

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// CSRFOriginGuard applique une défense en profondeur anti-CSRF sur les mutations HTTP (SEC-11) :
// - Bloque les requêtes explicitement marquées Sec-Fetch-Site: cross-site.
// - Si l'en-tête Origin est présent, vérifie que son hôte correspond exactement à r.Host.
func CSRFOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
				writeJSONError(w, http.StatusForbidden, "Requête cross-site bloquée (protection CSRF)")
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
					writeJSONError(w, http.StatusForbidden, "Origine HTTP non autorisée pour cette mutation (protection CSRF)")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

type ipRateWindow struct {
	count   int
	resetAt time.Time
}

// NewIPRateLimiter limite le nombre de requêtes par IP sur une fenêtre d'une minute avec purge automatique (SEC-08).
func NewIPRateLimiter(maxPerMinute int) func(http.Handler) http.Handler {
	if maxPerMinute <= 0 {
		maxPerMinute = 20
	}
	var mu sync.Mutex
	buckets := make(map[string]*ipRateWindow)
	lastCleanup := time.Now()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := getClientIP(r)
			now := time.Now()

			mu.Lock()
			if now.Sub(lastCleanup) > 5*time.Minute {
				for k, v := range buckets {
					if now.After(v.resetAt) {
						delete(buckets, k)
					}
				}
				lastCleanup = now
			}
			win, ok := buckets[ip]
			if !ok || now.After(win.resetAt) {
				win = &ipRateWindow{count: 0, resetAt: now.Add(time.Minute)}
				buckets[ip] = win
			}
			win.count++
			exceeded := win.count > maxPerMinute
			mu.Unlock()

			if exceeded {
				w.Header().Set("Retry-After", "60")
				writeJSONError(w, http.StatusTooManyRequests, "Trop de tentatives depuis cette adresse IP. Veuillez patienter 1 minute.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
