package main

import (
	"testing"
)

func TestSingleInstanceIDIsStable(t *testing.T) {
	if got := singleInstanceID(); got != "SrelmBilibiliConnector" {
		t.Fatalf("单实例 ID = %q", got)
	}
}
