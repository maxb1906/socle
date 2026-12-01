package gui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

func TestView(t *testing.T) {
	ex, _ := json.Marshal(cli.Extra{Command: "plan", Mode: "dry-run", Data: json.RawMessage(`{"plan":{"actions":[]}}`)})
	v := View(&cli.Result{Summary: suite.T3("a\nb", "a-nl\nb-nl", "a-en\nb-en"), Extra: ex})
	b, _ := json.Marshal(v)
	s := string(b)
	if !strings.Contains(s, `"data":{"plan"`) || !strings.Contains(s, `"summary":[{"fr":"a","nl":"a-nl","en":"a-en"}`) || v.Command != "plan" {
		t.Fatal(s)
	}
}
