package rules

import (
	"encoding/json"
	"os"
	"strings"

	"lockchain-base/internal/events"
)

type Match struct {
	Kind     string  `json:"kind,omitempty"`
	GiftName string  `json:"giftName,omitempty"`
	MinPrice float64 `json:"minPrice,omitempty"`
	Keyword  string  `json:"keyword,omitempty"`
}

type Rule struct {
	ID    string `json:"id"`
	Match Match  `json:"match"`
	Delta int    `json:"delta"`
	Note  string `json:"note,omitempty"`
}

func Default() []Rule {
	return []Rule{
		{ID: "gift-1yuan", Match: Match{Kind: "gift", MinPrice: 1}, Delta: 10, Note: "单价1元礼物加10次"},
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
		if rule.Match.Keyword != "" && !strings.Contains(event.Text, rule.Match.Keyword) {
			continue
		}
		if rule.Match.GiftName != "" {
			name, _ := event.Data["giftName"].(string)
			blindName, _ := event.Data["blindGiftName"].(string)
			if name != rule.Match.GiftName && blindName != rule.Match.GiftName {
				continue
			}
		}
		if rule.Match.MinPrice > 0 {
			price, _ := event.Data["price"].(float64)
			if price < rule.Match.MinPrice {
				continue
			}
		}
		total += rule.Delta
	}
	return total
}
