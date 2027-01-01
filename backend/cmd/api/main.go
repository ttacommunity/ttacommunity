// Command api serves the ttacommunity JSON API.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/access"
	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/cardvision"
	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/discord"
	"ttacommunity/backend/internal/discordbot"
	"ttacommunity/backend/internal/discordcommands"
	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/httpapi"
	"ttacommunity/backend/internal/messages"
	"ttacommunity/backend/internal/metrics"
	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/notify"
	"ttacommunity/backend/internal/openid"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// migrate applies the ratings migrations as url's login, the database's owner.
func migrate(ctx context.Context, url string) error {
	if url == "" {
		return errors.New("RATINGS_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("opening the ratings database: %w", err)
	}
	defer pool.Close()
	if err := store.WaitForDatabase(ctx, pool); err != nil {
		return err
	}
	return store.MigrateRatings(ctx, pool)
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// The api pod's init container runs -migrate first, so a deploy applies its own migrations.
	migrateOnly := flag.Bool("migrate", false, "apply the ratings migrations as RATINGS_DATABASE_URL's login, then exit")
	flag.Parse()
	if *migrateOnly {
		if err := migrate(context.Background(), os.Getenv("RATINGS_DATABASE_URL")); err != nil {
			log.Error("migrating the ratings database failed", "err", err)
			os.Exit(1)
		}
		log.Info("ratings migrations applied")
		return
	}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	readURL := os.Getenv("RATINGS_READ_DATABASE_URL")
	if readURL == "" {
		log.Error("RATINGS_READ_DATABASE_URL is not set: refusing to start")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := store.OpenPool(ctx, readURL)
	if err != nil {
		log.Error("opening the ratings read pool failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	reg := metrics.New()
	reg.AddPool("ratings_read", pool)
	ratings := store.NewRatingsReader(pool)
	if err := ratings.CheckReadOnly(ctx); err != nil {
		log.Error("refusing to start: the ratings read role must be read-only", "err", err)
		os.Exit(1)
	}

	admins, adminPool, err := openAdmin(ctx, addr)
	if err != nil {
		log.Error("refusing to start: admin is not set up", "err", err)
		os.Exit(1)
	}
	defer adminPool.Close()
	reg.AddPool("ratings_admin", adminPool)
	if os.Getenv("ADMIN_DEV_USER") != "" {
		log.Warn("admin sign-in is bypassed for local development (ADMIN_DEV_USER)")
	}

	signIns, playerPool, err := openSignIns(ctx, os.Getenv)
	if err != nil {
		log.Error("refusing to start: player sign-in is not set up", "err", err)
		os.Exit(1)
	}
	defer playerPool.Close()
	reg.AddPool("ratings_player", playerPool)
	pushSender, err := openWebPush(os.Getenv, signIns.SupportAddress())
	if err != nil {
		log.Error("refusing to start: push notifications are half set up", "err", err)
		os.Exit(1)
	}
	if pushSender != nil {
		signIns.pushKey = pushSender.PublicKey()
		signIns.push = pushSender
		signIns.pushLimiter = newPulseTestDMLimiter(30 * time.Second)
	}
	pulseGames, err := openPulseCGE(os.Getenv)
	if err != nil {
		log.Error("refusing to start: Pulse's games are half set up", "err", err)
		os.Exit(1)
	}
	if os.Getenv("PULSE_DEV_MOCK") == "1" {
		log.Warn("Pulse's games are a stand-in for local development (PULSE_DEV_MOCK)")
	}
	signIns.pulseGames = pulseGames != nil
	var pulseDM pulseDMBot
	if dmBot, ok := admins.bot.(pulseDMBot); ok {
		pulseDM = dmBot
		signIns.pulseDM = dmBot
		signIns.dmLimiter = newPulseTestDMLimiter(30 * time.Second)
	}
	if server, ok := admins.bot.(discordServer); ok {
		kept := newKeptServer(server, time.Now)
		signIns.officialServer = kept
		go func() { _, _, _ = kept.InviteServer(ctx, officialDiscordInvite) }() // fetched now, so a first look asks Discord once
	}
	go sendNotifications(ctx, admins.AdminStore, ratings, admins.poster, admins.bot, admins.origin, signIns.SiteOrigin(), log)
	go runPulseLoop(ctx, admins.AdminStore, pulseGames, pulseDM, pushSender, signIns.SiteOrigin(), log)
	go runNewsPushLoop(ctx, admins.AdminStore, pushSender, log)
	go runBlitzGames(ctx, admins.AdminStore, pulseGames, pulseDM, pushSender, signIns.SiteOrigin(), log)
	go runBlitzTimeNotices(ctx, admins.AdminStore, signIns.email.send, pulseDM, pushSender, signIns.SiteOrigin(), os.Getenv("API_ORIGIN"), log)
	if os.Getenv("EMAIL_DEV_MAIL") != "" {
		log.Warn("email sign-in prints its links for local development (EMAIL_DEV_MAIL)")
	}
	if os.Getenv("DISCORD_DEV_USER") != "" {
		log.Warn("Discord sign-in is a stand-in for local development (DISCORD_DEV_USER)")
	}
	if os.Getenv("MICROSOFT_DEV_USER") != "" {
		log.Warn("Microsoft sign-in is a stand-in for local development (MICROSOFT_DEV_USER)")
	}
	if os.Getenv("GOOGLE_DEV_USER") != "" {
		log.Warn("Google sign-in is a stand-in for local development (GOOGLE_DEV_USER)")
	}
	if os.Getenv("CGE_DEV_USER") != "" {
		log.Warn("CGE is a stand-in for local development (CGE_DEV_USER)")
	}
	discord, err := openDiscord(os.Getenv, signIns.PlayerStore, signIns.SiteOrigin())
	if err != nil {
		log.Error("refusing to start: the Discord bot is not set up", "err", err)
		os.Exit(1)
	}
	if discord != nil {
		log.Info("the Discord bot's endpoint is on")
		go registerCommands(ctx, os.Getenv, &http.Client{Timeout: 30 * time.Second}, discordcommands.API, admins.RecordCommandsRegistered, time.Now, log)
	}
	admins.youtube = openYouTube(os.Getenv)
	if admins.youtube == nil {
		log.Info("admin takes YouTube channels only by id: YOUTUBE_API_KEY is not set")
	}
	tagger := openTagger(os.Getenv, admins.AdminStore, admins.youtube)
	if tagger == nil {
		log.Info("pushed Movies videos are not tagged: GEMINI_API_KEY, the admin login or YOUTUBE_API_KEY is not set")
	}
	frames, err := openFrames(os.Getenv, enginejob.InCluster)
	if err != nil {
		log.Error("refusing to start: the Movies frames job cannot be started", "err", err)
		os.Exit(1)
	}
	hub, err := openMovieHub(os.Getenv, signIns.PlayerStore, ratings, admins.youtube, tagger, frames, log)
	if err != nil {
		log.Error("refusing to start: the Movies hub callback is not set up", "err", err)
		os.Exit(1)
	}
	if hub == nil {
		log.Info("the Movies hub callback is off: MOVIES_HUB_SECRET is not set")
	} else {
		go watchYouTubeStreams(ctx, admins.AdminStore, admins.youtube, log)
	}
	tw, err := openTwitch(os.Getenv, admins.AdminStore)
	if err != nil {
		log.Error("refusing to start: Twitch is not set up", "err", err)
		os.Exit(1)
	}
	admins.twitch = tw
	var twitchHub httpapi.TwitchHub
	if tw.hub != nil {
		twitchHub = tw.hub
		log.Info("Twitch's EventSub callback is on")
	} else {
		log.Info("Twitch is off: TWITCH_CLIENT_ID, TWITCH_CLIENT_SECRET and TWITCH_EVENTSUB_SECRET are not set")
	}
	visits, err := openVisits(ctx, os.Getenv, signIns.SiteOrigin(), log)
	if err != nil {
		log.Error("refusing to start: counting visits is not set up", "err", err)
		os.Exit(1)
	}
	images, err := openImages(os.Getenv)
	if err != nil {
		log.Error("refusing to start: the image buckets are not set up", "err", err)
		os.Exit(1)
	}
	if len(images) == 0 {
		log.Info("images are off: R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and ASSETS_BUCKET are not set")
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Error("listen failed", "addr", addr, "err", err)
		os.Exit(1)
	}
	log.Info("api listening", "addr", ln.Addr().String())
	serveMetrics(ctx, os.Getenv("METRICS_ADDR"), reg, log)
	go httpapi.FinishDeletes(ctx, admins, log)
	parser := cardvision.New(cardsGemini(os.Getenv))
	opts := []httpapi.Option{httpapi.WithCardParser(parser)}
	stages, err := openBlitzStages(os.Getenv, admins.AdminStore)
	if err != nil {
		log.Error("confirming blitz places", "err", err)
		os.Exit(1)
	}
	if stages != nil {
		opts = append(opts, httpapi.WithCGEStages(stages))
	} else {
		log.Info("confirming a blitz place goes by the daily read of CGE: CGE_CLIENT_ID and CGE_CLIENT_SECRET are not set")
	}
	if err := httpapi.Serve(ctx, ln, httpapi.NewMux(ratings, admins, signIns, discord, hub, twitchHub, visits, images, log, reg, time.Now, opts...), log); err != nil {
		log.Error("api stopped", "err", err)
		os.Exit(1)
	}
	log.Info("api stopped cleanly")
}

// serveMetrics serves reg at GET /metrics on addr, a listener of its own that the tunnel never reaches,
// until ctx ends. With addr empty, metrics are kept but not served.
func serveMetrics(ctx context.Context, addr string, reg *metrics.Registry, log *slog.Logger) {
	if addr == "" {
		log.Info("metrics are not served: METRICS_ADDR is not set")
		return
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Error("metrics listen failed", "addr", addr, "err", err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", reg.Handler())
	log.Info("metrics listening", "addr", ln.Addr().String())
	go func() {
		if err := httpapi.Serve(ctx, ln, mux, log); err != nil {
			log.Error("metrics stopped", "err", err)
		}
	}()
}

// adminDeps verifies admin requests' Access tokens, reads admins through the admin login, starts runs, and posts
// notifications.
type adminDeps struct {
	*access.Verifier
	*store.AdminStore
	origin  string
	starter *enginejob.Starter
	poster  *notify.Discord
	// bot is the Discord bot, which makes blitz games' threads; nil without DISCORD_BOT_TOKEN.
	bot     threadBot
	youtube *movies.YouTube
	// movieStarter starts Movies Jobs; nil without MOVIES_CRONJOB.
	movieStarter *enginejob.Starter
	// syncStarter starts syncs with CGE's API; nil without SYNC_CRONJOB.
	syncStarter *enginejob.Starter
	// appID is the Discord application's id, DISCORD_APP_ID; "" when none is set up.
	appID string
	// twitch is Twitch as set up here; zero when it is not.
	twitch twitchSetup
	// roles is the Discord server whose roles let people into admin; nil when only the list does.
	roles *adminroles.Roles
}

// ServerRoles is the Discord server whose roles let people into admin, or nil when only the list does.
func (d adminDeps) ServerRoles() httpapi.ServerRoles {
	if d.roles == nil {
		return nil
	}
	return d.roles
}

// DiscordAppID is the Discord application's id, or "" when none is set up here.
func (d adminDeps) DiscordAppID() string { return d.appID }

// AllowedOrigin is the admin site's origin, the only one a change may come from.
func (d adminDeps) AllowedOrigin() string { return d.origin }

// ResolveMovieChannel returns the channel id a channel's id, address or @handle names; a handle needs the
// Data API.
func (d adminDeps) ResolveMovieChannel(ctx context.Context, raw string) (string, error) {
	return d.youtube.ResolveChannel(ctx, raw)
}

// StartMovieJob starts the Movies job for channelID, or every channel when empty, or returns
// enginejob.ErrNotSetUp when MOVIES_CRONJOB is not set.
func (d adminDeps) StartMovieJob(ctx context.Context, channelID string) (string, error) {
	if d.movieStarter == nil {
		return "", enginejob.ErrNotSetUp
	}
	return startMovieJob(ctx, d.AdminStore, d.movieStarter, channelID)
}

// StartSync starts a sync with CGE's API as the CronJob runs it, or returns enginejob.ErrNotSetUp when
// SYNC_CRONJOB is not set.
func (d adminDeps) StartSync(ctx context.Context) (string, error) {
	if d.syncStarter == nil {
		return "", enginejob.ErrNotSetUp
	}
	return d.syncStarter.StartWith(ctx)
}

// StartSignUpsFetch starts a sync that reads only the sign-ups from CGE's API, of the tournament alone when it
// is not 0 and of its stage's players when that is not 0, or returns enginejob.ErrNotSetUp when SYNC_CRONJOB is
// not set.
func (d adminDeps) StartSignUpsFetch(ctx context.Context, tournament, stage int) (string, error) {
	if d.syncStarter == nil {
		return "", enginejob.ErrNotSetUp
	}
	return d.syncStarter.StartWith(ctx, signUpsArgs(tournament, stage)...)
}

// signUpsArgs are the sync's arguments that read the sign-ups: of every tournament, of one, or of one's stage.
func signUpsArgs(tournament, stage int) []string {
	args := []string{"-sign-ups"}
	if tournament != 0 {
		args = append(args, "-tournament", strconv.Itoa(tournament))
		if stage != 0 {
			args = append(args, "-stage", strconv.Itoa(stage))
		}
	}
	return args
}

// SyncGoing reports whether a sync's Job is unfinished, or returns enginejob.ErrNotSetUp when SYNC_CRONJOB is
// not set.
func (d adminDeps) SyncGoing(ctx context.Context) (bool, error) {
	if d.syncStarter == nil {
		return false, enginejob.ErrNotSetUp
	}
	return d.syncStarter.Going(ctx)
}

// MovieJobGoing reports whether a Movies Job is unfinished, or returns enginejob.ErrNotSetUp when MOVIES_CRONJOB
// is not set.
func (d adminDeps) MovieJobGoing(ctx context.Context) (bool, error) {
	if d.movieStarter == nil {
		return false, enginejob.ErrNotSetUp
	}
	return d.movieStarter.Going(ctx)
}

// Change runs fn in one transaction on the admin login, so a change and its audit commit together or not at all.
func (d adminDeps) Change(ctx context.Context, fn func(tx httpapi.Admins) error) error {
	return d.InTx(ctx, func(tx *store.AdminStore) error {
		d.AdminStore = tx
		return fn(d)
	})
}

// StartRun starts the engine now, on every ranking, or returns enginejob.ErrNotSetUp when ENGINE_CRONJOB is not set.
func (d adminDeps) StartRun(ctx context.Context) (string, error) {
	if d.starter == nil {
		return "", enginejob.ErrNotSetUp
	}
	return d.starter.Start(ctx)
}

// StopRun stops the engine's unfinished Jobs, or returns enginejob.ErrNotSetUp when ENGINE_CRONJOB is not set.
func (d adminDeps) StopRun(ctx context.Context) ([]string, error) {
	if d.starter == nil {
		return nil, enginejob.ErrNotSetUp
	}
	return d.starter.Stop(ctx)
}

// EngineGoing reports whether an engine Job is unfinished, or returns enginejob.ErrNotSetUp when ENGINE_CRONJOB is not set.
func (d adminDeps) EngineGoing(ctx context.Context) (bool, error) {
	if d.starter == nil {
		return false, enginejob.ErrNotSetUp
	}
	return d.starter.Going(ctx)
}

// openAdmin builds admin from ACCESS_TEAM, ACCESS_AUD, ADMIN_ORIGIN and RATINGS_ADMIN_DATABASE_URL. Any of them
// unset, or an admin login that can change more than admin edits, is an error: admin never starts open.
// ENGINE_CRONJOB, when set, names the CronJob admin starts runs from, in the pod's namespace.
// MOVIES_CRONJOB, when set, names the CronJob admin starts Movies jobs from, in the same namespace, and
// SYNC_CRONJOB the one it starts syncs with CGE's API from.
// ADMIN_DEV_USER, when set, bypasses Access for local development; addr must then be 127.0.0.1.
// The DISCORD_ROLES settings, when set, let people in by their role in a Discord server (openRoles).
// It returns admin and its pool, for the caller to close and report on.
func openAdmin(ctx context.Context, addr string) (adminDeps, *pgxpool.Pool, error) {
	team, aud, url := os.Getenv("ACCESS_TEAM"), os.Getenv("ACCESS_AUD"), os.Getenv("RATINGS_ADMIN_DATABASE_URL")
	if url == "" {
		return adminDeps{}, nil, errors.New("RATINGS_ADMIN_DATABASE_URL is not set")
	}
	origin := os.Getenv("ADMIN_ORIGIN")
	if !strings.HasPrefix(origin, "https://") && !strings.HasPrefix(origin, "http://127.0.0.1:") {
		return adminDeps{}, nil, errors.New("ADMIN_ORIGIN must be the admin site's https origin")
	}
	devUser := os.Getenv("ADMIN_DEV_USER")
	v, err := access.NewVerifier(access.Config{
		Team:         team,
		AUD:          aud,
		DevUser:      devUser,
		Origin:       origin,
		ListenAddr:   addr,
		InKubernetes: os.Getenv("KUBERNETES_SERVICE_HOST") != "",
	}, &http.Client{Timeout: 10 * time.Second}, time.Now)
	if err != nil {
		return adminDeps{}, nil, err
	}
	roles, err := openRoles(os.Getenv, &http.Client{Timeout: 5 * time.Second}, notify.DiscordAPI, time.Now)
	if err != nil {
		return adminDeps{}, nil, err
	}
	pool, err := store.OpenPool(ctx, url)
	if err != nil {
		return adminDeps{}, nil, errors.New("opening the admin pool failed")
	}
	a := store.NewAdminStore(pool)
	if err := a.CheckLimits(ctx); err != nil {
		pool.Close()
		return adminDeps{}, nil, err
	}
	var starter, movieStarter, syncStarter *enginejob.Starter
	if cj := os.Getenv("ENGINE_CRONJOB"); cj != "" {
		if starter, err = enginejob.InCluster(cj); err != nil {
			pool.Close()
			return adminDeps{}, nil, err
		}
	}
	if cj := os.Getenv("MOVIES_CRONJOB"); cj != "" {
		if movieStarter, err = enginejob.InCluster(cj); err != nil {
			pool.Close()
			return adminDeps{}, nil, err
		}
	}
	if cj := os.Getenv("SYNC_CRONJOB"); cj != "" {
		if syncStarter, err = enginejob.InCluster(cj); err != nil {
			pool.Close()
			return adminDeps{}, nil, err
		}
	}
	var bot threadBot
	if token := os.Getenv("DISCORD_BOT_TOKEN"); token != "" {
		bot = notify.NewBot(&http.Client{Timeout: 10 * time.Second}, notify.DiscordAPI, token)
	}
	return adminDeps{v, a, origin, starter, notify.NewDiscord(&http.Client{Timeout: 10 * time.Second}), bot, nil, movieStarter, syncStarter, os.Getenv("DISCORD_APP_ID"), twitchSetup{}, roles}, pool, nil
}

// discordSignIn starts and finishes sign-ins with Discord, or with devDiscord standing in for it.
type discordSignIn interface {
	AuthCodeURL(state, verifier string) string
	User(ctx context.Context, code, verifier string) (discord.User, error)
}

// openIDSignIn starts and finishes sign-ins with Microsoft or Google, or with devOpenID standing in for one.
type openIDSignIn interface {
	AuthCodeURL(state, verifier, nonce string) string
	User(ctx context.Context, code, verifier, nonce string) (openid.User, error)
}

// cgeSignIn starts and finishes connecting a CGE account, or with devCGE standing in for CGE.
type cgeSignIn interface {
	AuthCodeURL(state, verifier string) string
	Login(ctx context.Context, code, verifier string) (cge.Account, error)
}

// signInDeps signs players in with Discord, Microsoft or Google (openID holds those set up, by provider) or an
// emailed link, connects their CGE accounts (cge, nil when not set up), keeps their sessions through the player
// login, and knows the site.
type signInDeps struct {
	*store.PlayerStore
	discord discordSignIn
	openID  map[string]openIDSignIn
	cge     cgeSignIn
	email   emailSignIn
	site    string
	pushKey string
	// push sends test notifications, one a device every 30 seconds (pushLimiter); nil when push is off.
	push        *webpush.Sender
	pushLimiter *pulseTestDMLimiter
	// discord tells who is in the official TTA Discord; nil when the site has no bot.
	officialServer discordServer
	// pulseGames is whether Pulse has a games client here.
	pulseGames bool
	pulseDM    pulseDMBot
	dmLimiter  *pulseTestDMLimiter
}

// PushPublicKey returns the base64url VAPID applicationServerKey when Web Push is configured, or "" when disabled.
func (d signInDeps) PushPublicKey() string { return d.pushKey }

// SendPulseTestDiscordDM sends a rate-limited test ready-check DM to the signed-in player's linked Discord account.
func (d signInDeps) SendPulseTestDiscordDM(ctx context.Context, tokenHash []byte, now time.Time) error {
	if d.pulseDM == nil {
		return store.ErrPulseBotUnavailable
	}
	discordID, err := d.discordIDOf(ctx, tokenHash, now)
	if err != nil {
		return err
	}
	if discordID == "" {
		return store.ErrPulseNoDiscord
	}
	if d.dmLimiter != nil && !d.dmLimiter.Allow(discordID, now) {
		return store.ErrPulseTestCooldown
	}
	pulseURL := strings.TrimRight(d.site, "/") + "/pulse/"
	msg := fmt.Sprintf("⚡ **TTA Pulse Test Ping** — Your Discord ready-check DMs are working! When a slot enters ready-check with 2+ players queued, you'll be pinged here: %s", pulseURL)
	if err := d.pulseDM.SendDM(ctx, discordID, msg); err != nil {
		return fmt.Errorf("discord rejected the DM (make sure you share the TTA Community server with the bot and allow server DMs): %w", err)
	}
	return nil
}

// SendTestPush pushes a test notification to the signed-in member's own device at endpoint, refusing when push is off
// here, the device is not theirs, or it had a test within the cooldown.
func (d signInDeps) SendTestPush(ctx context.Context, tokenHash []byte, endpoint string, now time.Time) error {
	if d.push == nil {
		return store.ErrPushOff
	}
	device, found, err := d.MyPushDevice(ctx, tokenHash, endpoint, now)
	if err != nil {
		return err
	}
	if !found {
		return store.ErrPushNotYours
	}
	if !d.pushLimiter.Allow(endpoint, now) {
		return store.ErrPushTestCooldown
	}
	notice := pushNotice{Title: "Test notification", Body: "Notifications work on this device.", Tag: "test", URL: "/account/#notifications"}
	r := sendPush(ctx, d.push, nil, []store.PushDevice{device}, notice, 60)
	if r.Gone > 0 {
		return store.ErrPushNotYours
	}
	return r.Err
}

// discordIDOf returns the Discord account the session's member signs in with, or "" when they have none.
func (d signInDeps) discordIDOf(ctx context.Context, tokenHash []byte, now time.Time) (string, error) {
	k, err := d.KeptData(ctx, tokenHash, now)
	if err != nil {
		return "", err
	}
	for _, l := range k.Logins {
		if l.Provider == "discord" && l.Subject != "" {
			return l.Subject, nil
		}
	}
	return "", nil
}

// PulseDiscordStatus says where the session's member stands with the official TTA Discord, for ready-check messages.
func (d signInDeps) PulseDiscordStatus(ctx context.Context, tokenHash []byte, now time.Time) (store.DiscordStatus, error) {
	discordID, err := d.discordIDOf(ctx, tokenHash, now)
	if err != nil {
		return store.DiscordStatus{}, err
	}
	return discordStatus(ctx, d.officialServer, discordID), nil
}

// OpenIDReady reports whether signing in with provider is set up.
func (d signInDeps) OpenIDReady(provider string) bool { return d.openID[provider] != nil }

// OpenIDAuthURL is where a sign-in sends the browser to provider.
func (d signInDeps) OpenIDAuthURL(provider, state, verifier, nonce string) string {
	return d.openID[provider].AuthCodeURL(state, verifier, nonce)
}

// OpenIDUser finishes a sign-in with the code provider sent back.
func (d signInDeps) OpenIDUser(ctx context.Context, provider, code, verifier, nonce string) (openid.User, error) {
	return d.openID[provider].User(ctx, code, verifier, nonce)
}

// CGEReady reports whether connecting a CGE account is set up.
func (d signInDeps) CGEReady() bool { return d.cge != nil }

// PulseGames reports whether Pulse can make games here.
func (d signInDeps) PulseGames() bool { return d.pulseGames }

// CGEAuthURL is where connecting a CGE account sends the browser.
func (d signInDeps) CGEAuthURL(state, verifier string) string {
	return d.cge.AuthCodeURL(state, verifier)
}

// CGELogin finishes connecting with the code CGE sent back, and returns who signed in there.
func (d signInDeps) CGELogin(ctx context.Context, code, verifier string) (cge.Account, error) {
	return d.cge.Login(ctx, code, verifier)
}

// SupportAddress is where players write with trouble: EMAIL_SUPPORT, or "" when email sign-in is off.
func (d signInDeps) SupportAddress() string { return d.email.support }

// EmailReady reports whether signing in by email is set up.
func (d signInDeps) EmailReady() bool { return d.email.ready() }

// VerifyTurnstile checks the email form's Turnstile token.
func (d signInDeps) VerifyTurnstile(ctx context.Context, token string) error {
	return d.email.verify.Verify(ctx, token, "email-signin")
}

// SendSignInLink emails link to address, in lang.
func (d signInDeps) SendSignInLink(ctx context.Context, address, link string, lang messages.Lang) error {
	return d.email.send(ctx, signInMail(address, link, d.email.support, lang))
}

// SiteOrigin is the site's origin: the only one players' requests may come from, and where sign-in returns.
func (d signInDeps) SiteOrigin() string { return d.site }

// DiscordAuthURL is where a sign-in sends the browser to Discord.
func (d signInDeps) DiscordAuthURL(state, verifier string) string {
	return d.discord.AuthCodeURL(state, verifier)
}

// DiscordUser finishes a sign-in with the code Discord sent back.
func (d signInDeps) DiscordUser(ctx context.Context, code, verifier string) (discord.User, error) {
	return d.discord.User(ctx, code, verifier)
}

// devDiscord stands in for Discord in local development: the browser goes straight back to the callback, and
// every sign-in is the invented account named username, with an id made from that name.
type devDiscord struct {
	api, username string
}

func (d devDiscord) AuthCodeURL(state, _ string) string {
	return d.api + "/v1/auth/discord/callback?code=dev&state=" + url.QueryEscape(state)
}

func (d devDiscord) User(_ context.Context, code, _ string) (discord.User, error) {
	if code != "dev" {
		return discord.User{}, errors.New("the Discord stand-in sent no such code")
	}
	h := fnv.New64a()
	h.Write([]byte(d.username))
	return discord.User{ID: fmt.Sprintf("1%017d", h.Sum64()%1e17), Username: d.username}, nil
}

// openSignIns builds player sign-in from getenv's SITE_ORIGIN, API_ORIGIN (this api's public origin, for the
// callbacks), RATINGS_PLAYER_DATABASE_URL, DISCORD_CLIENT_ID and _SECRET, Microsoft's and Google's (openOpenID),
// CGE's (openCGE) and email's (openEmail). DISCORD_DEV_USER, instead of the Discord app, signs everyone in as that invented account, and
// only on this machine (devGuard). Anything missing or wrong, or a player login that can change more than sign-in
// needs, is an error: sign-in never starts open. It returns sign-in and its pool, for the caller to close.
func openSignIns(ctx context.Context, getenv func(string) string) (signInDeps, *pgxpool.Pool, error) {
	site, api := getenv("SITE_ORIGIN"), getenv("API_ORIGIN")
	if !isOrigin(site) {
		return signInDeps{}, nil, errors.New("SITE_ORIGIN must be the site's origin: https://host, or http://127.0.0.1:port")
	}
	if !isOrigin(api) {
		return signInDeps{}, nil, errors.New("API_ORIGIN must be this api's public origin: https://host, or http://127.0.0.1:port")
	}
	dbURL := getenv("RATINGS_PLAYER_DATABASE_URL")
	if dbURL == "" {
		return signInDeps{}, nil, errors.New("RATINGS_PLAYER_DATABASE_URL is not set")
	}
	openID := map[string]openIDSignIn{}
	for _, p := range []struct {
		provider openid.Provider
		name     string
	}{{openid.Microsoft, "Microsoft"}, {openid.Google, "Google"}} {
		c, err := openOpenID(getenv, site, api, p.provider, p.name)
		if err != nil {
			return signInDeps{}, nil, err
		}
		if c != nil {
			openID[strings.ToLower(p.name)] = c
		}
	}
	cgeAccounts, err := openCGE(getenv, site, api)
	if err != nil {
		return signInDeps{}, nil, err
	}
	var dc discordSignIn
	if dev := getenv("DISCORD_DEV_USER"); dev != "" {
		if err := devGuard(getenv, site, "DISCORD_DEV_USER", "Discord app", getenv("DISCORD_CLIENT_ID") != ""); err != nil {
			return signInDeps{}, nil, err
		}
		dc = devDiscord{api: api, username: dev}
	} else {
		c, err := discord.New(discord.Config{
			ClientID:     getenv("DISCORD_CLIENT_ID"),
			ClientSecret: getenv("DISCORD_CLIENT_SECRET"),
			RedirectURL:  api + "/v1/auth/discord/callback",
		}, &http.Client{Timeout: 10 * time.Second})
		if err != nil {
			return signInDeps{}, nil, fmt.Errorf("DISCORD_CLIENT_ID and _SECRET: %w", err)
		}
		dc = c
	}
	email, err := openEmail(getenv, site)
	if err != nil {
		return signInDeps{}, nil, err
	}
	pool, err := store.OpenPool(ctx, dbURL)
	if err != nil {
		return signInDeps{}, nil, errors.New("the player login could not reach the database")
	}
	p := store.NewPlayerStore(pool)
	if err := p.CheckLimits(ctx); err != nil {
		pool.Close()
		return signInDeps{}, nil, err
	}
	return signInDeps{PlayerStore: p, discord: dc, openID: openID, cge: cgeAccounts, email: email, site: site}, pool, nil
}

// openOpenID builds sign-in with provider, called name, from getenv's <NAME>_CLIENT_ID and _SECRET, both or neither:
// neither leaves it off (nil). <NAME>_DEV_USER, instead of the provider's app, signs everyone in as that invented
// account, with <NAME>_DEV_EMAIL as its verified email if set, on this machine alone (devGuard).
func openOpenID(getenv func(string) string, site, api string, provider openid.Provider, name string) (openIDSignIn, error) {
	env, path := strings.ToUpper(name), "/v1/auth/"+strings.ToLower(name)
	id, secret := getenv(env+"_CLIENT_ID"), getenv(env+"_CLIENT_SECRET")
	if dev := getenv(env + "_DEV_USER"); dev != "" {
		if err := devGuard(getenv, site, env+"_DEV_USER", name+" app", id != ""); err != nil {
			return nil, err
		}
		return devOpenID{callback: api + path + "/callback", provider: name, name: dev, email: getenv(env + "_DEV_EMAIL")}, nil
	}
	if id == "" && secret == "" {
		return nil, nil
	}
	c, err := openid.New(provider, openid.Config{ClientID: id, ClientSecret: secret, RedirectURL: api + path + "/callback"},
		&http.Client{Timeout: 10 * time.Second}, time.Now)
	if err != nil {
		return nil, fmt.Errorf("%s_CLIENT_ID and _SECRET: %w", env, err)
	}
	return c, nil
}

// devOpenID stands in for Microsoft or Google in local development, as devDiscord does for Discord.
type devOpenID struct {
	callback, provider, name, email string
}

func (d devOpenID) AuthCodeURL(state, _, _ string) string {
	return d.callback + "?code=dev&state=" + url.QueryEscape(state)
}

func (d devOpenID) User(_ context.Context, code, _, _ string) (openid.User, error) {
	if code != "dev" {
		return openid.User{}, errors.New("the " + d.provider + " stand-in sent no such code")
	}
	h := fnv.New64a()
	h.Write([]byte(d.name))
	return openid.User{Subject: fmt.Sprintf("dev-%016x", h.Sum64()), Name: d.name, Email: d.email}, nil
}

// openCGE builds connecting a CGE account from getenv's CGE_CLIENT_ID and _SECRET, both or neither: neither leaves it
// off (nil). CGE_DEV_USER, instead of the application registered with CGE, connects everyone as the CGE login of
// that name, on this machine alone (devGuard).
func openCGE(getenv func(string) string, site, api string) (cgeSignIn, error) {
	id, secret, callback := getenv("CGE_CLIENT_ID"), getenv("CGE_CLIENT_SECRET"), api+"/v1/auth/cge/callback"
	if dev := getenv("CGE_DEV_USER"); dev != "" {
		if err := devGuard(getenv, site, "CGE_DEV_USER", "CGE application", id != ""); err != nil {
			return nil, err
		}
		return devCGE{callback: callback, login: dev}, nil
	}
	if id == "" && secret == "" {
		return nil, nil
	}
	c, err := cge.New(cge.Config{ClientID: id, ClientSecret: secret, RedirectURL: callback}, &http.Client{Timeout: 10 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("CGE_CLIENT_ID and _SECRET: %w", err)
	}
	return c, nil
}

// devCGE stands in for CGE in local development, as devDiscord does for Discord: everyone has the CGE login login,
// and an id made from it.
type devCGE struct {
	callback, login string
}

func (d devCGE) AuthCodeURL(state, _ string) string {
	return d.callback + "?code=dev&state=" + url.QueryEscape(state)
}

func (d devCGE) Login(_ context.Context, code, _ string) (cge.Account, error) {
	if code != "dev" {
		return cge.Account{}, errors.New("the CGE stand-in sent no such code")
	}
	sum := sha256.Sum256([]byte(strings.ToLower(d.login)))
	return cge.Account{ID: hex.EncodeToString(sum[:16]), Login: d.login}, nil
}

// devGuard refuses setting, a stand-in for local development, unless the api listens on 127.0.0.1 (API_ADDR), the
// site is there too, it runs outside Kubernetes, and real, what it stands in for, is not set up as well.
func devGuard(getenv func(string) string, site, setting, real string, realSet bool) error {
	if !strings.HasPrefix(getenv("API_ADDR"), "127.0.0.1:") || getenv("KUBERNETES_SERVICE_HOST") != "" ||
		!strings.HasPrefix(site, "http://127.0.0.1:") || realSet {
		return errors.New(setting + " is for this machine alone: API_ADDR and SITE_ORIGIN on 127.0.0.1, outside Kubernetes, and no " + real)
	}
	return nil
}

// isOrigin reports whether s is a bare https origin, or http on 127.0.0.1 for local development: no path.
func isOrigin(s string) bool {
	rest, ok := strings.CutPrefix(s, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(s, "http://127.0.0.1:")
	}
	return ok && rest != "" && !strings.ContainsAny(rest, "/?#@")
}

// openDiscord builds the Discord bot's endpoint from getenv's DISCORD_APP_PUBLIC_KEY, linking replies to site and
// reading Discord accounts through members. Unset leaves it off (nil); a key that is not one is an error.
func openDiscord(getenv func(string) string, members *store.PlayerStore, site string) (httpapi.DiscordApp, error) {
	hexKey := getenv("DISCORD_APP_PUBLIC_KEY")
	if hexKey == "" {
		return nil, nil
	}
	key, err := discordbot.ParsePublicKey(hexKey)
	if err != nil {
		return nil, fmt.Errorf("DISCORD_APP_PUBLIC_KEY: %w", err)
	}
	return discordDeps{PlayerStore: members, key: key, site: site}, nil
}

// discordDeps is the Discord application the bot answers for, reading Discord accounts through the player login.
type discordDeps struct {
	*store.PlayerStore
	key  ed25519.PublicKey
	site string
}

// PublicKey is the application's key, which every request must be signed with.
func (d discordDeps) PublicKey() ed25519.PublicKey { return d.key }

// Site is the site's origin, which replies link to.
func (d discordDeps) Site() string { return d.site }

// cardsGemini returns the Gemini key and model game screenshots are read with, both optional. The key is the cards'
// own, never GEMINI_API_KEY, which is for Movies.
func cardsGemini(getenv func(string) string) (key, model string) {
	return getenv("CARDS_GEMINI_API_KEY"), getenv("CARDS_GEMINI_MODEL")
}
