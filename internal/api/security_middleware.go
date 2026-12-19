package api

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// isAllowedCORSOrigin vérifie si une origine HTTP figure dans la liste blanche CORS configurée
// (correspondance exacte ou joker de port local de type "http://localhost:*").
func isAllowedCORSOrigin(origin string, allowedOrigins []string) bool {
	if origin == "" || len(allowedOrigins) == 0 {
		return false
	}
	parsedOrigin, err := url.Parse(origin)
	if err != nil || parsedOrigin.Scheme == "" || parsedOrigin.Hostname() == "" {
		return false
	}
	for _, allowed := range allowedOrigins {
		allowed = strings.TrimSpace(allowed)
		if allowed == "" {
			continue
		}
		if strings.EqualFold(origin, allowed) {
			return true
		}
		if strings.HasSuffix(allowed, ":*") {
			prefix := strings.TrimSuffix(allowed, ":*")
			if parsedAllowed, err := url.Parse(prefix); err == nil &&
				strings.EqualFold(parsedOrigin.Scheme, parsedAllowed.Scheme) &&
				strings.EqualFold(parsedOrigin.Hostname(), parsedAllowed.Hostname()) {
				return true
			}
		}
	}
	return false
}

// NewCSRFOriginGuard applique une défense en profondeur anti-CSRF sur les mutations HTTP (SEC-11) :
//   - Autorise les mutations same-origin (Origin.Host == r.Host) ainsi que les origines explicitement
//     listées dans allowedOrigins (corsOrigins).
//   - Bloque toute autre requête marquée Sec-Fetch-Site: cross-site ou portant une Origin non autorisée.
func NewCSRFOriginGuard(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				origin := strings.TrimSpace(r.Header.Get("Origin"))
				originAllowed := false
				if origin != "" {
					parsed, err := url.Parse(origin)
					if err == nil && (strings.EqualFold(parsed.Host, r.Host) || isAllowedCORSOrigin(origin, allowedOrigins)) {
						originAllowed = true
					} else {
						writeJSONError(w, http.StatusForbidden, "Origine HTTP non autorisée pour cette mutation (protection CSRF)")
						return
					}
				}
				if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") && !originAllowed {
					writeJSONError(w, http.StatusForbidden, "Requête cross-site bloquée (protection CSRF)")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CSRFOriginGuard applique la protection anti-CSRF stricte same-origin (sans origines cross-origin additionnelles).
func CSRFOriginGuard(next http.Handler) http.Handler {
	return NewCSRFOriginGuard(nil)(next)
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
