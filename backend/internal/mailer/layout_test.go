package mailer

import (
	"strings"
	"testing"
)

func TestMessageBodyPreservesCodesAndEscapesPlainText(t *testing.T) {
	body := messageBody("Confirm <change>", CodeBody("Confirm change", "For A & B", "012345", "5 minutes"), "")
	for _, want := range []string{"Snapyshops", "012345", "5 minutes", "A &amp; B", "Confirm &lt;change&gt;", "https://snapyshops.com/help"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if plain := messageBody("Notice", "", "<script>\nHello"); !strings.Contains(plain, "&lt;script&gt;<br>Hello") {
		t.Fatal("plain-text notice was not safely formatted")
	}
}
