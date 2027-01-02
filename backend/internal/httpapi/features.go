// The features admin can hide: the gate in front of their routes, who sees which, and admin's settings for them.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/store"
)

// FeatureReads reads who each feature is shown to, by its key; one never set is off.
type FeatureReads interface {
	FeatureSettings(ctx context.Context) (map[string]store.FeatureSetting, error)
}

// FeatureAdmin reads and sets who each feature is shown to.
type FeatureAdmin interface {
	FeatureReads
	SetFeature(ctx context.Context, key string, setting features.Setting, now time.Time) error
}

// featureGate answers 404 on a route of a feature hidden from the caller, and while its settings cannot be read. A
// feature shown to admins alone answers them to the site with their session cookie, and is never cached; one open
// to all is cached for a minute at most, so hiding it takes effect within one. A route carrying a part of a feature
// always answers, and tells its handler which of those features the caller sees (featureShown).
func featureGate(next http.Handler, mux *http.ServeMux, list []features.Feature, ratings FeatureReads, signIns SignIns, now func() time.Time, log *slog.Logger) http.Handler {
	byRoute, byPart := map[string]string{}, map[string][]string{}
	for _, f := range list {
		for _, route := range f.Routes {
			byRoute[route] = f.Key
		}
		for _, route := range f.Parts {
			byPart[route] = append(byPart[route], f.Key)
		}
	}
	if len(byRoute) == 0 && len(byPart) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := routeOf(mux, r)
		if keys, ok := byPart[route]; ok {
			withParts(next, w, r, keys, ratings, signIns, now(), log)
			return
		}
		key, ok := byRoute[route]
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		settings, err := ratings.FeatureSettings(r.Context())
		if err != nil {
			log.Error("reading the feature settings failed", "request_id", requestID(r.Context()), "err", err)
		}
		switch settings[key].Setting {
		case features.On:
			next.ServeHTTP(&cacheWriter{ResponseWriter: w, control: func(was string) string {
				if strings.HasPrefix(was, "public") {
					return cacheCurrent
				}
				return was
			}}, r)
			return
		case features.Admins:
			allowSession(w, r, signIns)
			if inAdmin(r, signIns, now(), log) {
				next.ServeHTTP(&cacheWriter{ResponseWriter: w, control: func(string) string { return cacheNone }}, r)
				return
			}
		}
		writeError(w, http.StatusNotFound, "not found")
	})
}

type shownPartsKey struct{}

// withParts answers a route carrying parts of the features keys, telling its handler which of them the caller
// sees. An answer with a part only admins see is theirs alone, never kept; every answer while only admins see one
// varies by the session cookie, so a browser never reuses another's.
func withParts(next http.Handler, w http.ResponseWriter, r *http.Request, keys []string, ratings FeatureReads, signIns SignIns, now time.Time, log *slog.Logger) {
	settings, err := ratings.FeatureSettings(r.Context())
	if err != nil {
		log.Error("reading the feature settings failed", "request_id", requestID(r.Context()), "err", err)
	}
	shown, private := map[string]bool{}, false
	for _, key := range keys {
		switch settings[key].Setting {
		case features.On:
			shown[key] = true
		case features.Admins:
			w.Header().Add("Vary", "Cookie")
			allowSession(w, r, signIns)
			if inAdmin(r, signIns, now, log) {
				shown[key], private = true, true
			}
		}
	}
	r = r.WithContext(context.WithValue(r.Context(), shownPartsKey{}, shown))
	if private {
		w = &cacheWriter{ResponseWriter: w, control: func(string) string { return cacheNone }}
	}
	next.ServeHTTP(w, r)
}

// featureShown reports whether the caller sees the feature key, on a route that carries a part of it.
func featureShown(ctx context.Context, key string) bool {
	shown, _ := ctx.Value(shownPartsKey{}).(map[string]bool)
	return shown[key]
}

// allowSession lets the site send its session cookie, for a feature only admins see.
func allowSession(w http.ResponseWriter, r *http.Request, signIns SignIns) {
	if signIns != nil && r.Header.Get("Origin") == signIns.SiteOrigin() {
		w.Header().Set("Access-Control-Allow-Origin", signIns.SiteOrigin())
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Add("Vary", "Origin")
	}
}

// inAdmin reports whether the request's session is an organiser's or above.
func inAdmin(r *http.Request, signIns SignIns, now time.Time, log *slog.Logger) bool {
	if a, ok := r.Context().Value(accountKey{}).(store.Account); ok {
		return store.AtLeast(a.AdminRole, store.RoleOrganiser)
	}
	c, err := r.Cookie(sessionCookie)
	if signIns == nil || err != nil || c.Value == "" {
		return false
	}
	a, err := signIns.Session(r.Context(), hashToken(c.Value), now)
	if err != nil && !errors.Is(err, store.ErrNoSession) {
		log.Error("reading a session failed", "request_id", requestID(r.Context()), "err", err)
	}
	return err == nil && store.AtLeast(a.AdminRole, store.RoleOrganiser)
}

// cacheWriter changes the answer's Cache-Control as it is sent, by control.
type cacheWriter struct {
	http.ResponseWriter
	control func(was string) string
}

func (w *cacheWriter) WriteHeader(code int) {
	w.Header().Set("Cache-Control", w.control(w.Header().Get("Cache-Control")))
	w.ResponseWriter.WriteHeader(code)
}

// started reports whether the answer has begun, as serverError asks.
func (w *cacheWriter) started() bool {
	s, ok := w.ResponseWriter.(interface{ started() bool })
	return ok && s.started()
}

// Unwrap lets http.ResponseController reach the server's writer.
func (w *cacheWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// featuresSet returns the keys of the features with that setting, in admin's order.
func (s *server) featuresSet(ctx context.Context, want features.Setting) ([]string, error) {
	settings, err := s.ratings.FeatureSettings(ctx)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	for _, f := range s.features {
		if settings[f.Key].Setting == want {
			keys = append(keys, f.Key)
		}
	}
	return keys, nil
}

// GetFeatures returns the features open to everyone.
func (s *server) GetFeatures(ctx context.Context, _ GetFeaturesRequestObject) (GetFeaturesResponseObject, error) {
	keys, err := s.featuresSet(ctx, features.On)
	if err != nil {
		return nil, err
	}
	return GetFeatures200JSONResponse{Body: Features{Features: keys}, Headers: GetFeatures200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

const onlyAdminsFeatures = "only admins turn features on and off"

// GetAdminFeatures lists the features admin can hide, one never set as off.
func (s *server) GetAdminFeatures(ctx context.Context, _ GetAdminFeaturesRequestObject) (GetAdminFeaturesResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetAdminFeatures403JSONResponse{forbidden(onlyAdminsFeatures)}, nil
	}
	settings, err := s.admins.FeatureSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminFeature, len(s.features))
	for i, f := range s.features {
		out[i] = AdminFeature{Feature: f.Key, Name: f.Name, About: f.About, Setting: FeatureSetting(features.Off)}
		if set, ok := settings[f.Key]; ok {
			out[i].Setting, out[i].ChangedAt = FeatureSetting(set.Setting), &set.ChangedAt
		}
	}
	return GetAdminFeatures200JSONResponse{Body: out, Headers: GetAdminFeatures200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// PutAdminFeature sets who a feature is shown to.
func (s *server) PutAdminFeature(ctx context.Context, req PutAdminFeatureRequestObject) (PutAdminFeatureResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminFeature403JSONResponse{forbidden(onlyAdminsFeatures)}, nil
	}
	if !slices.ContainsFunc(s.features, func(f features.Feature) bool { return f.Key == req.Feature }) {
		return PutAdminFeature404JSONResponse{notFound404("no such feature")}, nil
	}
	if req.Body == nil || !req.Body.Setting.Valid() {
		return PutAdminFeature400JSONResponse{badRequest400("setting: off, admins or on")}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetFeature(ctx, req.Feature, features.Setting(req.Body.Setting), s.now()); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "feature.set", req.Feature, req.Body)
	})
	if err != nil {
		return nil, err
	}
	return PutAdminFeature204Response{}, nil
}
