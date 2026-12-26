package web

import (
	"os"
	"strings"
	"testing"
)

func TestSodaQRLoginUIIncludesSMSFlow(t *testing.T) {
	jsBytes, err := os.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	if got := sourceLabel("soda"); got != "汽水音乐" {
		t.Fatalf("soda label = %q", got)
	}
	js := string(jsBytes)
	for _, want := range []string{
		`QR_LOGIN_SOURCES.has(source)`,
		"function sendSodaSMSCode()",
		"function validateSodaSMSCode()",
		"need_sms",
		"token, action, encryptUID, verifyParams",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing %q", want)
		}
	}

	modalBytes, err := os.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("read modals.html: %v", err)
	}
	modal := string(modalBytes)
	for _, want := range []string{"qrLoginSMSPanel", "qrLoginSMSCode", "sendSodaSMSCode()", "validateSodaSMSCode()"} {
		if !strings.Contains(modal, want) {
			t.Fatalf("modals.html missing %q", want)
		}
	}

	cssBytes, err := os.ReadFile("templates/static/css/style.css")
	if err != nil {
		t.Fatalf("read style.css: %v", err)
	}
	if !strings.Contains(string(cssBytes), ".qr-login-sms") {
		t.Fatal("style.css missing qr-login-sms styles")
	}
}
