package eventrules

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"lockchain-base/internal/events"
)

func EvaluateRule(rule Rule, event events.Event, current int64) TestResult {
	result := TestResult{
		ValueBefore: current,
		ValueAfter:  current,
	}
	add := func(label string, passed bool, detail string) {
		result.Conditions = append(result.Conditions, ConditionResult{
			Label: label, Passed: passed, Detail: detail,
		})
	}

	add("规则已启用", rule.Enabled, enabledDetail(rule.Enabled))
	add("事件类型", rule.Event == event.Kind, fmt.Sprintf("需要 %s，收到 %s", rule.Event, event.Kind))
	if rule.UserFilter.Enabled {
		uid := int64(0)
		if event.User != nil {
			uid = event.User.UID
		}
		add("指定用户", containsUID(rule.UserFilter.UIDs, uid), fmt.Sprintf("UID %d", uid))
	} else {
		add("用户范围", true, "所有用户")
	}

	multiplier := int64(1)
	switch rule.Event {
	case EventDanmu:
		text := stringValue(event.Data["text"])
		mode := rule.Match.TextMode
		if mode == "" {
			mode = TextContains
		}
		passed := false
		if mode == TextExact {
			passed = text == rule.Match.Text
			add("弹幕原文", passed, fmt.Sprintf("需要完全相同：%s", rule.Match.Text))
		} else {
			passed = strings.Contains(text, rule.Match.Text)
			add("弹幕关键词", passed, fmt.Sprintf("需要包含：%s", rule.Match.Text))
		}
	case EventGift:
		name := stringValue(event.Data["giftName"])
		blindName := stringValue(event.Data["blindGiftName"])
		quantity := int64Value(event.Data["quantity"])
		add("礼物名称", giftNameMatches(name, rule.Match.GiftName) || giftNameMatches(blindName, rule.Match.GiftName),
			fmt.Sprintf("需要 %s，收到礼物 %s / 盲盒 %s", rule.Match.GiftName, name, blindName))
		minQuantity := effectiveMinQuantity(rule.Match.MinQuantity)
		add("最低数量", quantity >= minQuantity,
			fmt.Sprintf("需要至少 %d，收到 %d", minQuantity, quantity))
		multiplier = quantity
	case EventGuard:
		level := int(int64Value(event.Data["guardLevel"]))
		quantity := int64Value(event.Data["quantity"])
		add("舰长等级", level == rule.Match.GuardLevel,
			fmt.Sprintf("需要 %s，收到 %s", guardLevelName(rule.Match.GuardLevel), guardLevelName(level)))
		minQuantity := effectiveMinQuantity(rule.Match.MinQuantity)
		add("最低数量", quantity >= minQuantity,
			fmt.Sprintf("需要至少 %d，收到 %d", minQuantity, quantity))
		multiplier = quantity
	case EventSuperChat:
		amount := int64Value(event.Data["amount"])
		add("最低金额", amount >= rule.Match.MinAmount,
			fmt.Sprintf("需要至少 %d 元，收到 %d 元", rule.Match.MinAmount, amount))
		multiplier = amount
	case EventInteract:
		msgType := int(int64Value(event.Data["msgType"]))
		add("互动类型", msgType == rule.Match.InteractType,
			fmt.Sprintf("需要 %s，收到 %s", interactName(rule.Match.InteractType), interactName(msgType)))
	}
	if multiplier <= 0 {
		multiplier = 0
	}
	result.Multiplier = multiplier

	result.Matched = true
	for _, condition := range result.Conditions {
		if !condition.Passed {
			result.Matched = false
			break
		}
	}
	if !result.Matched {
		return result
	}

	after := current
	switch rule.Action.Type {
	case ActionAdd:
		delta, _ := safeMul(rule.Action.Value, multiplier)
		after, _ = safeAdd(current, delta)
	case ActionSubtract:
		delta, _ := safeMul(rule.Action.Value, multiplier)
		after, _ = safeSub(current, delta)
	case ActionMultiply:
		times := multiplier
		if rule.Event == EventSuperChat {
			times = 1
		}
		result.Multiplier = times
		after, _ = safePowMul(current, rule.Action.Value, times)
	case ActionSet:
		after = rule.Action.Value
	case ActionReset:
		after = 0
	}
	if !rule.Action.AllowNegative && after < 0 {
		after = 0
	}
	result.ValueAfter = after
	result.Delta, _ = safeSub(after, current)
	return result
}

const (
	maxInt64 = int64(^uint64(0) >> 1)
	minInt64 = -maxInt64 - 1
)

func safeMul(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > 0 {
		if b > 0 && a > maxInt64/b {
			return maxInt64, false
		}
		if b < 0 && b < minInt64/a {
			return minInt64, false
		}
	} else {
		if b > 0 && a < minInt64/b {
			return minInt64, false
		}
		if b < 0 && a < maxInt64/b {
			return maxInt64, false
		}
	}
	return a * b, true
}

func safeAdd(a, b int64) (int64, bool) {
	if b > 0 && a > maxInt64-b {
		return maxInt64, false
	}
	if b < 0 && a < minInt64-b {
		return minInt64, false
	}
	return a + b, true
}

func safeSub(a, b int64) (int64, bool) {
	if b == minInt64 {
		if a >= 0 {
			return maxInt64, false
		}
		return a - b, true
	}
	return safeAdd(a, -b)
}

func safePowMul(current, factor, times int64) (int64, bool) {
	if current == 0 || times <= 0 || factor == 1 {
		return current, true
	}
	if factor == 0 {
		return 0, true
	}
	if factor == -1 {
		if times%2 == 1 {
			return safeMul(current, -1)
		}
		return current, true
	}
	after := current
	for i := int64(0); i < times; i++ {
		next, ok := safeMul(after, factor)
		after = next
		if !ok {
			return after, false
		}
	}
	return after, true
}

func ApplyRules(doc Document, event events.Event, current int64) int64 {
	value := current
	for _, rule := range doc.Rules {
		if !rule.Enabled {
			continue
		}
		result := EvaluateRule(rule, event, value)
		if result.Matched {
			value = result.ValueAfter
		}
	}
	return value
}

func containsUID(uids []int64, uid int64) bool {
	for _, candidate := range uids {
		if candidate == uid {
			return true
		}
	}
	return false
}

func giftNameMatches(actual, expected string) bool {
	a := strings.TrimSpace(actual)
	e := strings.TrimSpace(expected)
	return a != "" && e != "" && strings.EqualFold(a, e)
}

func effectiveMinQuantity(value int64) int64 {
	if value <= 0 {
		return 1
	}
	return value
}

func enabledDetail(enabled bool) string {
	if enabled {
		return "已启用"
	}
	return "已停用"
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func int64Value(value any) int64 {
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return clampFloatToInt64(typed)
	case float32:
		return clampFloatToInt64(float64(typed))
	case json.Number:
		if number, err := typed.Int64(); err == nil {
			return number
		}
		if f, err := typed.Float64(); err == nil {
			return clampFloatToInt64(f)
		}
		return 0
	default:
		return 0
	}
}

func clampFloatToInt64(f float64) int64 {
	if math.IsNaN(f) {
		return 0
	}
	if math.IsInf(f, 1) || f >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	if math.IsInf(f, -1) || f <= float64(math.MinInt64) {
		return math.MinInt64
	}
	return int64(f)
}

func guardLevelName(level int) string {
	switch level {
	case 1:
		return "总督"
	case 2:
		return "提督"
	case 3:
		return "舰长"
	default:
		return "未知等级"
	}
}

func interactName(kind int) string {
	switch kind {
	case 1:
		return "入场"
	case 2:
		return "关注"
	case 3:
		return "分享"
	case 4:
		return "特别关注"
	case 5:
		return "互相关注"
	case 6:
		return "点赞"
	default:
		return "未知互动"
	}
}
