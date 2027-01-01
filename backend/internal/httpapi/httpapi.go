// Package httpapi holds the API's routes and handlers. The routes and types
// are generated from api/openapi.yaml; the handlers are here.
package httpapi

//go:generate go tool oapi-codegen -config ../../api/oapi-codegen.yaml ../../api/openapi.yaml

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/analysis"
	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/imagestore"
	"ttacommunity/backend/internal/runcache"
	"ttacommunity/backend/internal/store"
)

// Cache lifetimes, at Cloudflare and in browsers. A new run is new URLs, so nothing is
// purged; a run's answers last five minutes as they include player details edited between
// runs, and which run is current lasts a minute (docs/architecture.md#data-flow-for-ratings).
const (
	cacheRun     = "public, max-age=300"
	cacheCurrent = "public, max-age=60"
	cacheDay     = "public, max-age=86400"
	cacheNone    = "no-store"
)

// Requests records each answered request: its route pattern, status code and how long it took.
// Status 0 is an answer aborted after it started.
type Requests interface {
	Observe(route string, status int, took time.Duration)
}

// NewMux returns the API's handler with every route in the spec registered. Admin routes go through the admin gate
// and sign-in routes through their own (CORS for the site alone); with admins or signIns nil they refuse every
// request. Discord's endpoint, YouTube's hub's callback and Twitch's EventSub callback take only requests signed
// with their secrets, without CORS; each is a 404 with discord, hub or twitch nil, as the visit count is with visits
// nil. images is the image buckets set up here, by name. A panic answers 500. Every response carries an X-Request-Id, which a 500's body and log line repeat. Each
// request is reported to requests, timed by now, and logged when slower than slowRequest.
// Option configures optional dependencies on NewMux.
type Option func(*server)

// CGEStages reads the CGE stage a blitz edition's players come from afresh, before a player confirms their place:
// nothing for an edition linked to no CGE tournament, or read recently. An error means CGE did not answer.
type CGEStages interface {
	RefreshBlitzStage(ctx context.Context, slug, edition string, now time.Time) error
}

// WithCGEStages reads an edition's CGE stage with stages before a player confirms their place; without it, confirming
// goes by the last read of CGE.
func WithCGEStages(stages CGEStages) Option {
	return func(s *server) { s.cgeStages = stages }
}

// WithCardParser enables screenshot-based leader and wonder extraction.
func WithCardParser(p CardParser) Option {
	return func(s *server) { s.cardParser = p }
}

func NewMux(ratings Ratings, admins Admins, signIns SignIns, discord DiscordApp, hub MovieHub, twitch TwitchHub, visits Visits, images map[ImageBucket]ImageStore, log *slog.Logger, requests Requests, now func() time.Time, opts ...Option) http.Handler {
	return muxWith(features.All, ratings, admins, signIns, discord, hub, twitch, visits, images, log, requests, now, opts...)
}

// muxWith is NewMux with the features admin can hide given.
func muxWith(list []features.Feature, ratings Ratings, admins Admins, signIns SignIns, discord DiscordApp, hub MovieHub, twitch TwitchHub, visits Visits, images map[ImageBucket]ImageStore, log *slog.Logger, requests Requests, now func() time.Time, opts ...Option) http.Handler {
	mux := routes()
	handlers := bound{}
	registerRoutes(handlers, list, ratings, admins, signIns, discord, hub, twitch, visits, images, log, now, opts...)
	shown := featureGate(mux, mux, list, ratings, signIns, now, log)
	// limitBodies needs the server's own writer, so it sits outside observe's.
	public := routeDiscord(routeSignIns(publicCORS(shown), signInGate(shown, signIns, now, log)), discordGate(mux, discord, log))
	public = routeMovieHub(public, movieHubGate(mux, hub, log))
	public = routeTwitch(public, twitchGate(mux, twitch, now, log))
	routed := recoverPanics(routeAdmin(public, adminGate(mux, admins, log)), mux, log)
	return handlers.bind(withRequestID(withDeadline(limitBodies(observe(routed, mux, requests, now, log)), requestDeadline)))
}

// bound is one API's handler for each route's pattern. It is the router the generated code registers them on.
type bound map[string]http.HandlerFunc

func (b bound) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) { b[pattern] = h }

// ServeHTTP is never called: requests are routed by routes.
func (b bound) ServeHTTP(http.ResponseWriter, *http.Request) {}

type boundKey struct{}

// bind puts the handlers in each request's context, where routes finds the one to answer with.
func (b bound) bind(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), boundKey{}, b)))
	})
}

// routes is the mux of every route's pattern, made once and shared by every handler NewMux returns: a request is
// answered by what its own handler bound to the pattern it matches. Registering the patterns takes milliseconds,
// which the tests, making a handler for each request, would pay each time.
var routes = sync.OnceValue(func() *http.ServeMux {
	patterns := bound{}
	registerRoutes(patterns, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	mux := http.NewServeMux()
	for pattern := range patterns {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			r.Context().Value(boundKey{}).(bound)[pattern](w, r)
		})
	}
	return mux
})

// slowRequest is how long an answer may take before it is logged as slow.
const slowRequest = time.Second

// observe reports each request to requests by the route mux matches and its status (0 when the
// answer was aborted), and logs one that took slowRequest or longer.
func observe(next http.Handler, mux *http.ServeMux, requests Requests, now func() time.Time, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		aborted := true
		defer func() {
			took := now().Sub(start)
			route := routeOf(mux, r)
			status := sw.status
			if aborted {
				status = 0
			}
			requests.Observe(route, status, took)
			if took >= slowRequest {
				log.Warn("slow request", "route", route, "status", status, "took_ms", took.Milliseconds(), "request_id", requestID(r.Context()))
			}
		}()
		next.ServeHTTP(sw, r)
		aborted = false
	})
}

// statusWriter remembers the status code a handler answers with: 200 unless it writes another first.
type statusWriter struct {
	http.ResponseWriter
	status  int
	written bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.written {
		w.status, w.written = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(b)
}

// started reports whether the answer's status has gone out, after which it cannot change.
func (w *statusWriter) started() bool {
	return w.written
}

// Unwrap lets http.ResponseController reach the server's writer.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func registerRoutes(router ServeMux, list []features.Feature, ratings Ratings, admins Admins, signIns SignIns, discord DiscordApp, hub MovieHub, twitch TwitchHub, visits Visits, images map[ImageBucket]ImageStore, log *slog.Logger, now func() time.Time, opts ...Option) {
	srv := &server{features: list, ratings: ratings, admins: admins, signIns: signIns, discord: discord, movieHub: hub, twitch: twitch, visits: visits, images: images, log: log, agreement: runcache.New[Format, analysis.Agreement](), now: now,
		exchanges: newLimiter(exchangesPerVisitor, time.Minute), cgeExchanges: newLimiter(cgeExchangesPerMinute, time.Minute)}
	for _, opt := range opts {
		opt(srv)
	}
	strict := NewStrictHandlerWithOptions(srv, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: internalError(log),
	})
	HandlerWithOptions(strict, StdHTTPServerOptions{BaseRouter: router, ErrorHandlerFunc: badRequest})
}

// publicCORS lets any site read the public API, without credentials. The sign-in
// routes have their own gate, which allows the site alone, with credentials.
func publicCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		next.ServeHTTP(w, r)
	})
}

// recoverPanics answers a handler's panic with a 500 and logs it by the route mux matches, with its
// stack. Left to net/http, the panic is logged as plain text with the client's IP.
// http.ErrAbortHandler is re-panicked, so net/http still aborts the response.
func recoverPanics(next http.Handler, mux *http.ServeMux, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == http.ErrAbortHandler {
				panic(v)
			}
			if v != nil {
				// The value's type only: a database error's text can carry its host and user.
				log.Error("handler panicked", "route", routeOf(mux, r), "request_id", requestID(r.Context()), "panic", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
				serverError(w, r)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// routeOf returns the pattern mux matches r with, or "unrouted" when none does (an unknown path or
// method). Unlike r.Pattern, it holds outside the mux and on a request a middleware has copied.
func routeOf(mux *http.ServeMux, r *http.Request) string {
	if _, route := mux.Handler(r); route != "" {
		return route
	}
	return "unrouted"
}

type requestIDKey struct{}

// withRequestID gives each request a random id, in its context and the X-Request-Id response header.
// A client's own X-Request-Id is ignored: it would put text anyone chooses in the log.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 8)
		_, _ = rand.Read(b) // never fails: crypto/rand crashes the program instead
		id := hex.EncodeToString(b)
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// requestID returns the id withRequestID gave the request, or "" without one.
func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// requestDeadline cancels a request's work, its queries included. It is under
// the server's WriteTimeout, so a handler sees the cancel while it can still answer.
// cardsParseDeadline gives the admin screenshot parser room for an upstream vision call + fallback.
const (
	requestDeadline    = 25 * time.Second
	cardsParseDeadline = 55 * time.Second
)

// withDeadline gives each request's context a deadline d away, or keeps an
// earlier one.
func withDeadline(next http.Handler, d time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := d
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cards/parse") {
			limit = cardsParseDeadline
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit + 5*time.Second))
		}
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// maxBody is the most any request body may hold. The largest body a route
// takes, a tournament's settings, is tens of kilobytes at most.
const maxBody = 1 << 20

// limitBodies stops reading a request body past maxBody, or just past an image's largest for an upload. GETs
// carry no body, so they are limited too rather than branched on.
func limitBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxBody)
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, adminImagesPrefix) {
			limit = imagestore.MaxSize + 1
		} else if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cards/parse") {
			limit = 7 << 20
		} else if r.Method == http.MethodPost && r.URL.Path == "/v1/admin/game-cards/import" {
			limit = 16 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// badRequest answers a parameter the generated code could not parse, naming
// the parameter but never echoing its value.
func badRequest(w http.ResponseWriter, _ *http.Request, err error) {
	msg := "bad request"
	var invalid *InvalidParamFormatError
	var required *RequiredParamError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	case errors.As(err, &invalid):
		msg = "bad parameter: " + invalid.ParamName
	case errors.As(err, &required):
		msg = "missing parameter: " + required.ParamName
	}
	writeError(w, http.StatusBadRequest, msg)
}

// internalError logs what failed, by route, and answers with a fixed message:
// a database error can carry hosts and user names. Text the database cannot hold (a NUL byte,
// bytes that are not UTF-8) is the request's fault: a 400, and no log line anyone could fill.
func internalError(log *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		if store.BadText(err) {
			writeError(w, http.StatusBadRequest, "bad request")
			return
		}
		log.Error("request failed", "route", r.Pattern, "request_id", requestID(r.Context()), "err", err)
		serverError(w, r)
	}
}

// serverError answers 500 with a fixed message and the request's id, which the caller logs. An answer
// already started is aborted instead: an error written into it would end it as if it were whole.
func serverError(w http.ResponseWriter, r *http.Request) {
	if s, ok := w.(interface{ started() bool }); ok && s.started() {
		panic(http.ErrAbortHandler)
	}
	body := Error{Error: "internal error"}
	if id := requestID(r.Context()); id != "" {
		body.RequestId = &id
	}
	writeErrorBody(w, http.StatusInternalServerError, body)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeErrorBody(w, code, Error{Error: msg})
}

func writeErrorBody(w http.ResponseWriter, code int, body Error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", cacheNone)
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

type server struct {
	features   []features.Feature
	ratings    Ratings
	admins     Admins
	signIns    SignIns
	discord    DiscordApp
	movieHub   MovieHub
	twitch     TwitchHub
	visits     Visits
	images     map[ImageBucket]ImageStore
	cardParser CardParser
	cgeStages  CGEStages
	log        *slog.Logger
	agreement  *runcache.Cache[Format, analysis.Agreement]
	// now is the clock, for what depends on the time of the request (a time zone's offset today).
	now func() time.Time
	// exchanges limits each visitor's sign-in code exchanges, and cgeExchanges all of those with CGE (limit.go).
	exchanges, cgeExchanges *limiter
}

// GetHealthz reports that the process is up. It checks no dependency, so a
// database outage does not get the pod restarted.
func (s *server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	return GetHealthz200JSONResponse{Body: Health{Status: "ok"}, Headers: GetHealthz200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// robotsTxt keeps crawlers off the player routes, which every crawled player
// page calls several times; the site's pages stay crawlable.
const robotsTxt = "User-agent: *\nDisallow: /v1/runs/*/players/\n"

// GetRobotsTxt answers the rules for search crawlers.
func (s *server) GetRobotsTxt(context.Context, GetRobotsTxtRequestObject) (GetRobotsTxtResponseObject, error) {
	return GetRobotsTxt200TextResponse{Body: robotsTxt, Headers: GetRobotsTxt200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// GetReadyz reports whether the ratings database answers, without saying why
// it does not.
func (s *server) GetReadyz(ctx context.Context, _ GetReadyzRequestObject) (GetReadyzResponseObject, error) {
	if err := s.ratings.Ping(ctx); err != nil {
		s.log.Warn("not ready", "err", err)
		return GetReadyz503JSONResponse{
			Body:    Error{Error: "not ready"},
			Headers: GetReadyz503ResponseHeaders{CacheControl: cacheNone},
		}, nil
	}
	return GetReadyz200JSONResponse{
		Body:    Health{Status: "ok"},
		Headers: GetReadyz200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

// GetCurrentRun returns the published run the site shows now.
func (s *server) GetCurrentRun(ctx context.Context, req GetCurrentRunRequestObject) (GetCurrentRunResponseObject, error) {
	ranking := "community"
	if req.Params.Ranking != nil && *req.Params.Ranking != "" {
		ranking = *req.Params.Ranking
	}
	run, err := s.ratings.CurrentRun(ctx, ranking)
	if errors.Is(err, store.ErrRankingNotFound) {
		return GetCurrentRun404JSONResponse{notFound404(err.Error())}, nil
	}
	if errors.Is(err, store.ErrNoPublishedRun) {
		return GetCurrentRun503JSONResponse{NoPublishedRunJSONResponse{
			Body:    Error{Error: err.Error()},
			Headers: NoPublishedRunResponseHeaders{CacheControl: cacheNone},
		}}, nil
	}
	if err != nil {
		return nil, err
	}
	date := func(t *time.Time) *openapi_types.Date {
		if t == nil {
			return nil
		}
		return &openapi_types.Date{Time: *t}
	}
	return GetCurrentRun200JSONResponse{
		Body: Run{RunId: run.ID, PublishedAt: run.PublishedAt, EngineVersion: run.EngineVersion, FinishedAt: run.FinishedAt,
			Games: run.Games, Players: run.Players, FirstGame: date(run.FirstGame), LastGame: date(run.LastGame)},
		Headers: GetCurrentRun200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}
