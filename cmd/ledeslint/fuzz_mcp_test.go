package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func FuzzMCPFraming(f *testing.F) {
	f.Add([]byte("Content-Length: 40\r\n\r\n{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}"))
	f.Add([]byte("Content-Type: application/json\r\nContent-Length: 2\r\n\r\n{}"))
	f.Add([]byte("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n"))
	f.Add([]byte("X-Bad: foo\r\nX-Bad: bar\r\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64*1024 {
			return
		}
		_, _, _ = readMCPMessage(bufio.NewReader(bytes.NewReader(data)))
	})
}

func TestMetadataSyncAcrossCLIMCPAndAction(t *testing.T) {
	wantProfiles := []string{"standard", "legaltracker", "counsellink", "tymetrix360", "brightflag", "simplelegal", "onit", "collaborati", "legalx"}
	toolsRaw, err := json.Marshal(mcpToolsList())
	if err != nil {
		t.Fatalf("marshal mcpToolsList: %v", err)
	}
	toolsStr := string(toolsRaw)
	actionRaw, err := os.ReadFile("../../action.yml")
	if err != nil {
		t.Fatalf("read action.yml: %v", err)
	}
	actionStr := string(actionRaw)
	for _, p := range wantProfiles {
		if !strings.Contains(toolsStr, p) {
			t.Errorf("mcpToolsList missing profile %q", p)
		}
		if !strings.Contains(actionStr, p) {
			t.Errorf("action.yml missing profile %q", p)
		}
	}
	if !strings.Contains(toolsStr, "A101-A114") || !strings.Contains(toolsStr, "E101-E131") {
		t.Errorf("mcpToolsList UTBMS ranges out of sync: %s", toolsStr)
	}
}
