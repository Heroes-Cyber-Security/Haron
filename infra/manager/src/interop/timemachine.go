package interop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"blockchain.hanz.dev/manager/types"
)

var timeMachineClient = &http.Client{Timeout: 20 * time.Second}

func ChangeChainTime(pea types.Pea, action string, value uint64) error {
	body, err := json.Marshal(map[string]any{"action": action, "value": value})
	if err != nil {
		return err
	}
	res, err := timeMachineClient.Post(ORCHESTRATOR_BASE+"/timemachine/"+pea.Id, "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("interop: %s request failed: %v", action, err)
		return fmt.Errorf("time machine service unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		message, err := io.ReadAll(io.LimitReader(res.Body, 512))
		if err != nil || len(message) == 0 {
			return fmt.Errorf("time machine returned status %d", res.StatusCode)
		}
		return fmt.Errorf("%s", message)
	}
	return nil
}

func ChainSpeed(pea types.Pea) (string, error) {
	res, err := timeMachineClient.Get(ORCHESTRATOR_BASE + "/timemachine/" + pea.Id)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("time machine returned status %d", res.StatusCode)
	}

	var speed uint64
	if err := json.NewDecoder(res.Body).Decode(&speed); err != nil {
		return "", err
	}
	return strconv.FormatUint(speed, 10) + "x", nil
}
