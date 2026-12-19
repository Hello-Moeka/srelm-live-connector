package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOnboardingMissingReturnsNil(t *testing.T) {
	guide, err := LoadOnboarding(t.TempDir())
	if err != nil {
		t.Fatalf("missing onboarding.json should not fail, got: %v", err)
	}
	if guide != nil {
		t.Fatalf("expected nil guide when file missing, got: %+v", guide)
	}
}

func TestLoadOnboardingValidAndDefaults(t *testing.T) {
	dir := t.TempDir()
	raw := "\xEF\xBB\xBF" + `{
  "version": 1,
  "badge": "测试引导",
  "title": "演示插件引导",
  "steps": [
    {
      "id": "step-1",
      "targetId": "plugin-detail-tabs",
      "tab": "overview",
      "title": "第一步",
      "content": "说明内容",
      "tip": "小提示"
    },
    {
      "id": "step-2",
      "targetId": "config-field-mode",
      "tab": "config",
      "title": "第二步",
      "content": "配置内容",
      "preferredSide": "right"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "onboarding.json"), []byte(raw), 0644); err != nil {
		t.Fatalf("write onboarding.json: %v", err)
	}

	guide, err := LoadOnboarding(dir)
	if err != nil {
		t.Fatalf("LoadOnboarding failed: %v", err)
	}
	if guide == nil {
		t.Fatal("expected non-nil guide")
	}
	if guide.Version != 1 || guide.Badge != "测试引导" || guide.Title != "演示插件引导" {
		t.Fatalf("unexpected guide header: %+v", guide)
	}
	if len(guide.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(guide.Steps))
	}
	if guide.Steps[0].PreferredSide != "bottom" {
		t.Fatalf("expected default preferredSide=bottom, got %q", guide.Steps[0].PreferredSide)
	}
	if guide.Steps[1].PreferredSide != "right" {
		t.Fatalf("expected preferredSide=right, got %q", guide.Steps[1].PreferredSide)
	}
}

func TestLoadOnboardingValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "unknown field",
			content: `{"version":1,"unknown":true,"steps":[{"id":"a","targetId":"t","title":"x","content":"y"}]}`,
			wantErr: "不是合法 JSON",
		},
		{
			name:    "invalid version",
			content: `{"version":2,"steps":[{"id":"a","targetId":"t","title":"x","content":"y"}]}`,
			wantErr: "version 必须为 1",
		},
		{
			name:    "empty steps",
			content: `{"version":1,"steps":[]}`,
			wantErr: "steps 不能为空",
		},
		{
			name:    "duplicate id",
			content: `{"version":1,"steps":[{"id":"dup","targetId":"t1","title":"x","content":"y"},{"id":"dup","targetId":"t2","title":"x2","content":"y2"}]}`,
			wantErr: "重复",
		},
		{
			name:    "invalid tab",
			content: `{"version":1,"steps":[{"id":"a","targetId":"t","tab":"unknown","title":"x","content":"y"}]}`,
			wantErr: "tab 非法",
		},
		{
			name:    "invalid preferredSide",
			content: `{"version":1,"steps":[{"id":"a","targetId":"t","preferredSide":"center","title":"x","content":"y"}]}`,
			wantErr: "preferredSide 非法",
		},
		{
			name:    "invalid targetId quote",
			content: `{"version":1,"steps":[{"id":"a","targetId":"bad\"id","title":"x","content":"y"}]}`,
			wantErr: "targetId 格式无效",
		},
		{
			name:    "invalid targetId backslash",
			content: `{"version":1,"steps":[{"id":"a","targetId":"bad\\","title":"x","content":"y"}]}`,
			wantErr: "targetId 格式无效",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "onboarding.json"), []byte(tc.content), 0644); err != nil {
				t.Fatalf("write onboarding.json: %v", err)
			}
			_, err := LoadOnboarding(dir)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestOfficialPluginsOnboardingFilesAreValid(t *testing.T) {
	cases := []struct {
		dir       string
		wantSteps int
	}{
		{dir: filepath.Join("..", "..", "plugins", "srelm-chain"), wantSteps: 9},
		{dir: filepath.Join("..", "..", "plugins", "srelm-leaf"), wantSteps: 4},
		{dir: filepath.Join("..", "..", "plugins", "srelm-bomb"), wantSteps: 5},
	}

	for _, tc := range cases {
		t.Run(filepath.Base(tc.dir), func(t *testing.T) {
			guide, err := LoadOnboarding(tc.dir)
			if err != nil {
				t.Fatalf("LoadOnboarding(%s) failed: %v", tc.dir, err)
			}
			if guide == nil {
				t.Fatalf("expected onboarding.json in %s", tc.dir)
			}
			if len(guide.Steps) != tc.wantSteps {
				t.Fatalf("%s step count = %d, want %d", tc.dir, len(guide.Steps), tc.wantSteps)
			}
		})
	}
}
