package rules

import (
	"encoding/json"
	"math"
	"os"
	"strings"

	"lockchain-base/internal/events"
)

type Match struct {
	Kind         string  `json:"kind,omitempty"`
	GiftName     string  `json:"giftName,omitempty"`
	MinUnitPrice float64 `json:"minUnitPrice,omitempty"`
	Keyword      string  `json:"keyword,omitempty"`
}

type Rule struct {
	ID    string `json:"id"`
	Match Match  `json:"match"`
	Delta int    `json:"delta"`
	Note  string `json:"note,omitempty"`
}

func Default() []Rule {
	return []Rule{
		{ID: "gift-1yuan", Match: Match{Kind: "gift", MinUnitPrice: 1}, Delta: 10, Note: "单价1元礼物加10次"},
		{ID: "guard-any", Match: Match{Kind: "guard"}, Delta: 50, Note: "上舰加50次"},
		{ID: "sc-any", Match: Match{Kind: "superchat"}, Delta: 30, Note: "SC加30次"},
	}
}

func Load(path string) ([]Rule, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return nil, err
	}
	var rules []Rule
	if err := json.Unmarshal(b, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func Save(path string, rules []Rule) error {
	b, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

// Apply returns the summed delta for every rule matching event.
func Apply(rules []Rule, event events.Event) int {
	total := 0
	for _, rule := range rules {
		if rule.Match.Kind != "" && rule.Match.Kind != event.Kind {
			continue
		}
		text, _ := event.Data["text"].(string)
		if rule.Match.Keyword != "" && !strings.Contains(text, rule.Match.Keyword) {
			continue
		}
		if rule.Match.GiftName != "" {
			name, _ := event.Data["giftName"].(string)
			blindName, _ := event.Data["blindGiftName"].(string)
			if name != rule.Match.GiftName && blindName != rule.Match.GiftName {
				continue
			}
		}
		if rule.Match.MinUnitPrice > 0 {
			price, ok := numberValue(event.Data["unitPrice"])
			if !ok || price < rule.Match.MinUnitPrice {
				continue
			}
		}
		total += rule.Delta
	}
	return total
}

func numberValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case float32:
		number := float64(typed)
		return number, !math.IsNaN(number) && !math.IsInf(number, 0)
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	default:
		return 0, false
	}
}
