package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"lockchain-base/internal/fsutil"
)

const (
	CurrentOnboardingVersion = 1
	maxOnboardingBytes       = int64(256 << 10)
)

var onboardingTargetIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

type OnboardingStep struct {
	ID            string `json:"id"`
	TargetID      string `json:"targetId"`
	Tab           string `json:"tab,omitempty"`
	Title         string `json:"title"`
	Content       string `json:"content"`
	Tip           string `json:"tip,omitempty"`
	PreferredSide string `json:"preferredSide,omitempty"`
}

type OnboardingGuide struct {
	Version int              `json:"version"`
	Badge   string           `json:"badge,omitempty"`
	Title   string           `json:"title,omitempty"`
	Steps   []OnboardingStep `json:"steps"`
}

// LoadOnboarding 读取插件目录下的可选 onboarding.json。
// 若文件不存在则返回 (nil, nil)，避免影响未提供引导的插件与旧版兼容。
func LoadOnboarding(pluginDir string) (*OnboardingGuide, error) {
	if strings.TrimSpace(pluginDir) == "" {
		return nil, nil
	}
	path := filepath.Join(pluginDir, "onboarding.json")
	if isReparse, err := fsutil.IsReparseOrSymlink(pluginDir); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("检查插件目录属性失败：%w", err)
	} else if err == nil && isReparse {
		return nil, fmt.Errorf("插件目录不允许符号链接或目录联接点")
	}
	if isReparse, err := fsutil.IsReparseOrSymlink(path); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("检查 onboarding.json 属性失败：%w", err)
	} else if err == nil && isReparse {
		return nil, fmt.Errorf("onboarding.json 不允许符号链接或目录联接点")
	}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if fsutil.IsFileInfoReparseOrSymlink(info) || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("onboarding.json 必须是常规文件")
	}
	if info.Size() > maxOnboardingBytes {
		return nil, fmt.Errorf("onboarding.json 超过大小上限 %d KB", maxOnboardingBytes>>10)
	}
	b, err := io.ReadAll(io.LimitReader(file, maxOnboardingBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxOnboardingBytes {
		return nil, fmt.Errorf("onboarding.json 超过大小上限 %d KB", maxOnboardingBytes>>10)
	}
	return parseOnboarding(b)
}

func parseOnboarding(b []byte) (*OnboardingGuide, error) {
	var guide OnboardingGuide
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&guide); err != nil {
		return nil, fmt.Errorf("onboarding.json 不是合法 JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("onboarding.json 只能包含一个 JSON 对象")
		}
		return nil, fmt.Errorf("onboarding.json 不是合法 JSON: %w", err)
	}

	if guide.Version != CurrentOnboardingVersion {
		return nil, fmt.Errorf("onboarding.json version 必须为 %d", CurrentOnboardingVersion)
	}
	if len(guide.Steps) == 0 {
		return nil, fmt.Errorf("onboarding.json steps 不能为空")
	}

	seen := make(map[string]bool, len(guide.Steps))
	for index := range guide.Steps {
		step := &guide.Steps[index]
		step.ID = strings.TrimSpace(step.ID)
		step.TargetID = strings.TrimSpace(step.TargetID)
		step.Tab = strings.TrimSpace(step.Tab)
		step.Title = strings.TrimSpace(step.Title)
		step.Content = strings.TrimSpace(step.Content)
		step.Tip = strings.TrimSpace(step.Tip)
		step.PreferredSide = strings.TrimSpace(step.PreferredSide)

		if step.ID == "" {
			return nil, fmt.Errorf("onboarding.json 第 %d 步缺少 id", index+1)
		}
		if seen[step.ID] {
			return nil, fmt.Errorf("onboarding.json 步骤 id 重复：%s", step.ID)
		}
		seen[step.ID] = true

		if step.TargetID == "" {
			return nil, fmt.Errorf("onboarding.json 步骤 %s 缺少 targetId", step.ID)
		}
		if !onboardingTargetIDPattern.MatchString(step.TargetID) {
			return nil, fmt.Errorf("onboarding.json 步骤 %s 的 targetId 格式无效：%s", step.ID, step.TargetID)
		}
		if step.Title == "" {
			return nil, fmt.Errorf("onboarding.json 步骤 %s 缺少 title", step.ID)
		}
		if step.Content == "" {
			return nil, fmt.Errorf("onboarding.json 步骤 %s 缺少 content", step.ID)
		}
		switch step.Tab {
		case "", "overview", "config", "rules", "files":
		default:
			return nil, fmt.Errorf("onboarding.json 步骤 %s 的 tab 非法：%s", step.ID, step.Tab)
		}
		switch step.PreferredSide {
		case "":
			step.PreferredSide = "bottom"
		case "top", "bottom", "left", "right":
		default:
			return nil, fmt.Errorf("onboarding.json 步骤 %s 的 preferredSide 非法：%s", step.ID, step.PreferredSide)
		}
	}

	guide.Badge = strings.TrimSpace(guide.Badge)
	guide.Title = strings.TrimSpace(guide.Title)
	return &guide, nil
}
