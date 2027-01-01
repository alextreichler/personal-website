package middleware

import "net/http"

// MaxUploadBytes caps every request body, including unauthenticated ones.
const MaxUploadBytes = 25 << 20

func BodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)
		next.ServeHTTP(w, r)
	})
}

// InternalOnly hides an endpoint from visitors arriving through Cloudflare,
// while leaving it reachable from inside the cluster.
func InternalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cf-Ray") != "" || r.Header.Get("Cf-Connecting-Ip") != "" {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
