package bridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"srelm-leaf-v2/internal/dedup"
)

const SupportedSchemaVersion = 1

type User struct {
	UID   int64  `json:"uid"`
	UName string `json:"uname"`
}

type Envelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	ID            string          `json:"id"`
	Kind          string          `json:"kind"`
	Source        string          `json:"source"`
	TS            string          `json:"ts"`
	Room          string          `json:"room,omitempty"`
	User          *User           `json:"user,omitempty"`
	Data          json.RawMessage `json:"data"`
}

type LeafEvent struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Price         float64 `json:"price"`
	GiftName      string  `json:"giftName,omitempty"`
	BlindGiftName string  `json:"blindGiftName,omitempty"`
	GuardLevel    int64   `json:"guardLevel,omitempty"`
	UserName      string  `json:"userName,omitempty"`
	UID           int64   `json:"uid,omitempty"`
}

var (
	ErrInvalidEnvelope = errors.New("bridge: invalid event envelope")
	ErrUnsupportedKind = errors.New("bridge: unsupported event kind")
)

type giftData struct {
	GiftName      string   `json:"giftName"`
	BlindGiftName string   `json:"blindGiftName,omitempty"`
	Quantity      *int64   `json:"quantity"`
	UnitPrice     *float64 `json:"unitPrice"`
}

type guardData struct {
	GuardLevel *int64 `json:"guardLevel"`
	Quantity   *int64 `json:"quantity"`
}

type superchatData struct {
	Text   string   `json:"text"`
	Amount *float64 `json:"amount"`
}

type danmuData struct {
	Text string `json:"text"`
}

type interactData struct {
	MsgType *int64 `json:"msgType"`
}

type systemData struct {
	Command string `json:"command"`
	Unknown *bool  `json:"unknown"`
}

func decodeStrict(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ErrInvalidEnvelope
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidEnvelope, err)
	}
	return nil
}

// ParseAndMap validates a Srelm v1 normalized event envelope and converts
// billable events (gift, superchat, guard) into a LeafEvent for the frontend.
// Non-billable valid events (danmu, interact, system) return (kind, nil, nil).
func ParseAndMap(raw json.RawMessage) (kind string, leaf *LeafEvent, err error) {
	var env Envelope
	if err := decodeStrict(raw, &env); err != nil {
		return "", nil, err
	}
	if env.SchemaVersion != SupportedSchemaVersion || strings.TrimSpace(env.ID) == "" || strings.TrimSpace(env.TS) == "" {
		return "", nil, ErrInvalidEnvelope
	}
	if env.Source != "bilibili" && env.Source != "sim" {
		return "", nil, ErrInvalidEnvelope
	}
	if env.User != nil && (env.User.UID < 1 || strings.TrimSpace(env.User.UName) == "") {
		return "", nil, ErrInvalidEnvelope
	}

	var uname string
	var uid int64
	if env.User != nil {
		uname = env.User.UName
		uid = env.User.UID
	}

	switch env.Kind {
	case "gift":
		var d giftData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(d.GiftName) == "" || d.Quantity == nil || *d.Quantity < 1 || *d.Quantity > math.MaxInt32 {
			return "", nil, ErrInvalidEnvelope
		}
		if d.UnitPrice == nil || math.IsNaN(*d.UnitPrice) || math.IsInf(*d.UnitPrice, 0) || *d.UnitPrice < 0 {
			return "", nil, ErrInvalidEnvelope
		}
		total := (*d.UnitPrice) * float64(*d.Quantity)
		if total <= 0 || math.IsNaN(total) || math.IsInf(total, 0) {
			return env.Kind, nil, nil
		}
		return env.Kind, &LeafEvent{
			ID:            env.ID,
			Kind:          "gift",
			Price:         total,
			GiftName:      d.GiftName,
			BlindGiftName: d.BlindGiftName,
			UserName:      uname,
			UID:           uid,
		}, nil

	case "superchat":
		var d superchatData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(d.Text) == "" || d.Amount == nil || math.IsNaN(*d.Amount) || math.IsInf(*d.Amount, 0) || *d.Amount < 0 {
			return "", nil, ErrInvalidEnvelope
		}
		if *d.Amount <= 0 {
			return env.Kind, nil, nil
		}
		return env.Kind, &LeafEvent{
			ID:       env.ID,
			Kind:     "superchat",
			Price:    *d.Amount,
			UserName: uname,
			UID:      uid,
		}, nil

	case "guard":
		var d guardData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if d.GuardLevel == nil || *d.GuardLevel < 0 || *d.GuardLevel > 3 || d.Quantity == nil || *d.Quantity < 1 || *d.Quantity > math.MaxInt32 {
			return "", nil, ErrInvalidEnvelope
		}
		amount, ok := dedup.GuardAmount(*d.GuardLevel, *d.Quantity)
		if !ok || amount <= 0 {
			return env.Kind, nil, nil
		}
		return env.Kind, &LeafEvent{
			ID:         env.ID,
			Kind:       "guard",
			Price:      float64(amount),
			GuardLevel: *d.GuardLevel,
			UserName:   uname,
			UID:        uid,
		}, nil

	case "danmu":
		var d danmuData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(d.Text) == "" {
			return "", nil, ErrInvalidEnvelope
		}
		return env.Kind, nil, nil

	case "interact":
		var d interactData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if d.MsgType == nil || *d.MsgType < 1 || *d.MsgType > 6 {
			return "", nil, ErrInvalidEnvelope
		}
		return env.Kind, nil, nil

	case "system":
		var d systemData
		if err := decodeStrict(env.Data, &d); err != nil {
			return "", nil, err
		}
		if strings.TrimSpace(d.Command) == "" || d.Unknown == nil {
			return "", nil, ErrInvalidEnvelope
		}
		return env.Kind, nil, nil

	default:
		return "", nil, ErrUnsupportedKind
	}
}
