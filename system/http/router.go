package http

import (
	"fmt"
	stdhttp "net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Handler is the framework's request handler signature.
type Handler func(*Request) *Response

// Middleware wraps a handler with additional behaviour.
type Middleware func(Handler) Handler

// Route is a single registered route.
type Route struct {
	Method     string
	Pattern    string
	Name       string
	Params     []string
	handler    Handler
	middleware []Middleware
	regex      *regexp.Regexp
	router     *Router
}

// Handler returns the route handler.
func (r *Route) Handler() Handler { return r.handler }

// Middleware returns the route-specific middleware.
func (r *Route) Middleware(middleware ...Middleware) *Route {
	r.middleware = append(r.middleware, middleware...)
	return r
}

// NameRoute assigns a name used by URL generation.
func (r *Route) NameRoute(name string) *Route {
	r.Name = name
	if r.router != nil && name != "" {
		r.router.named[name] = r
	}
	return r
}

// Router matches requests and composes middleware.
type Router struct {
	routes           []*Route
	named            map[string]*Route
	global           []Middleware
	notFound         Handler
	methodNotAllowed Handler
}

// NewRouter creates an empty router.
func NewRouter() *Router {
	router := &Router{named: map[string]*Route{}}
	router.notFound = func(request *Request) *Response {
		if request.WantsJSON() {
			return JSONError(stdhttp.StatusNotFound, "Not Found")
		}
		return HTML(stdhttp.StatusNotFound, "<h1>404</h1><p>The page you requested could not be found.</p>")
	}
	router.methodNotAllowed = func(request *Request) *Response {
		if request.WantsJSON() {
			return JSONError(stdhttp.StatusMethodNotAllowed, "Method Not Allowed")
		}
		return HTML(stdhttp.StatusMethodNotAllowed, "<h1>405</h1><p>Method not allowed.</p>")
	}
	return router
}

// Use registers global middleware, executed for every route.
func (r *Router) Use(middleware ...Middleware) *Router {
	r.global = append(r.global, middleware...)
	return r
}

// SetNotFound overrides the 404 handler.
func (r *Router) SetNotFound(handler Handler) { r.notFound = handler }

// SetMethodNotAllowed overrides the 405 handler.
func (r *Router) SetMethodNotAllowed(handler Handler) { r.methodNotAllowed = handler }

// Group creates a route group with a shared prefix and middleware.
func (r *Router) Group(prefix string, middleware ...Middleware) *Group {
	return &Group{router: r, prefix: prefix, middleware: middleware}
}

// Get registers a GET route.
func (r *Router) Get(pattern string, handler Handler) *Route {
	return r.register("GET", pattern, nil, handler)
}

// Post registers a POST route.
func (r *Router) Post(pattern string, handler Handler) *Route {
	return r.register("POST", pattern, nil, handler)
}

// Put registers a PUT route.
func (r *Router) Put(pattern string, handler Handler) *Route {
	return r.register("PUT", pattern, nil, handler)
}

// Patch registers a PATCH route.
func (r *Router) Patch(pattern string, handler Handler) *Route {
	return r.register("PATCH", pattern, nil, handler)
}

// Delete registers a DELETE route.
func (r *Router) Delete(pattern string, handler Handler) *Route {
	return r.register("DELETE", pattern, nil, handler)
}

// Options registers an OPTIONS route.
func (r *Router) Options(pattern string, handler Handler) *Route {
	return r.register("OPTIONS", pattern, nil, handler)
}

// Any registers a route matching every method.
func (r *Router) Any(pattern string, handler Handler) *Route {
	return r.register("ANY", pattern, nil, handler)
}

// Group is a set of routes sharing a prefix and middleware.
type Group struct {
	router     *Router
	prefix     string
	middleware []Middleware
}

// Use adds middleware to a group.
func (g *Group) Use(middleware ...Middleware) *Group {
	g.middleware = append(g.middleware, middleware...)
	return g
}

// Group nests another group.
func (g *Group) Group(prefix string, middleware ...Middleware) *Group {
	return &Group{
		router:     g.router,
		prefix:     g.prefix + prefix,
		middleware: append(append([]Middleware{}, g.middleware...), middleware...),
	}
}

func (g *Group) Get(pattern string, handler Handler) *Route {
	return g.router.register("GET", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Post(pattern string, handler Handler) *Route {
	return g.router.register("POST", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Put(pattern string, handler Handler) *Route {
	return g.router.register("PUT", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Patch(pattern string, handler Handler) *Route {
	return g.router.register("PATCH", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Delete(pattern string, handler Handler) *Route {
	return g.router.register("DELETE", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Options(pattern string, handler Handler) *Route {
	return g.router.register("OPTIONS", g.prefix+pattern, g.middleware, handler)
}

func (g *Group) Any(pattern string, handler Handler) *Route {
	return g.router.register("ANY", g.prefix+pattern, g.middleware, handler)
}

func (r *Router) register(method, pattern string, middleware []Middleware, handler Handler) *Route {
	regex, params, err := compilePattern(pattern)
	if err != nil {
		panic(err)
	}
	route := &Route{
		Method:     method,
		Pattern:    pattern,
		Params:     params,
		handler:    handler,
		middleware: append([]Middleware{}, middleware...),
		regex:      regex,
		router:     r,
	}
	r.routes = append(r.routes, route)
	return route
}

// Routes returns every registered route.
func (r *Router) Routes() []*Route {
	out := append([]*Route{}, r.routes...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pattern < out[j].Pattern })
	return out
}

// Named looks up a route by name.
func (r *Router) Named(name string) *Route { return r.named[name] }

// URL builds a URL for a named route, substituting path parameters.
func (r *Router) URL(name string, params map[string]string) string {
	route, ok := r.named[name]
	if !ok {
		return "/"
	}
	path := route.Pattern
	for key, value := range params {
		path = replaceRouteParameter(path, key, url.PathEscape(value))
	}
	return path
}

// replaceRouteParameter substitutes {name} and {name:expression} while keeping
// braces that belong to the parameter's regular expression intact.
func replaceRouteParameter(pattern, name, value string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); {
		if pattern[index] != '{' {
			builder.WriteByte(pattern[index])
			index++
			continue
		}
		depth := 1
		end := index + 1
		for end < len(pattern) && depth > 0 {
			switch pattern[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
			end++
		}
		if depth != 0 {
			builder.WriteString(pattern[index:])
			break
		}
		inside := pattern[index+1 : end-1]
		parameter, _, _ := strings.Cut(inside, ":")
		if parameter == name {
			builder.WriteString(value)
		} else {
			builder.WriteString(pattern[index:end])
		}
		index = end
	}
	return builder.String()
}

// Match finds the route for a method and path.
func (r *Router) Match(method, path string) (*Route, Params, bool) {
	if path == "" {
		path = "/"
	}
	var allowed bool
	for _, route := range r.routes {
		matches := route.regex.FindStringSubmatch(path)
		if matches == nil {
			continue
		}
		if route.Method != "ANY" && route.Method != method && !(method == "HEAD" && route.Method == "GET") {
			allowed = true
			continue
		}
		params := Params{}
		for index, name := range route.Params {
			if index+1 < len(matches) {
				value := matches[index+1]
				if decoded, err := url.PathUnescape(value); err == nil {
					value = decoded
				}
				params[name] = value
			}
		}
		return route, params, false
	}
	return nil, nil, allowed
}

// ServeHTTP implements http.Handler.
func (r *Router) ServeHTTP(w stdhttp.ResponseWriter, stdReq *stdhttp.Request) {
	request := NewRequest(stdReq)
	route, params, methodNotAllowed := r.Match(stdReq.Method, stdReq.URL.Path)

	var response *Response
	if route == nil {
		if methodNotAllowed {
			response = r.methodNotAllowed(request)
		} else {
			response = r.notFound(request)
		}
	} else {
		request.Params = params
		chain := route.handler
		all := append(append([]Middleware{}, r.global...), route.middleware...)
		for index := len(all) - 1; index >= 0; index-- {
			chain = all[index](chain)
		}
		response = chain(request)
	}
	if response == nil {
		response = JSONError(stdhttp.StatusInternalServerError, "The route returned no response")
	}
	response.WriteTo(w)
}

func compilePattern(pattern string) (*regexp.Regexp, []string, error) {
	if pattern == "" || pattern[0] != '/' {
		return nil, nil, fmt.Errorf("route pattern %q must start with /", pattern)
	}
	var builder strings.Builder
	builder.WriteString("^")
	params := []string{}
	for index := 0; index < len(pattern); {
		if pattern[index] == '{' {
			end := strings.IndexByte(pattern[index:], '}')
			if end < 0 {
				return nil, nil, fmt.Errorf("unclosed parameter in route pattern %q", pattern)
			}
			end += index
			inside := pattern[index+1 : end]
			name, expression, hasExpression := strings.Cut(inside, ":")
			if name == "" {
				return nil, nil, fmt.Errorf("empty parameter name in route pattern %q", pattern)
			}
			if !hasExpression || expression == "" {
				expression = `[^/]+`
			}
			params = append(params, name)
			builder.WriteString("(" + expression + ")")
			index = end + 1
			continue
		}
		builder.WriteString(regexp.QuoteMeta(string(pattern[index])))
		index++
	}
	builder.WriteString("$")
	compiled, err := regexp.Compile(builder.String())
	return compiled, params, err
}
