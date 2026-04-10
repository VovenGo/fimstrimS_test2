package httpapi

import (
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
)

func requestLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rid := uuid.NewString()
		w.Header().Set("X-Request-ID", rid)
		lw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(lw, r)
		log.Printf("event=http_request request_id=%s method=%s path=%s status=%d duration_ms=%d remote=%s", rid, r.Method, r.URL.Path, lw.status, time.Since(start).Milliseconds(), r.RemoteAddr)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}
