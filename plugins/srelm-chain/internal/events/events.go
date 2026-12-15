package events

const SchemaVersion = 1

var Kinds = []string{"danmu", "gift", "guard", "superchat", "interact", "system"}

type Event struct {
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Source        string         `json:"source"`
	TS            string         `json:"ts"`
	Room          string         `json:"room,omitempty"`
	User          *User          `json:"user,omitempty"`
	Data          map[string]any `json:"data"`
}

type User struct {
	UID   int64  `json:"uid"`
	Uname string `json:"uname"`
	Face  string `json:"face,omitempty"`
}

func ValidKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}
