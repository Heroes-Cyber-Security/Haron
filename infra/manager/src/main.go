package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"golang.org/x/time/rate"

	"blockchain.hanz.dev/manager/integration"
	"blockchain.hanz.dev/manager/interop"
	"blockchain.hanz.dev/manager/types"
)

var rpcPublicHost = os.Getenv("RPC_PUBLIC_HOST")

var peas = make(map[string]types.Pea)
var peasMu sync.RWMutex
var timeoutManager = NewTimeoutManager()

var (
	rateLimiters = make(map[string]*rate.Limiter)
	rateMu       sync.RWMutex
)

func getRateLimiter(accessToken string) *rate.Limiter {
	rateMu.RLock()
	if limiter, exists := rateLimiters[accessToken]; exists {
		rateMu.RUnlock()
		return limiter
	}
	rateMu.RUnlock()

	rateMu.Lock()
	defer rateMu.Unlock()

	if limiter, exists := rateLimiters[accessToken]; exists {
		return limiter
	}

	limiter := rate.NewLimiter(rate.Every(time.Minute), 10)
	rateLimiters[accessToken] = limiter
	return limiter
}

func rateLimitMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		accessToken := c.Request().Header.Get("Token")
		if accessToken == "" {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		limiter := getRateLimiter(rateLimitKey(c, accessToken))
		if !limiter.Allow() {
			return Jsonify(c, map[string]any{"error": "Rate limit exceeded"})
		}

		return next(c)
	}
}

// loginlessMode reports whether players identify themselves with a session id
// the browser generated. It is a variable so tests can exercise both modes
// without reloading the package level CTF configuration.
var loginlessMode = integration.IsLoginless

// rateLimitKey decides what the limiter is scoped to. Loginless players mint
// their own session id, so the token would be free to rotate. The client IP is
// the only stable identity left, and every player behind it shares one budget.
func rateLimitKey(c echo.Context, accessToken string) string {
	if loginlessMode() {
		return "ip:" + c.RealIP()
	}
	return "token:" + accessToken
}

func convertRpcUrls(chains []types.ChainInfo) []types.ChainInfo {
	result := make([]types.ChainInfo, len(chains))
	for i, chain := range chains {
		result[i] = chain
		// Replace internal orchestrator URL with public webui host
		if rpcPublicHost != "" {
			result[i].Rpc = strings.Replace(chain.Rpc, "orchestrator:8080", rpcPublicHost, 1)
		}
	}
	return result
}

// buildInstanceResponse renders the instance payload handed to the player.
// A single chain is enough to expose the RPC list: the webui reads the rpc from
// `chains`, and its fallback URL is not proxied by nginx.
func buildInstanceResponse(pea types.Pea) map[string]any {
	response := map[string]any{
		"id":                 pea.Id,
		"setup_address":      pea.SetupAddress,
		"player_private_key": pea.PlayerPrivateKey,
	}

	if len(pea.Chains) >= 1 {
		response["chains"] = convertRpcUrls(pea.Chains)
	}

	return response
}

// playerIPExtractor recovers the address a player connected from. The manager
// never faces a player directly. A request walks through the host nginx, then
// the webui nginx, and only then reaches this process, so the TCP peer of every
// request is the webui container. Echo 4.16 stopped trusting forwarding headers
// by default and returns that peer from RealIP(), which turned every player
// into the same 172.27.x.x address.
//
// ExtractIPFromXFFHeader reads X-Forwarded-For from the right and skips the
// hops it is told to trust, so the answer is the first address that cannot have
// been written by a client. The default trust list covers loopback, link local
// and private networks, which is exactly the docker bridge the webui sits on. A
// forged X-Forwarded-For sent by a player lands to the left of the address the
// host nginx appended and is never reached.
func playerIPExtractor() echo.IPExtractor {
	return echo.ExtractIPFromXFFHeader()
}

func main() {
	if err := integration.ValidateConfig(); err != nil {
		log.Fatalf("main: invalid CTF integration config: %v", err)
	}

	e := echo.New()
	e.HideBanner = true
	e.IPExtractor = playerIPExtractor()

	e.Any("/", func(c echo.Context) error {
		return Jsonify(c, map[string]string{"message": "hello from manager"})
	})

	// The webui reads this before showing anything so it knows whether to ask
	// for an access token or to mint a loginless session.
	e.GET("/config", func(c echo.Context) error {
		return Jsonify(c, map[string]any{
			"platform":  integration.Platform(),
			"loginless": integration.IsLoginless(),
		})
	})

	// Apply rate limiting to sensitive endpoints
	rateLimited := e.Group("")
	rateLimited.Use(rateLimitMiddleware)
	rateLimited.POST("/time_travel", handleTimeTravel)

	// Interface for `webui`
	rateLimited.POST("/stop", func(c echo.Context) error {
		accessToken := c.Request().Header.Get("Token")

		if accessToken == "" {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		player := integration.GetMe(accessToken)
		if !player.IsValid() {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		peasMu.RLock()
		_, ok := peas[accessToken]
		pea := peas[accessToken]
		peasMu.RUnlock()

		if !ok {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		interop.Stop(pea)
		interop.StopJob(pea)

		timeoutManager.Cancel(accessToken)

		peasMu.Lock()
		delete(peas, accessToken)
		peasMu.Unlock()
		return Jsonify(c, map[string]any{"success": true})
	})

	rateLimited.POST("/create", func(c echo.Context) error {
		accessToken := c.Request().Header.Get("Token")
		challengeHash := c.Request().Header.Get("Challenge")
		playerIP := c.RealIP()

		if accessToken == "" {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		} else if challengeHash == "" {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		player := integration.GetMe(accessToken)
		if !player.IsValid() {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		peasMu.RLock()
		if pea, ok := peas[accessToken]; ok {
			peasMu.RUnlock()
			if pea.ChallengeHash != challengeHash {
				return Jsonify(c, map[string]any{"error": "Error: You have existing instance for another challenge"})
			}
			response := buildInstanceResponse(pea)
			if config, err := types.LoadChallengeConfig(challengeHash); err == nil && len(config.TimeTravel.FastForward) > 1 {
				if speed, err := interop.ChainSpeed(pea); err == nil {
					response["fastforward"] = speed
				}
			}
			return Jsonify(c, response)
		}
		peasMu.RUnlock()

		config, err := types.LoadChallengeConfig(challengeHash)
		if err != nil {
			log.Printf("main: failed to load challenge config: %v", err)
			return Jsonify(c, map[string]any{"error": "Failed to load challenge config"})
		}

		pea := types.Pea{
			Id:            uuid.NewString(),
			AccessToken:   accessToken,
			ChallengeHash: challengeHash,
			ChainIds:      config.GetChainIds(),
		}

		// The orchestrator reads the challenge's genesis and precompiles from
		// the worker while deploying, so the package has to be cached first.
		interop.EnsureChallengeUploaded(challengeHash)

		if err := interop.Deploy(pea, config); err != nil {
			log.Printf("main: Deploy failed: %v", err)
			return Jsonify(c, map[string]any{"error": "Failed to deploy instance"})
		}

		if err := interop.DelegateJob(challengeHash, &pea); err != nil {
			interop.Stop(pea)
			interop.StopJob(pea)
			log.Printf("main: DelegateJob failed: %v", err)
			return Jsonify(c, map[string]any{"error": err.Error()})
		}

		if err := interop.FinishSetup(pea, config); err != nil {
			interop.Stop(pea)
			interop.StopJob(pea)
			log.Printf("main: failed to start interval mining: %v", err)
			return Jsonify(c, map[string]any{"error": "Failed to start interval mining"})
		}

		if len(config.TimeTravel.Rewinds) > 0 {
			if err := interop.ChangeChainTime(pea, "checkpoint", 0); err != nil {
				interop.Stop(pea)
				interop.StopJob(pea)
				log.Printf("main: time travel checkpoint failed: %v", err)
				return Jsonify(c, map[string]any{"error": "Failed to initialize Rewind"})
			}
		}

		peasMu.Lock()
		peas[accessToken] = pea
		peasMu.Unlock()

		timeoutManager.Register(accessToken, config.TimeoutMinutes)

		integration.NotifyPeaCreationTelegram(pea, playerIP, player.Name)

		return Jsonify(c, buildInstanceResponse(pea))
	})

	rateLimited.GET("/flag", func(c echo.Context) error {
		accessToken := c.Request().Header.Get("Token")
		playerIP := c.RealIP()

		if accessToken == "" {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		player := integration.GetMe(accessToken)
		if !player.IsValid() {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		peasMu.RLock()
		pea, ok := peas[accessToken]
		peasMu.RUnlock()

		if !ok {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		res, err := http.Get("http://worker:8080/validate/" + pea.WorkerJobUid)
		if err != nil {
			return Jsonify(c, map[string]any{"error": "Validation service unavailable"})
		}
		defer res.Body.Close()

		body, err := io.ReadAll(res.Body)
		if err != nil {
			return Jsonify(c, map[string]any{"error": "Validation read failed"})
		}

		var validation struct {
			Solved bool   `json:"solved"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal(body, &validation); err != nil {
			return Jsonify(c, map[string]any{"error": "Validation parse failed"})
		}

		if !validation.Solved {
			errMsg := "Challenge not solved"
			if validation.Error != "" {
				errMsg = validation.Error
			}
			return Jsonify(c, map[string]any{"error": errMsg})
		}

		flag := GenerateFlag(pea)
		integration.NotifyFlagTelegram(pea, playerIP, player.Name, flag)

		timeoutManager.Cancel(accessToken)

		return Jsonify(c, map[string]any{"flag": flag})
	})

	e.GET("/challenges", func(c echo.Context) error {
		files, err := os.ReadDir("challenges")
		if err != nil {
			return Jsonify(c, map[string]any{"error": "FS: Error reading challenges"})
		}

		challenges := make([]string, 0, len(files))
		readmes := make([]string, 0, len(files))
		timeTravels := make(map[string]types.TimeTravelConfig, len(files))
		for i := range files {
			f := files[i]
			if f.IsDir() {
				dirname := f.Name()
				challenges = append(challenges, dirname)
				if config, err := types.LoadChallengeConfig(dirname); err == nil {
					timeTravels[dirname] = config.TimeTravel
				}

				content, err := os.ReadFile("challenges/" + dirname + "/README.md")
				if err != nil {
					readmes = append(readmes, "")
				} else {
					readmes = append(readmes, string(content))
				}
			}
		}

		return Jsonify(c, map[string]any{"challenges": challenges, "readmes": readmes, "time_travel": timeTravels})
	})

	// CTF platform helpers
	e.GET("/profile", func(c echo.Context) error {
		player := integration.GetMe(c.QueryParam("accessToken"))

		if !player.IsValid() {
			return Jsonify(c, map[string]any{"error": "Unauthorized"})
		}

		return Jsonify(c, map[string]any{"data": player.ToJSON()})
	})

	e.Logger.Fatal(e.Start(":8080"))
}
