package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const EventRulesSchemaVersion = 1

const (
	RuleEventDanmu     = "danmu"
	RuleEventGift      = "gift"
	RuleEventGuard     = "guard"
	RuleEventSuperChat = "superchat"
	RuleEventInteract  = "interact"
)

const (
	RuleTextContains = "contains"
	RuleTextExact    = "exact"
)

const (
	RuleActionAdd      = "add"
	RuleActionSubtract = "subtract"
	RuleActionSet      = "set"
	RuleActionReset    = "reset"
)

type EventRulesDocument struct {
	SchemaVersion int    `json:"schemaVersion"`
	Rules         []Rule `json:"rules"`
}

type Rule struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Enabled    bool           `json:"enabled"`
	Event      string         `json:"event"`
	UserFilter RuleUserFilter `json:"userFilter"`
	Match      RuleMatch      `json:"match"`
	Action     RuleAction     `json:"action"`
}

type RuleUserFilter struct {
	Enabled bool    `json:"enabled"`
	UIDs    []int64 `json:"uids,omitempty"`
}

type RuleMatch struct {
	Text         string `json:"text,omitempty"`
	TextMode     string `json:"textMode,omitempty"`
	GiftName     string `json:"giftName,omitempty"`
	MinQuantity  int64  `json:"minQuantity,omitempty"`
	GuardLevel   int    `json:"guardLevel,omitempty"`
	MinAmount    int64  `json:"minAmount,omitempty"`
	InteractType int    `json:"interactType,omitempty"`
}

type RuleAction struct {
	Type          string `json:"type"`
	Value         int64  `json:"value,omitempty"`
	AllowNegative bool   `json:"allowNegative"`
}

type RuleTestInput struct {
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

type RuleConditionResult struct {
	Label  string `json:"label"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type RuleTestResult struct {
	Matched     bool                  `json:"matched"`
	Conditions  []RuleConditionResult `json:"conditions"`
	ValueBefore int64                 `json:"valueBefore"`
	ValueAfter  int64                 `json:"valueAfter"`
	Delta       int64                 `json:"delta"`
	Multiplier  int64                 `json:"multiplier"`
}

// InboundEvent uses tolerant reading (never DisallowUnknownFields).
type InboundEvent struct {
	SchemaVersion int            `json:"schemaVersion"`
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Source        string         `json:"source"`
	TS            string         `json:"ts"`
	Room          string         `json:"room,omitempty"`
	User          *InboundUser   `json:"user,omitempty"`
	Data          map[string]any `json:"data"`
}

type InboundUser struct {
	UID   int64  `json:"uid"`
	UName string `json:"uname"`
	Face  string `json:"face,omitempty"`
}

func defaultEventRulesDocument() EventRulesDocument {
	return EventRulesDocument{
		SchemaVersion: EventRulesSchemaVersion,
		Rules:         []Rule{},
	}
}

func ValidateRulesDocument(doc EventRulesDocument) []error {
	var errs []error
	if doc.SchemaVersion != EventRulesSchemaVersion {
		errs = append(errs, fmt.Errorf("规则 schemaVersion 必须为 %d", EventRulesSchemaVersion))
	}
	seenIDs := map[string]bool{}
	for idx, rule := range doc.Rules {
		if strings.TrimSpace(rule.ID) == "" {
			errs = append(errs, fmt.Errorf("第 %d 条规则缺少 id", idx+1))
		} else if seenIDs[rule.ID] {
			errs = append(errs, fmt.Errorf("规则 id %q 重复", rule.ID))
		} else {
			seenIDs[rule.ID] = true
		}
		errs = append(errs, validateSingleRule(rule, idx)...)
	}
	return errs
}

func validateSingleRule(rule Rule, idx int) []error {
	var errs []error
	label := strings.TrimSpace(rule.Title)
	if label == "" {
		label = fmt.Sprintf("第 %d 条规则", idx+1)
	}
	switch rule.Event {
	case RuleEventDanmu, RuleEventGift, RuleEventGuard, RuleEventSuperChat, RuleEventInteract:
	default:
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
	case RuleEventDanmu:
		if strings.TrimSpace(rule.Match.Text) == "" {
			errs = append(errs, fmt.Errorf("%s：弹幕内容不能为空", label))
		}
		mode := rule.Match.TextMode
		if mode == "" {
			mode = RuleTextContains
		}
		if mode != RuleTextContains && mode != RuleTextExact {
			errs = append(errs, fmt.Errorf("%s：弹幕匹配方式无效", label))
		}
	case RuleEventGift:
		if strings.TrimSpace(rule.Match.GiftName) == "" {
			errs = append(errs, fmt.Errorf("%s：礼物名称不能为空", label))
		}
		if rule.Match.MinQuantity < 0 {
			errs = append(errs, fmt.Errorf("%s：最低数量不能为负数", label))
		}
	case RuleEventGuard:
		if rule.Match.GuardLevel < 1 || rule.Match.GuardLevel > 3 {
			errs = append(errs, fmt.Errorf("%s：必须选择舰长、提督或总督", label))
		}
		if rule.Match.MinQuantity < 0 {
			errs = append(errs, fmt.Errorf("%s：最低数量不能为负数", label))
		}
	case RuleEventSuperChat:
		if rule.Match.MinAmount < 0 {
			errs = append(errs, fmt.Errorf("%s：最低金额不能为负数", label))
		}
	case RuleEventInteract:
		if rule.Match.InteractType < 1 || rule.Match.InteractType > 6 {
			errs = append(errs, fmt.Errorf("%s：必须选择互动类型", label))
		}
	}
	switch rule.Action.Type {
	case RuleActionAdd, RuleActionSubtract:
		if rule.Action.Value <= 0 {
			errs = append(errs, fmt.Errorf("%s：增加或减少的数值必须是大于 0 的整数", label))
		}
	case RuleActionSet:
		if rule.Action.Value == 0 {
			errs = append(errs, fmt.Errorf("%s：设置固定值必须填写非零整数", label))
		}
	case RuleActionReset:
	default:
		errs = append(errs, fmt.Errorf("%s：不支持的结果动作 %q", label, rule.Action.Type))
	}
	return errs
}

func loadRulesDocument(dataDir string) (EventRulesDocument, error) {
	if strings.TrimSpace(dataDir) == "" {
		return defaultEventRulesDocument(), nil
	}
	path := filepath.Join(dataDir, "rules.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultEventRulesDocument(), nil
		}
		return defaultEventRulesDocument(), err
	}
	raw = trimUTF8BOM(raw)
	if len(strings.TrimSpace(string(raw))) == 0 {
		return defaultEventRulesDocument(), nil
	}
	var doc EventRulesDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return defaultEventRulesDocument(), fmt.Errorf("invalid rules json: %w", err)
	}
	if doc.Rules == nil {
		doc.Rules = []Rule{}
	}
	if errs := ValidateRulesDocument(doc); len(errs) > 0 {
		return defaultEventRulesDocument(), errs[0]
	}
	return doc, nil
}

func saveRulesDocument(dataDir string, doc EventRulesDocument) error {
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = EventRulesSchemaVersion
	}
	if doc.Rules == nil {
		doc.Rules = []Rule{}
	}
	if errs := ValidateRulesDocument(doc); len(errs) > 0 {
		return errs[0]
	}
	if strings.TrimSpace(dataDir) == "" {
		return nil
	}
	path := filepath.Join(dataDir, "rules.json")
	if prev, err := os.ReadFile(path); err == nil && len(prev) > 0 {
		_ = writeFileAtomic(path+".bak", prev, 0o644)
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(encoded, '\n'), 0o644)
}

func EvaluateRule(rule Rule, ev InboundEvent, current int64) RuleTestResult {
	result := RuleTestResult{
		ValueBefore: current,
		ValueAfter:  current,
	}
	add := func(label string, passed bool, detail string) {
		result.Conditions = append(result.Conditions, RuleConditionResult{
			Label:  label,
			Passed: passed,
			Detail: detail,
		})
	}
	enabledText := "已停用"
	if rule.Enabled {
		enabledText = "已启用"
	}
	add("规则已启用", rule.Enabled, enabledText)
	add("事件类型", rule.Event == ev.Kind, fmt.Sprintf("需要 %s，收到 %s", rule.Event, ev.Kind))

	if rule.UserFilter.Enabled {
		var uid int64
		if ev.User != nil {
			uid = ev.User.UID
		}
		matchedUID := false
		for _, candidate := range rule.UserFilter.UIDs {
			if candidate == uid {
				matchedUID = true
				break
			}
		}
		add("指定用户", matchedUID, fmt.Sprintf("UID %d", uid))
	} else {
		add("用户范围", true, "所有用户")
	}

	multiplier := int64(1)
	switch rule.Event {
	case RuleEventDanmu:
		text := stringFromMap(ev.Data, "text")
		mode := rule.Match.TextMode
		if mode == "" {
			mode = RuleTextContains
		}
		if mode == RuleTextExact {
			add("弹幕原文", text == rule.Match.Text, fmt.Sprintf("需要完全相同：%s", rule.Match.Text))
		} else {
			add("弹幕关键词", strings.Contains(text, rule.Match.Text), fmt.Sprintf("需要包含：%s", rule.Match.Text))
		}
	case RuleEventGift:
		name := stringFromMap(ev.Data, "giftName")
		blindName := stringFromMap(ev.Data, "blindGiftName")
		qty := int64FromMap(ev.Data, "quantity")
		giftMatched := name == rule.Match.GiftName || (blindName != "" && blindName == rule.Match.GiftName)
		add("礼物名称", giftMatched, fmt.Sprintf("需要 %s，收到礼物 %s / 盲盒 %s", rule.Match.GiftName, name, blindName))
		minQty := rule.Match.MinQuantity
		if minQty <= 0 {
			minQty = 1
		}
		add("最低数量", qty >= minQty, fmt.Sprintf("需要至少 %d，收到 %d", minQty, qty))
		multiplier = qty
	case RuleEventGuard:
		level := int(int64FromMap(ev.Data, "guardLevel"))
		qty := int64FromMap(ev.Data, "quantity")
		add("舰长等级", level == rule.Match.GuardLevel, fmt.Sprintf("需要 %s，收到 %s", ruleGuardName(rule.Match.GuardLevel), ruleGuardName(level)))
		minQty := rule.Match.MinQuantity
		if minQty <= 0 {
			minQty = 1
		}
		add("最低数量", qty >= minQty, fmt.Sprintf("需要至少 %d，收到 %d", minQty, qty))
		multiplier = qty
	case RuleEventSuperChat:
		amount := int64FromMap(ev.Data, "amount")
		add("最低金额", amount >= rule.Match.MinAmount, fmt.Sprintf("需要至少 %d 元，收到 %d 元", rule.Match.MinAmount, amount))
		multiplier = amount
	case RuleEventInteract:
		msgType := int(int64FromMap(ev.Data, "msgType"))
		add("互动类型", msgType == rule.Match.InteractType, fmt.Sprintf("需要 %s，收到 %s", ruleInteractName(rule.Match.InteractType), ruleInteractName(msgType)))
	}

	if multiplier < 0 {
		multiplier = 0
	}
	result.Multiplier = multiplier

	result.Matched = true
	for _, c := range result.Conditions {
		if !c.Passed {
			result.Matched = false
			break
		}
	}
	if !result.Matched {
		return result
	}

	after := current
	switch rule.Action.Type {
	case RuleActionAdd:
		delta, _ := safeMul64(rule.Action.Value, multiplier)
		after, _ = safeAdd64(current, delta)
	case RuleActionSubtract:
		delta, _ := safeMul64(rule.Action.Value, multiplier)
		after, _ = safeSub64(current, delta)
	case RuleActionSet:
		after = rule.Action.Value
	case RuleActionReset:
		after = 0
	}
	if !rule.Action.AllowNegative && after < 0 {
		after = 0
	}
	result.ValueAfter = after
	result.Delta, _ = safeSub64(after, current)
	return result
}

func ApplyRules(doc EventRulesDocument, ev InboundEvent, current int64) (int64, []Rule) {
	val := current
	var matched []Rule
	for _, rule := range doc.Rules {
		if !rule.Enabled {
			continue
		}
		res := EvaluateRule(rule, ev, val)
		if res.Matched {
			val = res.ValueAfter
			matched = append(matched, rule)
		}
	}
	return val, matched
}

func testInputToEvent(input RuleTestInput, ruleEvent string) InboundEvent {
	data := map[string]any{}
	switch ruleEvent {
	case RuleEventDanmu:
		data["text"] = input.Text
	case RuleEventGift:
		data["giftName"] = input.GiftName
		data["blindGiftName"] = input.BlindGiftName
		qty := input.Quantity
		if qty <= 0 {
			qty = 1
		}
		data["quantity"] = qty
	case RuleEventGuard:
		data["guardLevel"] = input.GuardLevel
		qty := input.Quantity
		if qty <= 0 {
			qty = 1
		}
		data["quantity"] = qty
	case RuleEventSuperChat:
		data["amount"] = input.Amount
		data["text"] = input.Text
	case RuleEventInteract:
		data["msgType"] = input.InteractType
	}
	return InboundEvent{
		SchemaVersion: 1,
		ID:            "test-rule-preview",
		Kind:          ruleEvent,
		Source:        "test",
		User: &InboundUser{
			UID:   input.UID,
			UName: input.UName,
		},
		Data: data,
	}
}

const (
	maxI64 = int64(^uint64(0) >> 1)
	minI64 = -maxI64 - 1
)

func safeMul64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > 0 {
		if b > 0 && a > maxI64/b {
			return maxI64, false
		}
		if b < 0 && b < minI64/a {
			return minI64, false
		}
	} else {
		if b > 0 && a < minI64/b {
			return minI64, false
		}
		if b < 0 && a < maxI64/b {
			return maxI64, false
		}
	}
	return a * b, true
}

func safeAdd64(a, b int64) (int64, bool) {
	if b > 0 && a > maxI64-b {
		return maxI64, false
	}
	if b < 0 && a < minI64-b {
		return minI64, false
	}
	return a + b, true
}

func safeSub64(a, b int64) (int64, bool) {
	if b == minI64 {
		if a >= 0 {
			return maxI64, false
		}
		return a - b, true
	}
	return safeAdd64(a, -b)
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func int64FromMap(m map[string]any, key string) int64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		if math.IsNaN(v) {
			return 0
		}
		if math.IsInf(v, 1) || v >= float64(maxI64) {
			return maxI64
		}
		if math.IsInf(v, -1) || v <= float64(minI64) {
			return minI64
		}
		return int64(v)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		if f, err := v.Float64(); err == nil {
			return int64(f)
		}
	}
	return 0
}

func ruleGuardName(level int) string {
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

func ruleInteractName(kind int) string {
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
