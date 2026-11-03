package main

import (
	. "github.com/lxn/walk/declarative"
)

func pageIntro(title, description string) Widget {
	return pageIntroLayout(title, description, nil)
}

func pageIntroWithAction(title, description string, action PushButton) Composite {
	action = pinButtonSize(action)
	return pageIntroLayout(title, description, &action)
}

func pageIntroLayout(title, description string, action *PushButton) Composite {
	titleRow := []Widget{
		Label{Text: title, Font: titleFont, TextColor: colorInk},
		HSpacer{},
	}
	if action != nil {
		titleRow = append(titleRow, *action)
	}
	return Composite{
		DoubleBuffering: true,
		Layout:          VBox{MarginsZero: true, Spacing: 4, Alignment: AlignHNearVFar},
		Children: []Widget{
			Composite{
				DoubleBuffering: true,
				Layout:          HBox{MarginsZero: true, Spacing: 10, Alignment: AlignHNearVCenter},
				Children:        titleRow,
			},
			TextLabel{
				Text:      description,
				MinSize:   Size{Width: 1},
				Font:      bodyFont,
				TextColor: colorMuted,
			},
		},
	}
}

func actionFooter(hint string, button PushButton) Composite {
	button = pinButtonSize(button)
	return Composite{
		DoubleBuffering: true,
		Layout:          HBox{MarginsZero: true, Spacing: 10, Alignment: AlignHFarVCenter},
		Children: []Widget{
			Label{Text: hint, Font: smallFont, TextColor: colorMuted, StretchFactor: 1},
			HSpacer{},
			button,
		},
	}
}

func pinButtonSize(button PushButton) PushButton {
	if button.MaxSize.Width == 0 {
		button.MaxSize.Width = button.MinSize.Width
	}
	if button.MaxSize.Height == 0 {
		button.MaxSize.Height = button.MinSize.Height
	}
	return button
}

func paperPanel(children []Widget) Composite {
	return Composite{
		Background:      brushPaper,
		DoubleBuffering: true,
		Layout: VBox{
			Margins:   Margins{Left: 20, Top: 18, Right: 20, Bottom: 18},
			Spacing:   12,
			Alignment: AlignHNearVFar,
		},
		Children: children,
	}
}

func buttonRow(children ...Widget) Composite {
	items := make([]Widget, 0, len(children)+1)
	items = append(items, HSpacer{})
	items = append(items, children...)
	return Composite{
		DoubleBuffering: true,
		Layout: HBox{
			MarginsZero: true,
			Spacing:     8,
			Alignment:   AlignHFarVCenter,
		},
		Children: items,
	}
}

func buttonRowLeft(children ...Widget) Composite {
	items := make([]Widget, 0, len(children)+1)
	items = append(items, children...)
	items = append(items, HSpacer{})
	return Composite{
		DoubleBuffering: true,
		Layout: HBox{
			MarginsZero: true,
			Spacing:     8,
			Alignment:   AlignHNearVCenter,
		},
		Children: items,
	}
}
