package tray

import _ "embed"

// Made by "npm run icons". The badges differ in shape as well as colour.
var (
	//go:embed icons/idle.ico
	idleIcon []byte
	//go:embed icons/syncing.ico
	syncingIcon []byte
	//go:embed icons/attention.ico
	attentionIcon []byte
)

func iconFor(state State) []byte {
	switch state {
	case Syncing:
		return syncingIcon
	case Attention:
		return attentionIcon
	default:
		return idleIcon
	}
}
