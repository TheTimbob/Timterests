package server

import "net/http"

func (s *Server) MaxBytesMiddleware(next http.Handler) http.Handler {
	return s.maxBytesMiddleware(next)
}

// CacheControlMiddleware exposes cacheControlMiddleware to tests.
func CacheControlMiddleware(next http.Handler) http.Handler {
	return cacheControlMiddleware(next)
}

// OriginSecretMiddleware exposes originSecretMiddleware to tests with the given secret.
func OriginSecretMiddleware(secret string, next http.Handler) http.Handler {
	return (&Server{originSecret: secret}).originSecretMiddleware(next)
}
