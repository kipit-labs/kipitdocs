package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"

	"github.com/kipit-labs/kipitdocs/internal/config"
)

// Bo moves to another address: the link mailed there makes the change, only signed in to the account that asked; the
// old address is told, and only the new one signs in.
func TestJourneyChangeEmailByLink(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitdocs <spend@kipitdocs.test>"
	})
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitdocs.test", "Bo")
	want(t, "wrong password", changeEmail(bo, "new@kipitdocs.test", "a guess"), http.StatusBadRequest, "wrong_password")
	want(t, "taken", changeEmail(bo, "admin@kipitdocs.test", password), http.StatusConflict, "email_taken")
	want(t, "ask", changeEmail(bo, "New@kipitdocs.test", password), http.StatusAccepted)
	to, subject, body := text(t, <-srv.Messages)
	link, token, _ := strings.Cut(linkIn(t, body), "#token=")
	if to != "<new@kipitdocs.test>" || subject != "Confirm your new email for kipitdocs" || link != "http://kipitdocs.test/confirm-email" {
		t.Fatalf("link emailed to %q: %q %q", to, subject, body)
	}
	if got := emailOf(t, bo); got != "bo@kipitdocs.test" {
		t.Errorf("before the link is opened: %q", got)
	}

	confirm := func(c *client) response {
		return c.do("POST", "/api/me/email/confirm", map[string]string{"token": token}, nil)
	}
	want(t, "signed out", confirm(app.client(t)), http.StatusUnauthorized, "signed_out")
	want(t, "another account", confirm(admin), http.StatusBadRequest, "invalid_email_change")
	want(t, "confirm", confirm(bo), http.StatusOK)
	want(t, "link used", confirm(bo), http.StatusBadRequest, "invalid_email_change")
	app.wait()
	if to, subject, _ := text(t, <-srv.Messages); to != "<bo@kipitdocs.test>" || subject != "Your kipitdocs email was changed" {
		t.Errorf("notice to %q: %q", to, subject)
	}
	signsInOnlyWith(t, app, "new@kipitdocs.test", "bo@kipitdocs.test")
}

// Without a mail server the change is made at once.
func TestJourneyChangeEmailWithoutMail(t *testing.T) {
	app := newTestApp(t)
	bo := app.join(t, app.setUp(t), "bo@kipitdocs.test", "Bo")
	want(t, "wrong password", changeEmail(bo, "new@kipitdocs.test", "a guess"), http.StatusBadRequest, "wrong_password")
	want(t, "change", changeEmail(bo, "new@kipitdocs.test", password), http.StatusOK)
	if got := emailOf(t, bo); got != "new@kipitdocs.test" {
		t.Errorf("email = %q", got)
	}
	signsInOnlyWith(t, app, "new@kipitdocs.test", "bo@kipitdocs.test")
}

func changeEmail(c *client, email, password string) response {
	return c.do("PUT", "/api/me/email", map[string]string{"email": email, "password": password}, nil)
}

func emailOf(t *testing.T, c *client) string {
	t.Helper()
	var me struct{ Email string }
	want(t, "me", c.do("GET", "/api/me", nil, &me), http.StatusOK)
	return me.Email
}

func signsInOnlyWith(t *testing.T, app *testApp, email, old string) {
	t.Helper()
	login := func(email string) response {
		return app.client(t).do("POST", "/api/auth/login", map[string]string{"email": email, "password": password}, nil)
	}
	want(t, "the old address", login(old), http.StatusUnauthorized, "invalid_credentials")
	want(t, "the new one", login(email), http.StatusOK)
}
