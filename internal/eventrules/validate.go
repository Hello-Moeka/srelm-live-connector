package eventrules

import (
	"fmt"
	"sort"
	"strings"
)

func ValidateDocument(doc Document) []error {
	var errs []error
	if doc.SchemaVersion != SchemaVersion {
		errs = append(errs, fmt.Errorf("规则 schemaVersion 必须为 %d", SchemaVersion))
	}
	seenIDs := map[string]bool{}
	for index, rule := range doc.Rules {
		trimmedID := strings.TrimSpace(rule.ID)
		if trimmedID == "" {
			errs = append(errs, fmt.Errorf("第 %d 条规则缺少 id", index+1))
		} else if seenIDs[trimmedID] {
			errs = append(errs, fmt.Errorf("规则 id %q 重复", trimmedID))
		} else {
			seenIDs[trimmedID] = true
		}
		errs = append(errs, validateRule(rule, index)...)
	}
	return errs
}

func validateRule(rule Rule, index int) []error {
	var errs []error
	label := strings.TrimSpace(rule.Title)
	if label == "" {
		label = fmt.Sprintf("第 %d 条规则", index+1)
	}
	if !validEvent(rule.Event) {
		errs = append(errs, fmt.Errorf("%s：不支持的事件类型 %q", label, rule.Event))
	}
	if rule.UserFilter.Enabled {
		if len(rule.UserFilter.UIDs) == 0 {
			errs = append(errs, fmt.Errorf("%s：开启用户匹配后至少填写一个 UID", label))
		}
		seen := map[int64]bool{}
		for _, uid := range rule.UserFilter.UIDs {
			if uid <= 0 {
				errs = append(errs, fmt.Errorf("%s：UID 必须是正整数", label))
				continue
			}
			if seen[uid] {
				errs = append(errs, fmt.Errorf("%s：UID %d 重复", label, uid))
			}
			seen[uid] = true
		}
	}
	switch rule.Event {
	case EventDanmu:
		if strings.TrimSpace(rule.Match.Text) == "" {
			errs = append(errs, fmt.Errorf("%s：弹幕内容不能为空", label))
		}
		mode := rule.Match.TextMode
		if mode == "" {
			mode = TextContains
		}
		if mode != TextContains && mode != TextExact {
			errs = append(errs, fmt.Errorf("%s：弹幕匹配方式无效", label))
		}
	case EventGift:
		if strings.TrimSpace(rule.Match.GiftName) == "" {
			errs = append(errs, fmt.Errorf("%s：礼物名称不能为空", label))
		}
		if rule.Match.MinQuantity < 0 {
			errs = append(errs, fmt.Errorf("%s：最低数量不能为负数", label))
		}
	case EventGuard:
		if rule.Match.GuardLevel < 1 || rule.Match.GuardLevel > 3 {
			errs = append(errs, fmt.Errorf("%s：必须选择舰长、提督或总督", label))
		}
		if rule.Match.MinQuantity < 0 {
			errs = append(errs, fmt.Errorf("%s：最低数量不能为负数", label))
		}
	case EventSuperChat:
		if rule.Match.MinAmount < 0 {
			errs = append(errs, fmt.Errorf("%s：最低金额不能为负数", label))
		}
	case EventInteract:
		if rule.Match.InteractType < 1 || rule.Match.InteractType > 6 {
			errs = append(errs, fmt.Errorf("%s：必须选择互动类型", label))
		}
	}
	switch rule.Action.Type {
	case ActionAdd, ActionSubtract:
		if rule.Action.Value <= 0 {
			errs = append(errs, fmt.Errorf("%s：增加或减少的数值必须是大于 0 的整数", label))
		}
	case ActionMultiply:
		if rule.Action.Value < 2 {
			errs = append(errs, fmt.Errorf("%s：翻倍/乘倍的倍率必须是大于等于 2 的整数", label))
		}
	case ActionSet:
		if rule.Action.Value == 0 {
			errs = append(errs, fmt.Errorf("%s：设置固定值必须填写非零整数；如需归零请选择清零动作", label))
		}
	case ActionReset:
	default:
		errs = append(errs, fmt.Errorf("%s：不支持的结果动作 %q", label, rule.Action.Type))
	}
	return errs
}

func Warnings(doc Document) []string {
	var warnings []string
	for i := 0; i < len(doc.Rules); i++ {
		for j := i + 1; j < len(doc.Rules); j++ {
			a, b := doc.Rules[i], doc.Rules[j]
			if !rulesCanOverlap(a, b) {
				continue
			}
			warnings = append(warnings, fmt.Sprintf(
				"规则 %q 与 %q 的条件可能重叠，同一事件可能同时触发",
				ruleDisplayName(a, i),
				ruleDisplayName(b, j),
			))
		}
	}
	sort.Strings(warnings)
	return warnings
}

func rulesCanOverlap(a, b Rule) bool {
	if !a.Enabled || !b.Enabled || a.Event != b.Event {
		return false
	}
	if !userFiltersOverlap(a.UserFilter, b.UserFilter) {
		return false
	}
	switch a.Event {
	case EventGift:
		return strings.EqualFold(strings.TrimSpace(a.Match.GiftName), strings.TrimSpace(b.Match.GiftName))
	case EventGuard:
		return a.Match.GuardLevel == b.Match.GuardLevel
	case EventInteract:
		return a.Match.InteractType == b.Match.InteractType
	case EventSuperChat:
		return true
	case EventDanmu:
		modeA := a.Match.TextMode
		if modeA == "" {
			modeA = TextContains
		}
		modeB := b.Match.TextMode
		if modeB == "" {
			modeB = TextContains
		}
		textA := strings.ToLower(strings.TrimSpace(a.Match.Text))
		textB := strings.ToLower(strings.TrimSpace(b.Match.Text))
		if textA == textB {
			return true
		}
		if modeA == TextContains && modeB == TextContains {
			return true
		}
		if modeA == TextExact && modeB == TextContains && textB != "" && strings.Contains(textA, textB) {
			return true
		}
		if modeB == TextExact && modeA == TextContains && textA != "" && strings.Contains(textB, textA) {
			return true
		}
		return false
	default:
		return false
	}
}

func userFiltersOverlap(a, b UserFilter) bool {
	if !a.Enabled || !b.Enabled {
		return true
	}
	set := make(map[int64]bool, len(a.UIDs))
	for _, uid := range a.UIDs {
		set[uid] = true
	}
	for _, uid := range b.UIDs {
		if set[uid] {
			return true
		}
	}
	return false
}

func ruleDisplayName(rule Rule, index int) string {
	if strings.TrimSpace(rule.Title) != "" {
		return rule.Title
	}
	return fmt.Sprintf("第 %d 条规则", index+1)
}

func validEvent(kind string) bool {
	switch kind {
	case EventDanmu, EventGift, EventGuard, EventSuperChat, EventInteract:
		return true
	default:
		return false
	}
}
