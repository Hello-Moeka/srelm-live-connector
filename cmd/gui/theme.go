package main

import (
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

var (
	colorCanvas = walk.RGB(244, 246, 249)
	colorInk    = walk.RGB(28, 35, 48)
	colorMuted  = walk.RGB(101, 112, 130)
	colorNavy   = walk.RGB(19, 27, 43)
	colorNavy2  = walk.RGB(29, 40, 61)
	colorLine   = walk.RGB(218, 223, 231)
	colorAccent = walk.RGB(56, 151, 119)
	colorWarn   = walk.RGB(187, 119, 28)
	colorDanger = walk.RGB(190, 65, 75)
	colorPaper  = walk.RGB(255, 255, 255)

	brushCanvas = SolidColorBrush{Color: colorCanvas}
	brushPaper  = SolidColorBrush{Color: colorPaper}
	brushNavy   = SolidColorBrush{Color: colorNavy}
	brushNavy2  = SolidColorBrush{Color: colorNavy2}
)

var (
	titleFont    = Font{Family: "Segoe UI", PointSize: 18, Bold: true}
	sectionFont  = Font{Family: "Segoe UI", PointSize: 13, Bold: true}
	bodyFont     = Font{Family: "Segoe UI", PointSize: 10}
	smallFont    = Font{Family: "Segoe UI", PointSize: 9}
	emphasisFont = Font{Family: "Segoe UI", PointSize: 10, Bold: true}
)

func statusTextColor(status string) walk.Color {
	switch status {
	case "运行中":
		return colorAccent
	case "异常退出":
		return colorDanger
	case "已停用":
		return colorMuted
	default:
		return colorWarn
	}
}
