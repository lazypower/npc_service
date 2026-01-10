package classifier

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"npc_service/internal/npc"
)

func HashWindow(turns []npc.Turn) string {
	builder := strings.Builder{}
	for _, turn := range turns {
		builder.WriteString(turn.Role)
		builder.WriteString("|")
		builder.WriteString(turn.Text)
		builder.WriteString("|")
	}
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}
