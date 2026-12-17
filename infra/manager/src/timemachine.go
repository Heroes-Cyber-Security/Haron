package main

import (
	"blockchain.hanz.dev/manager/integration"
	"blockchain.hanz.dev/manager/interop"
	"blockchain.hanz.dev/manager/types"
	"github.com/labstack/echo/v4"
)

func handleTimeMachine(c echo.Context) error {
	token := c.Request().Header.Get("Token")
	if token == "" || !integration.GetMe(token).IsValid() {
		return Jsonify(c, map[string]string{"error": "Unauthorized"})
	}

	var request struct {
		InstanceID string `json:"instance_id"`
		Action     string `json:"action"`
		Value      string `json:"value"`
	}
	if err := c.Bind(&request); err != nil {
		return Jsonify(c, map[string]string{"error": "Invalid time machine request"})
	}

	peasMu.RLock()
	pea, ok := peas[token]
	peasMu.RUnlock()
	if !ok || pea.Id != request.InstanceID {
		return Jsonify(c, map[string]string{"error": "This instance is no longer running"})
	}

	config, err := types.LoadChallengeConfig(pea.ChallengeHash)
	if err != nil {
		return Jsonify(c, map[string]string{"error": "Failed to load challenge config"})
	}
	value := config.TimeMachine.ActionValue(request.Action, request.Value)
	if value == 0 {
		return Jsonify(c, map[string]string{"error": "This time machine option is unavailable for this challenge"})
	}
	if err := interop.ChangeChainTime(pea, request.Action, value); err != nil {
		return Jsonify(c, map[string]string{"error": err.Error()})
	}
	return Jsonify(c, map[string]bool{"success": true})
}
