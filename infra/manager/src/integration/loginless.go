package integration

import (
	"strings"

	"github.com/google/uuid"

	"blockchain.hanz.dev/manager/types"
)

// loginlessNamePrefix prefixes the derived player name so a loginless session is
// easy to tell apart from a platform account in logs and notifications.
const loginlessNamePrefix = "player-"

// loginlessGetMe resolves a player from a session id the browser generated.
//
// There is no platform to ask, so the only validation is that the id is a real
// UUID. Anything else is treated as an unauthenticated request, which keeps a
// hand written header from claiming an arbitrary identity.
func loginlessGetMe(sessionID string) types.CTFUser {
	invalid := types.CTFUser{Name: "invalid"}

	sessionID = strings.TrimSpace(sessionID)
	parsed, err := uuid.Parse(sessionID)
	if err != nil {
		return invalid
	}

	return types.CTFUser{
		Id:   sessionID,
		Name: loginlessNamePrefix + loginlessNameSuffix(parsed),
	}
}

// loginlessNameSuffix returns the first 8 hex characters of the session id with
// the separators removed.
func loginlessNameSuffix(parsed uuid.UUID) string {
	hex := strings.ToLower(strings.ReplaceAll(parsed.String(), "-", ""))
	if len(hex) < 8 {
		return hex
	}
	return hex[:8]
}
