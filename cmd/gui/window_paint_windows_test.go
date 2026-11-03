//go:build windows

package main

import "testing"

func TestShouldClipWalkContainer(t *testing.T) {
	for _, className := range []string{
		`\o/ Walk_Dialog_Class`,
		`\o/ Walk_Composite_Class`,
		`\o/ Walk_GroupBox_Class`,
		`\o/ Walk_ScrollView_Class`,
		`\o/ Walk_TabPage_Class`,
		`\o/ Walk_TabWidget_Class`,
	} {
		if !shouldClipWalkContainer(className) {
			t.Fatalf("shouldClipWalkContainer(%q) = false", className)
		}
	}
	for _, className := range []string{
		`\o/ Walk_PushButton_Class`,
		`\o/ Walk_TableView_Class`,
		`SysListView32`,
	} {
		if shouldClipWalkContainer(className) {
			t.Fatalf("shouldClipWalkContainer(%q) = true", className)
		}
	}
}
