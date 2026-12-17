package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"blockchain.hanz.dev/manager/types"
)

func sendMessage(apiKey, text string) {
	chatID := mustGetEnv("TELEGRAM_CHAT_ID")

	payload := map[string]interface{}{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return
	}

	url := "https://api.telegram.org/bot" + apiKey + "/sendMessage"
	response, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		// log.Default()
		return
	}

	response.Body.Close()
}

func notifyTelegram(pea types.Pea, playerIP, playerName, event, extraInfo string) {
	apiKey := os.Getenv("TELEGRAM_API_KEY")
	if apiKey == "" {
		return
	}
	challengeName := ResolveChallengeName(pea.ChallengeHash)

	format := "<code>%s</code> (<code>%s</code>) %s <code>%s</code>\n<code>%s</code>%s"
	extraTag := ""
	if extraInfo != "" {
		extraTag = "\n<code>" + extraInfo + "</code>"
	}
	msg := fmt.Sprintf(format, playerName, playerIP, event, challengeName, pea.Id, extraTag)
	sendMessage(apiKey, msg)
}

func NotifyFlagTelegram(pea types.Pea, playerIP, playerName, flag string) {
	notifyTelegram(pea, playerIP, playerName, "solved", flag)
}

func NotifyPeaCreationTelegram(pea types.Pea, playerIP, playerName string) {
	notifyTelegram(pea, playerIP, playerName, "instantiated", "")
}
