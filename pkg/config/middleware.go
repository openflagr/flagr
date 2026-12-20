package config

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/DataDog/datadog-go/statsd"
	jwtmiddleware "github.com/auth0/go-jwt-middleware"
	jwt "github.com/form3tech-oss/jwt-go"
	"github.com/gohttp/pprof"
	negronilogrus "github.com/meatballhat/negroni-logrus"
	"github.com/openflagr/flagr/pkg/util"
	"github.com/phyber/negroni-gzip/gzip"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/cors"
	"github.com/sirupsen/logrus"
	"github.com/urfave/negroni"
	negroninewrelic "github.com/yadvendar/negroni-newrelic-go-agent"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"
)

// ServerShutdown is a callback function that will be called when
// we tear down the flagr server
func ServerShutdown() {
	if Config.StatsdEnabled && Config.StatsdAPMEnabled {
		tracer.Stop()
	}
}

// SetupGlobalMiddleware setup the global middleware
func SetupGlobalMiddleware(handler http.Handler) http.Handler {
	n := negroni.New()

	if Config.MiddlewareGzipEnabled {
		n.Use(gzip.Gzip(gzip.DefaultCompression))
	}

	if Config.MiddlewareVerboseLoggerEnabled {
		middleware := negronilogrus.NewMiddlewareFromLogger(logrus.StandardLogger(), "flagr")

		for _, u := range Config.MiddlewareVerboseLoggerExcludeURLs {
			middleware.ExcludeURL(u)
		}

		n.Use(middleware)
	}

	if Config.StatsdEnabled {
		n.Use(&statsdMiddleware{StatsdClient: Global.StatsdClient})

		if Config.StatsdAPMEnabled {
			tracer.Start(
				tracer.WithAgentAddr(fmt.Sprintf("%s:%s", Config.StatsdHost, Config.StatsdAPMPort)),
				tracer.WithServiceName(Config.StatsdAPMServiceName),
			)
		}
	}

	if Config.PrometheusEnabled {
		n.Use(&prometheusMiddleware{
			counter:   Global.Prometheus.RequestCounter,
			latencies: Global.Prometheus.RequestHistogram,
		})
	}

	if Config.NewRelicEnabled {
		n.Use(&negroninewrelic.Newrelic{Application: &Global.NewrelicApp})
	}

	if Config.CORSEnabled {
		n.Use(cors.New(cors.Options{
			AllowedOrigins:   Config.CORSAllowedOrigins,
			AllowedHeaders:   Config.CORSAllowedHeaders,
			ExposedHeaders:   Config.CORSExposedHeaders,
			AllowedMethods:   Config.CORSAllowedMethods,
			AllowCredentials: Config.CORSAllowCredentials,
			MaxAge:           Config.CORSMaxAge,
		}))
	}

	// Before JWT/basic whitelist and evalOnlyDeny: a ".." path must not
	// skip a prefix check and then get Clean()'d into a real route.
	n.Use(negroni.HandlerFunc(rejectDotDotPath))

	if Config.JWTAuthEnabled {
		n.Use(setupJWTAuthMiddleware())
	}

	if Config.BasicAuthEnabled {
		n.Use(setupBasicAuthMiddleware())
	}

	if Config.UIEnabled {
		n.Use(&negroni.Static{
			Dir:       http.Dir("./browser/flagr-ui/dist/"),
			Prefix:    Config.WebPrefix,
			IndexFile: "index.html",
		})
	}

	n.Use(setupRecoveryMiddleware())

	// Deny sits inside StripPrefix so it matches the API path the swagger
	// router sees. ".." never reaches here (rejectDotDotPath).
	if Config.EvalOnlyMode {
		handler = newEvalOnlyDeny(handler)
	}
	if Config.WebPrefix != "" {
		handler = http.StripPrefix(Config.WebPrefix, handler)
	}

	if Config.PProfEnabled {
		n.UseHandler(pprof.New()(handler))
	} else {
		n.UseHandler(handler)
	}

	return n
}

type recoveryLogger struct{}

func (r *recoveryLogger) Printf(format string, v ...any) {
	logrus.Errorf(format, v...)
}

func (r *recoveryLogger) Println(v ...any) {
	logrus.Errorln(v...)
}

func setupRecoveryMiddleware() *negroni.Recovery {
	r := negroni.NewRecovery()
	r.Logger = &recoveryLogger{}
	return r
}

// setupJWTAuthMiddleware builds the JWT auth middleware from the env
// config. It is only called when JWT auth is enabled, and it fails
// closed: a misconfiguration that would leave a forgeable validation
// key (empty HMAC secret, unparsable RS256 key, unknown signing
// method) refuses to start instead of serving.
func setupJWTAuthMiddleware() *jwtAuth {
	signingMethod, validationKey, err := jwtSigningKey(
		Config.JWTAuthSigningMethod, Config.JWTAuthSecret)
	if err != nil {
		logrus.Fatalf("refusing to start with invalid JWT auth configuration: %v", err)
	}

	return &jwtAuth{
		PrefixWhitelistPaths: Config.JWTAuthPrefixWhitelistPaths,
		ExactWhitelistPaths:  Config.JWTAuthExactWhitelistPaths,
		JWTMiddleware: jwtmiddleware.New(jwtmiddleware.Options{
			ValidationKeyGetter: func(*jwt.Token) (any, error) {
				return validationKey, nil
			},
			SigningMethod: signingMethod,
			Extractor: jwtmiddleware.FromFirst(
				jwtCookieExtractor,
				jwtmiddleware.FromAuthHeader,
			),
			UserProperty: Config.JWTAuthUserProperty,
			Debug:        Config.JWTAuthDebug,
			ErrorHandler: jwtErrorHandler,
		}),
	}
}

// jwtSigningKey resolves the configured signing method and secret into
// the method and validation key used to verify tokens. It returns an
// error for any configuration that would fail open; in particular an
// unknown (or empty) method is an error, never a silent fallback.
func jwtSigningKey(method, secret string) (jwt.SigningMethod, any, error) {
	switch method {
	case "HS256", "HS512":
		if secret == "" {
			return nil, nil, fmt.Errorf(
				"FLAGR_JWT_AUTH_SECRET is empty for signing method %s; "+
					"set FLAGR_JWT_AUTH_SECRET or disable JWT auth", method)
		}
		if method == "HS256" {
			return jwt.SigningMethodHS256, []byte(secret), nil
		}
		return jwt.SigningMethodHS512, []byte(secret), nil
	case "RS256":
		key, err := jwt.ParseRSAPublicKeyFromPEM([]byte(secret))
		if err != nil {
			return nil, nil, fmt.Errorf(
				"FLAGR_JWT_AUTH_SECRET is not a valid RSA public key PEM "+
					"for signing method RS256: %w", err)
		}
		return jwt.SigningMethodRS256, key, nil
	default:
		return nil, nil, fmt.Errorf(
			"FLAGR_JWT_AUTH_SIGNING_METHOD=%q is not supported; "+
				"set it to HS256, HS512, or RS256", method)
	}
}

// jwtCookieExtractor reads the token from the configured cookie. A
// missing cookie is not an error: FromFirst falls through to the
// Authorization header extractor.
func jwtCookieExtractor(r *http.Request) (string, error) {
	cookie, err := r.Cookie(Config.JWTAuthCookieTokenName)
	if err != nil {
		return "", nil
	}
	return cookie.Value, nil
}

func jwtErrorHandler(w http.ResponseWriter, r *http.Request, _ string) {
	if Config.JWTAuthNoTokenStatusCode == http.StatusTemporaryRedirect {
		http.Redirect(w, r, Config.JWTAuthNoTokenRedirectURL, http.StatusTemporaryRedirect)
		return
	}
	w.Header().Set("WWW-Authenticate",
		fmt.Sprintf(`Bearer realm="%s"`, Config.JWTAuthNoTokenRedirectURL))
	http.Error(w, "Not authorized", http.StatusUnauthorized)
}

type jwtAuth struct {
	PrefixWhitelistPaths []string
	ExactWhitelistPaths  []string
	JWTMiddleware        *jwtmiddleware.JWTMiddleware
}

func (a *jwtAuth) whitelist(req *http.Request) bool {
	path := req.URL.Path

	// If we set to 401 unauthorized, let the client handles the 401 itself
	if Config.JWTAuthNoTokenStatusCode == http.StatusUnauthorized {
		if slices.Contains(a.ExactWhitelistPaths, path) {
			return true
		}
	}

	return hasWhitelistedPrefix(a.PrefixWhitelistPaths, path)
}

// hasWhitelistedPrefix reports whether path falls under any non-empty
// whitelist prefix.
func hasWhitelistedPrefix(prefixes []string, path string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		return prefix != "" && util.HasSafePrefix(path, prefix)
	})
}

func (a *jwtAuth) ServeHTTP(w http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	if a.whitelist(req) {
		next(w, req)
		return
	}
	a.JWTMiddleware.HandlerWithNext(w, req, next)
}

// setupBasicAuthMiddleware builds the basic auth middleware from the
// env config. It is only called when basic auth is enabled, and it
// fails closed: empty credentials would accept a request sending ":"
// (empty username and password), so it refuses to start instead.
func setupBasicAuthMiddleware() *basicAuth {
	if err := validateBasicAuthConfig(
		Config.BasicAuthUsername, Config.BasicAuthPassword); err != nil {
		logrus.Fatalf("refusing to start with invalid basic auth configuration: %v", err)
	}

	return &basicAuth{
		Username:             []byte(Config.BasicAuthUsername),
		Password:             []byte(Config.BasicAuthPassword),
		PrefixWhitelistPaths: Config.BasicAuthPrefixWhitelistPaths,
		ExactWhitelistPaths:  Config.BasicAuthExactWhitelistPaths,
	}
}

// validateBasicAuthConfig rejects empty basic auth credentials, which
// would otherwise be matchable by sending ":".
func validateBasicAuthConfig(username, password string) error {
	if username == "" || password == "" {
		return errors.New(
			"FLAGR_BASIC_AUTH_USERNAME and/or FLAGR_BASIC_AUTH_PASSWORD " +
				"is empty; set both or disable basic auth")
	}
	return nil
}

type basicAuth struct {
	Username             []byte
	Password             []byte
	PrefixWhitelistPaths []string
	ExactWhitelistPaths  []string
}

func (a *basicAuth) whitelist(req *http.Request) bool {
	path := req.URL.Path

	if slices.Contains(a.ExactWhitelistPaths, path) {
		return true
	}

	return hasWhitelistedPrefix(a.PrefixWhitelistPaths, path)
}

func (a *basicAuth) ServeHTTP(w http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	if a.whitelist(req) {
		next(w, req)
		return
	}

	username, password, ok := req.BasicAuth()
	usernameMatch := subtle.ConstantTimeCompare(a.Username, []byte(username)) == 1
	passwordMatch := subtle.ConstantTimeCompare(a.Password, []byte(password)) == 1
	if !ok || !usernameMatch || !passwordMatch {
		w.Header().Set("WWW-Authenticate", `Basic realm="you shall not pass"`)
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	next(w, req)
}

// rejectDotDotPath rejects any request whose path has a ".." segment
// (including %2e%2e / %252e%252e and backslash forms). That is a
// prefix-escape: JWT/basic whitelist and evalOnlyDeny match prefixes, and
// the router may Clean ".." into a real route. 401 matches the status JWT
// already used for unwhitelisted ".." paths.
func rejectDotDotPath(w http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	if requestHasDotDot(req) {
		http.Error(w, "invalid path", http.StatusUnauthorized)
		return
	}
	next(w, req)
}

func requestHasDotDot(req *http.Request) bool {
	if util.HasDotDot(req.URL.Path) {
		return true
	}
	// RawPath is the still-encoded form when it differs from Path (e.g. %2e%2e).
	if req.URL.RawPath != "" && util.HasDotDot(req.URL.RawPath) {
		return true
	}
	return false
}

// evalOnlyDeny rejects mutating requests to the flags API with 403 in
// eval-only mode. Every CRUD write endpoint lives under /api/v1/flags, so one
// method+prefix check covers them all; the JSON source stays the only write
// path. Evaluation POSTs live under /api/v1/evaluation and pass through.
//
// Installed inside StripPrefix so it sees the path the swagger router sees.
type evalOnlyDeny struct {
	next      http.Handler
	flagsPath string
	denyMsg   []byte
}

func newEvalOnlyDeny(next http.Handler) *evalOnlyDeny {
	return &evalOnlyDeny{
		next:      next,
		flagsPath: "/api/v1/flags",
		// Shape matches the swagger Error model ({"message": ...}).
		denyMsg: []byte(`{"message":"Flagr is running in read-only (eval-only) mode: ` +
			`flags are managed via the JSON source (FLAGR_DB_DBDRIVER=json_file/json_http), ` +
			`write APIs are disabled"}`),
	}
}

// isFlagsAPIPath reports whether p is a flags API path. Matching uses
// HasSafePrefix (same primitive as JWT/basic whitelist). ".." is already
// rejected by rejectDotDotPath; this only matches clean flags paths.
func (d *evalOnlyDeny) isFlagsAPIPath(p string) bool {
	// StripPrefix("/") and a trailing-slash WebPrefix leave the leftover
	// without a leading slash.
	if p != "" && p[0] != '/' {
		p = "/" + p
	}
	return util.HasSafePrefix(p, d.flagsPath)
}

func (d *evalOnlyDeny) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		d.next.ServeHTTP(w, req)
		return
	}
	if d.isFlagsAPIPath(req.URL.Path) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		w.Write(d.denyMsg)
		return
	}
	d.next.ServeHTTP(w, req)
}

type statsdMiddleware struct {
	StatsdClient *statsd.Client
}

func (s *statsdMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	defer func(start time.Time) {
		response := w.(negroni.ResponseWriter)
		status := strconv.Itoa(response.Status())
		duration := float64(time.Since(start)) / float64(time.Millisecond)
		tags := []string{
			"status:" + status,
			"path:" + r.RequestURI,
			"method:" + r.Method,
		}

		s.StatsdClient.Incr("http.requests.count", tags, 1)
		s.StatsdClient.TimeInMilliseconds("http.requests.duration", duration, tags, 1)
	}(time.Now())

	next(w, r)
}

type prometheusMiddleware struct {
	counter   *prometheus.CounterVec
	latencies *prometheus.HistogramVec
}

func (p *prometheusMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	if r.URL.EscapedPath() == Global.Prometheus.ScrapePath {
		handler := promhttp.Handler()
		handler.ServeHTTP(w, r)
	} else {
		defer func(start time.Time) {
			response := w.(negroni.ResponseWriter)
			status := strconv.Itoa(response.Status())
			duration := float64(time.Since(start)) / float64(time.Second)

			p.counter.WithLabelValues(status, r.RequestURI, r.Method).Inc()
			if p.latencies != nil {
				p.latencies.WithLabelValues(status, r.RequestURI, r.Method).Observe(duration)
			}
		}(time.Now())
		next(w, r)
	}
}
