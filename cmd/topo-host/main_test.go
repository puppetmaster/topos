package main

import (
	"strings"
	"testing"
)

func TestUsageAndConfig(t *testing.T) {
	if err := run(nil); err != nil {
		t.Errorf("sans argument : %v", err)
	}
	if err := run([]string{"version"}); err != nil {
		t.Errorf("version : %v", err)
	}
	t.Setenv("TOPO_HOST_DB", "")
	if err := run([]string{"migrate-db"}); err == nil || !strings.Contains(err.Error(), "TOPO_HOST_DB") {
		t.Errorf("base absente : %v", err)
	}
}
