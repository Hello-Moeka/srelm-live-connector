package eventrules

const SchemaVersion = 1

const (
	EventDanmu     = "danmu"
	EventGift      = "gift"
	EventGuard     = "guard"
	EventSuperChat = "superchat"
	EventInteract  = "interact"
)

const (
	TextContains = "contains"
	TextExact    = "exact"
)

const (
	ActionAdd      = "add"
	ActionSubtract = "subtract"
	ActionMultiply = "multiply"
	ActionSet      = "set"
	ActionReset    = "reset"
)

// Document is the persisted visual rule set. Rules are evaluated in list order.
type Document struct {
	SchemaVersion int    `json:"schemaVersion"`
	Rules         []Rule `json:"rules"`
}

type Rule struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Enabled    bool       `json:"enabled"`
	Event      string     `json:"event"`
	UserFilter UserFilter `json:"userFilter"`
	Match      Match      `json:"match"`
	Action     Action     `json:"action"`
}

type UserFilter struct {
	Enabled bool    `json:"enabled"`
	UIDs    []int64 `json:"uids,omitempty"`
}

type Match struct {
	Text         string `json:"text,omitempty"`
	TextMode     string `json:"textMode,omitempty"`
	GiftName     string `json:"giftName,omitempty"`
	MinQuantity  int64  `json:"minQuantity,omitempty"`
	GuardLevel   int    `json:"guardLevel,omitempty"`
	MinAmount    int64  `json:"minAmount,omitempty"`
	InteractType int    `json:"interactType,omitempty"`
}

type Action struct {
	Type          string `json:"type"`
	Value         int64  `json:"value,omitempty"`
	AllowNegative bool   `json:"allowNegative"`
}

type TestInput struct {
	UID           int64  `json:"uid"`
	UName         string `json:"uname,omitempty"`
	Text          string `json:"text,omitempty"`
	GiftName      string `json:"giftName,omitempty"`
	BlindGiftName string `json:"blindGiftName,omitempty"`
	Quantity      int64  `json:"quantity,omitempty"`
	GuardLevel    int    `json:"guardLevel,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
	InteractType  int    `json:"interactType,omitempty"`
	Current       int64  `json:"current,omitempty"`
}

type ConditionResult struct {
	Label  string `json:"label"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type TestResult struct {
	Matched     bool              `json:"matched"`
	Conditions  []ConditionResult `json:"conditions"`
	ValueBefore int64             `json:"valueBefore"`
	ValueAfter  int64             `json:"valueAfter"`
	Delta       int64             `json:"delta"`
	Multiplier  int64             `json:"multiplier"`
}
