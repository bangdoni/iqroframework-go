package http

import (
	"encoding/json"
	stdhttp "net/http"
	"strconv"
)

// Response is a buffered HTTP response. Middleware can inspect or replace it
// before it is written to the client.
type Response struct {
	StatusCode int
	Headers    stdhttp.Header
	Body       []byte
	cookies    []*stdhttp.Cookie
}

// NewResponse builds a response.
func NewResponse(status int, body []byte) *Response {
	if status == 0 {
		status = stdhttp.StatusOK
	}
	return &Response{StatusCode: status, Headers: stdhttp.Header{}, Body: body}
}

// JSON encodes a value as JSON.
func JSON(status int, value any) *Response {
	data, err := json.Marshal(value)
	if err != nil {
		return JSONError(stdhttp.StatusInternalServerError, "Unable to encode response")
	}
	res := NewResponse(status, data)
	res.Headers.Set("Content-Type", "application/json; charset=utf-8")
	return res
}

// JSONError returns the framework's standard JSON error envelope.
func JSONError(status int, message string) *Response {
	return JSON(status, map[string]any{"message": message})
}

// JSONValidationError returns a 422 response with field errors.
func JSONValidationError(errors map[string][]string) *Response {
	return JSON(stdhttp.StatusUnprocessableEntity, map[string]any{
		"message": "The given data was invalid.",
		"errors":  errors,
	})
}

// HTML returns an HTML response.
func HTML(status int, body string) *Response {
	res := NewResponse(status, []byte(body))
	res.Headers.Set("Content-Type", "text/html; charset=utf-8")
	return res
}

// Text returns a plain-text response.
func Text(status int, body string) *Response {
	res := NewResponse(status, []byte(body))
	res.Headers.Set("Content-Type", "text/plain; charset=utf-8")
	return res
}

// Redirect returns a redirect response.
func Redirect(location string, status ...int) *Response {
	code := stdhttp.StatusFound
	if len(status) > 0 {
		code = status[0]
	}
	res := NewResponse(code, nil)
	res.Headers.Set("Location", location)
	return res
}

// Back redirects to the referer or a fallback path.
func Back(request *Request, fallback string) *Response {
	target := request.Referer()
	if target == "" {
		target = fallback
	}
	return Redirect(target)
}

// NoContent returns a 204 response.
func NoContent() *Response { return NewResponse(stdhttp.StatusNoContent, nil) }

// WithHeader sets a response header and returns the response.
func (r *Response) WithHeader(key, value string) *Response {
	r.Headers.Set(key, value)
	return r
}

// SetCookie appends a cookie to the response.
func (r *Response) SetCookie(cookie *stdhttp.Cookie) *Response {
	r.cookies = append(r.cookies, cookie)
	return r
}

// Cookies returns the response cookies.
func (r *Response) Cookies() []*stdhttp.Cookie { return r.cookies }

// WriteTo writes the buffered response to the standard writer.
func (r *Response) WriteTo(w stdhttp.ResponseWriter) {
	if r == nil {
		r = NewResponse(stdhttp.StatusInternalServerError, []byte("Internal Server Error"))
	}
	if r.Headers == nil {
		r.Headers = stdhttp.Header{}
	}
	for key, values := range r.Headers {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	if r.StatusCode == 0 {
		r.StatusCode = stdhttp.StatusOK
	}
	for _, cookie := range r.cookies {
		stdhttp.SetCookie(w, cookie)
	}
	if len(r.Body) > 0 && r.Headers.Get("Content-Length") == "" {
		w.Header().Set("Content-Length", strconv.Itoa(len(r.Body)))
	}
	w.WriteHeader(r.StatusCode)
	if len(r.Body) > 0 {
		_, _ = w.Write(r.Body)
	}
}

// IsSuccessful reports whether the status is 2xx.
func (r *Response) IsSuccessful() bool { return r.StatusCode >= 200 && r.StatusCode < 300 }
