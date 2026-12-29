package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestFormalAPIVouchersRemainValid(t *testing.T) {
	paths, e := filepath.Glob("provider-configs/v1/api-examples/*.voucher.json")
	if e != nil || len(paths) != 13 {
		t.Fatal("expected 13 unchanged public vouchers")
	}
	for _, p := range paths {
		b, e := os.ReadFile(p)
		if e != nil || len(b) > 999 {
			t.Fatal("invalid public form size")
		}
		var v map[string]any
		if json.Unmarshal(b, &v) != nil {
			t.Fatal("bad exact public voucher")
		}
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(filepath.Base(p), e)
		}
		config, _ := json.Marshal(c)
		fmt.Printf("PARITY\t%s\t%x\t%s\t%s\n", filepath.Base(p), sha256.Sum256(config), groupKey(c), deviceNumber(c, c.SourceID))
	}
}
