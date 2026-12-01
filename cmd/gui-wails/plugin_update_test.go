package main

import "testing"

func TestValidatePluginUpdateVersion(t *testing.T) {
	tests := []struct {
		name    string
		current string
		target  string
		wantErr bool
	}{
		{name: "upgrade", current: "1.1.3", target: "1.1.4"},
		{name: "same version", current: "1.1.4", target: "1.1.4", wantErr: true},
		{name: "downgrade", current: "1.2.0", target: "1.1.9", wantErr: true},
		{name: "invalid current", current: "dev", target: "1.1.4", wantErr: true},
		{name: "invalid target", current: "1.1.3", target: "latest", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validatePluginUpdateVersion(test.current, test.target)
			if test.wantErr && err == nil {
				t.Fatal("expected version validation error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected version validation error: %v", err)
			}
		})
	}
}

func TestPluginUpdateDialogUsesWailsWindowsResult(t *testing.T) {
	if !pluginUpdateDialogConfirmed("Yes") {
		t.Fatal("Wails Windows Yes result must confirm the update")
	}
	for _, result := range []string{"No", "Cancel", "", "更新", "是"} {
		if pluginUpdateDialogConfirmed(result) {
			t.Fatalf("non-Yes result %q must not confirm the update", result)
		}
	}
}
