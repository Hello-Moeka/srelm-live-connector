package main

import (
	"testing"

	. "github.com/lxn/walk/declarative"
)

func TestPageIntroWithActionPinsButtonSize(t *testing.T) {
	intro := pageIntroWithAction("标题", "说明", PushButton{
		Text:    "操作",
		MinSize: Size{Width: 92, Height: 34},
	})
	if len(intro.Children) == 0 {
		t.Fatal("page intro has no title row")
	}
	titleRow, ok := intro.Children[0].(Composite)
	if !ok {
		t.Fatal("page intro title row is not a Composite")
	}
	for _, child := range titleRow.Children {
		button, ok := child.(PushButton)
		if !ok {
			continue
		}
		if button.MaxSize.Width != 92 || button.MaxSize.Height != 34 {
			t.Fatalf("page intro button MaxSize = %#v, want 92x34", button.MaxSize)
		}
		return
	}
	t.Fatal("page intro title row did not contain a PushButton")
}

func TestActionFooterPinsButtonSize(t *testing.T) {
	footer := actionFooter("保存后重载", PushButton{
		Text:    "保存",
		MinSize: Size{Width: 120, Height: 38},
	})
	for _, child := range footer.Children {
		button, ok := child.(PushButton)
		if !ok {
			continue
		}
		if button.MaxSize.Width != 120 || button.MaxSize.Height != 38 {
			t.Fatalf("action footer button MaxSize = %#v, want 120x38", button.MaxSize)
		}
		return
	}
	t.Fatal("action footer did not contain a PushButton")
}

func TestCompositeHelpersEnableDoubleBuffering(t *testing.T) {
	intro, ok := pageIntro("标题", "说明").(Composite)
	if !ok {
		t.Fatal("page intro is not a Composite")
	}
	if !intro.DoubleBuffering {
		t.Fatal("page intro must enable double buffering")
	}
	panel := paperPanel(nil)
	if !panel.DoubleBuffering {
		t.Fatal("paper panel must enable double buffering")
	}
	row := buttonRow()
	if !row.DoubleBuffering {
		t.Fatal("button row must enable double buffering")
	}
}
