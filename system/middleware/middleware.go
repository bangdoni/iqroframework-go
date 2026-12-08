// Package middleware contains the framework's built-in HTTP middleware.
package middleware

import (
	"fmt"
	stdhttp "net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"iqroframework/system/auth"
	"iqroframework/system/cache"
	iqhttp "iqroframework/system/http"
	"iqroframework/system/log"
	"iqroframework/system/security"
	"iqroframework/system/session"
)

// Session loads the browser session, attaches it to the request, and persists
// the cookie after the handler has run.
func Session(manager *session.Manager) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			sess := manager.Start(request.Request)
			request.Set("session", sess)
			response := next(request)
			if cookie := manager.Save(sess); cookie != nil && response != nil {
				response.SetCookie(cookie)
			}
			return response
		}
	}
}

// CSRF protects state-changing requests using the session token.
func CSRF(manager *session.Manager, exemptPaths ...string) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			method := strings.ToUpper(request.Method)
			if method == "GET" || method == "HEAD" || method == "OPTIONS" {
				return next(request)
			}
			for _, prefix := range exemptPaths {
				if prefix != "" && (request.URL.Path == prefix || strings.HasPrefix(request.URL.Path, strings.TrimRight(prefix, "/")+"/")) {
					return next(request)
				}
			}
			sess := auth.Session(request)
			if sess == nil {
				return csrfFailure(request)
			}
			expected := sess.CSRF()
			provided := request.Header.Get("X-CSRF-Token")
			if provided == "" {
				provided = request.Input("_token")
			}
			if provided == "" {
				if cookie, err := request.Cookie("csrf_token"); err == nil {
					provided = cookie.Value
				}
			}
			if provided == "" || !security.ConstantEquals(expected, provided) {
				return csrfFailure(request)
			}
			return next(request)
		}
	}
}

func csrfFailure(request *iqhttp.Request) *iqhttp.Response {
	if request.WantsJSON() {
		return iqhttp.JSON(419, map[string]any{"message": "CSRF token mismatch."})
	}
	return iqhttp.HTML(419, "<h1>419</h1><p>Your session has expired. Please refresh the page and try again.</p>")
}

// Auth requires an authenticated user.
func Auth(manager *auth.Manager, redirectURL ...string) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			if manager.Check(request) {
				return next(request)
			}
			if request.WantsJSON() {
				return iqhttp.JSONError(stdhttp.StatusUnauthorized, "Unauthenticated.")
			}
			target := "/login"
			if len(redirectURL) > 0 && redirectURL[0] != "" {
				target = redirectURL[0]
			}
			target += "?next=" + url.QueryEscape(request.URL.RequestURI())
			return iqhttp.Redirect(target)
		}
	}
}

// Guest rejects authenticated users.
func Guest(manager *auth.Manager, redirectURL ...string) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			if !manager.Check(request) {
				return next(request)
			}
			if request.WantsJSON() {
				return iqhttp.JSONError(stdhttp.StatusForbidden, "Already authenticated.")
			}
			target := "/"
			if len(redirectURL) > 0 && redirectURL[0] != "" {
				target = redirectURL[0]
			}
			return iqhttp.Redirect(target)
		}
	}
}

// Recover converts panics into 500 responses.
func Recover(logger *log.Logger, debugMode bool) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) (response *iqhttp.Response) {
			defer func() {
				if recovered := recover(); recovered != nil {
					if logger != nil {
						logger.Error("panic recovered", map[string]any{
							"error": fmt.Sprint(recovered),
							"trace": string(debug.Stack()),
							"path":  request.URL.Path,
						})
					}
					if request.WantsJSON() {
						payload := map[string]any{"message": "Internal Server Error"}
						if debugMode {
							payload["error"] = fmt.Sprint(recovered)
						}
						response = iqhttp.JSON(stdhttp.StatusInternalServerError, payload)
					} else {
						body := "<h1>500</h1><p>Internal Server Error</p>"
						if debugMode {
							body = fmt.Sprintf("<h1>500</h1><p>%s</p><pre>%s</pre>", recovered, debug.Stack())
						}
						response = iqhttp.HTML(stdhttp.StatusInternalServerError, body)
					}
				}
			}()
			return next(request)
		}
	}
}

// RequestID attaches a unique request id to the request and response.
func RequestID() iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			id := request.Header.Get("X-Request-ID")
			if id == "" {
				id = security.RandomString(20)
			}
			request.Set("request_id", id)
			response := next(request)
			if response != nil {
				response.WithHeader("X-Request-ID", id)
			}
			return response
		}
	}
}

// Logger logs every request with method, path, status, and duration.
func Logger(logger *log.Logger) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			start := time.Now()
			response := next(request)
			status := 0
			if response != nil {
				status = response.StatusCode
			}
			fields := map[string]any{
				"method":   request.Method,
				"path":     request.URL.RequestURI(),
				"status":   status,
				"duration": time.Since(start).Round(time.Microsecond).String(),
			}
			if id, ok := request.Get("request_id").(string); ok && id != "" {
				fields["request_id"] = id
			}
			if logger != nil {
				logger.Info("request", fields)
			}
			return response
		}
	}
}

// ParseBody parses URL-encoded and multipart form bodies so Input and
// FormFile work in controllers.
func ParseBody(maxMemory int64) iqhttp.Middleware {
	if maxMemory <= 0 {
		maxMemory = 32 << 20
	}
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			contentType := request.Header.Get("Content-Type")
			if strings.Contains(contentType, "application/x-www-form-urlencoded") || strings.Contains(contentType, "multipart/form-data") {
				_ = request.ParseMultipartForm(maxMemory)
			}
			return next(request)
		}
	}
}

// CORSOptions configures the CORS middleware.
type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	ExposedHeaders   []string
	AllowCredentials bool
	MaxAge           int
}

// DefaultCORS returns a permissive but credential-safe default.
func DefaultCORS() CORSConfig {
	return CORSConfig{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization", "X-Requested-With", "X-CSRF-Token", "X-Request-ID", "Accept"},
		ExposedHeaders: []string{"X-Request-ID", "X-RateLimit-Limit", "X-RateLimit-Remaining"},
		MaxAge:         86400,
	}
}

// CORS attaches Access-Control-* headers and answers preflight requests.
func CORS(config CORSConfig) iqhttp.Middleware {
	if len(config.AllowedMethods) == 0 {
		defaults := DefaultCORS()
		config.AllowedMethods = defaults.AllowedMethods
		config.AllowedHeaders = defaults.AllowedHeaders
		config.ExposedHeaders = defaults.ExposedHeaders
	}
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			origin := request.Header.Get("Origin")
			allowedOrigin := ""
			for _, candidate := range config.AllowedOrigins {
				if candidate == "*" || candidate == origin {
					allowedOrigin = candidate
					break
				}
			}
			if allowedOrigin == "*" && config.AllowCredentials {
				allowedOrigin = origin
			}
			var response *iqhttp.Response
			if strings.EqualFold(request.Method, "OPTIONS") && request.Header.Get("Access-Control-Request-Method") != "" {
				response = iqhttp.NoContent()
			} else {
				response = next(request)
			}
			if response == nil {
				return response
			}
			if allowedOrigin != "" {
				response.Headers.Set("Access-Control-Allow-Origin", allowedOrigin)
				response.Headers.Add("Vary", "Origin")
			}
			response.Headers.Set("Access-Control-Allow-Methods", strings.Join(config.AllowedMethods, ", "))
			response.Headers.Set("Access-Control-Allow-Headers", strings.Join(config.AllowedHeaders, ", "))
			if len(config.ExposedHeaders) > 0 {
				response.Headers.Set("Access-Control-Expose-Headers", strings.Join(config.ExposedHeaders, ", "))
			}
			if config.AllowCredentials {
				response.Headers.Set("Access-Control-Allow-Credentials", "true")
			}
			if config.MaxAge > 0 {
				response.Headers.Set("Access-Control-Max-Age", fmt.Sprint(config.MaxAge))
			}
			return response
		}
	}
}

// SecurityOptions controls security headers.
type SecurityOptions struct {
	ContentSecurityPolicy string
	FrameOptions          string
	HSTS                  bool
}

// SecurityHeaders applies conservative security headers.
func SecurityHeaders(options ...SecurityOptions) iqhttp.Middleware {
	config := SecurityOptions{
		ContentSecurityPolicy: "default-src 'self'; style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; script-src 'self' https://cdn.jsdelivr.net; font-src 'self' https://cdn.jsdelivr.net data:; img-src 'self' data:; base-uri 'self'; form-action 'self'",
		FrameOptions:          "SAMEORIGIN",
	}
	if len(options) > 0 {
		if options[0].ContentSecurityPolicy != "" {
			config.ContentSecurityPolicy = options[0].ContentSecurityPolicy
		}
		if options[0].FrameOptions != "" {
			config.FrameOptions = options[0].FrameOptions
		}
		config.HSTS = options[0].HSTS
	}
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			response := next(request)
			if response == nil {
				return nil
			}
			response.Headers.Set("X-Content-Type-Options", "nosniff")
			response.Headers.Set("X-Frame-Options", config.FrameOptions)
			response.Headers.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			response.Headers.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			if config.ContentSecurityPolicy != "" {
				response.Headers.Set("Content-Security-Policy", config.ContentSecurityPolicy)
			}
			if config.HSTS && request.TLS != nil {
				response.Headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			return response
		}
	}
}

// HTTPS redirects plain HTTP requests to HTTPS.
func HTTPS(trustedHosts ...string) iqhttp.Middleware {
	trusted := map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true}
	for _, host := range trustedHosts {
		trusted[host] = true
	}
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			if request.TLS != nil || request.Header.Get("X-Forwarded-Proto") == "https" {
				return next(request)
			}
			host := request.Host
			if index := strings.LastIndex(host, ":"); index >= 0 {
				host = host[:index]
			}
			if trusted[host] {
				return next(request)
			}
			return iqhttp.Redirect("https://"+request.Host+request.URL.RequestURI(), stdhttp.StatusMovedPermanently)
		}
	}
}

// Throttle limits requests per IP using the cache.
func Throttle(manager *cache.Manager, maxAttempts int, decayMinutes int) iqhttp.Middleware {
	if maxAttempts <= 0 {
		maxAttempts = 60
	}
	if decayMinutes <= 0 {
		decayMinutes = 1
	}
	window := time.Duration(decayMinutes) * time.Minute
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			bucket := time.Now().Unix() / int64(window.Seconds())
			key := fmt.Sprintf("throttle:%s:%s:%d", request.IP(), request.URL.Path, bucket)
			count := int64(0)
			if value, ok := manager.Get(key); ok {
				if number, ok := value.(int64); ok {
					count = number
				}
			}
			count++
			manager.Put(key, count, window)
			remaining := maxAttempts - int(count)
			if remaining < 0 {
				remaining = 0
			}
			response := next(request)
			if response == nil {
				return nil
			}
			response.Headers.Set("X-RateLimit-Limit", fmt.Sprint(maxAttempts))
			response.Headers.Set("X-RateLimit-Remaining", fmt.Sprint(remaining))
			if int(count) > maxAttempts {
				response = iqhttp.JSON(stdhttp.StatusTooManyRequests, map[string]any{
					"message": "Too many requests. Please try again later.",
				})
				response.Headers.Set("Retry-After", fmt.Sprint(int(window.Seconds())))
				response.Headers.Set("X-RateLimit-Limit", fmt.Sprint(maxAttempts))
				response.Headers.Set("X-RateLimit-Remaining", "0")
			}
			return response
		}
	}
}

// SetHeader sets a response header on every response.
func SetHeader(key, value string) iqhttp.Middleware {
	return func(next iqhttp.Handler) iqhttp.Handler {
		return func(request *iqhttp.Request) *iqhttp.Response {
			response := next(request)
			if response != nil {
				response.WithHeader(key, value)
			}
			return response
		}
	}
}
