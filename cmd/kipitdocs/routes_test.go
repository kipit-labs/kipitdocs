package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitdocs/internal/config"
	"github.com/kipit-labs/kipitdocs/internal/domain"
)

type access int

const (
	public access = iota
	member        // any signed-in user
	admin
	// agent is MCP, for an agent's token alone, or a route for another app's pass: a session is no way in.
	agent
)

// routeAccess is every API route and who may call it: kipitdocs's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path := split(route)
		switch {
		case route == accounts.MCPPath:
			m[route] = agent
		case accountshttp.Public(route):
			m[route] = public
		case strings.HasPrefix(path, "/api/admin/"):
			m[route] = admin
		default:
			m[route] = member
		}
	}
	for route, who := range ownRoutes {
		m[route] = who
	}
	return m
}()

// accountsRoutes are the accounts module's routes as kipitdocs mounts them connected to a provider: no outside
// providers, its home provider's link step.
func accountsRoutes() []string {
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{}, Agents: http.NotFoundHandler(),
		UpdateMe: func(context.Context, domain.User, func(any) error) (domain.User, error) { return domain.User{}, nil }}.Routes()
}

type noHome struct{}

func (noHome) Pending(*http.Request) (accounts.Identity, bool) { return accounts.Identity{}, false }
func (noHome) Claim(*http.Request) (accounts.Identity, func(bool), bool) {
	return accounts.Identity{}, nil, false
}
func (noHome) Drop(http.ResponseWriter, *http.Request) {}

func (noHome) SignOutURL(context.Context, string) (string, error) { return "", nil }

// ownRoutes are kipitdocs's own API routes and who may call them.
var ownRoutes = map[string]access{
	"GET /api/health":                                          public,
	"GET /api/auth/oidc/start":                                 public,
	"GET /api/auth/oidc/callback":                              public,
	"POST /api/kipitid/poke":                                   public,
	"GET /api/social/people/{id}/picture":                      member,
	"GET /api/social/people/{id}":                              member,
	"GET /api/social/connections":                              member,
	"PUT /api/social/friends/{id}":                             member,
	"DELETE /api/social/friends/{id}":                          member,
	"GET /api/social/blocks":                                   member,
	"PUT /api/social/blocks/{id}":                              member,
	"DELETE /api/social/blocks/{id}":                           member,
	"POST /api/documents/{id}/move":                            member,
	"GET /api/spaces":                                          member,
	"POST /api/spaces":                                         member,
	"PATCH /api/spaces/{space}":                                member,
	"DELETE /api/spaces/{space}":                               member,
	"POST /api/spaces/{space}/start":                           member,
	"POST /api/spaces/{space}/connect":                         member,
	"GET /api/spaces/{space}/members":                          member,
	"PUT /api/spaces/{space}/members/{user}":                   member,
	"DELETE /api/spaces/{space}/members/{user}":                member,
	"GET /api/documents/{id}/shares":                           member,
	"PUT /api/documents/{id}/shares/{user}":                    member,
	"DELETE /api/documents/{id}/shares/{user}":                 member,
	"GET /api/documents":                                       member,
	"POST /api/documents":                                      member,
	"GET /api/documents/{id}":                                  member,
	"PATCH /api/documents/{id}":                                member,
	"DELETE /api/documents/{id}":                               member,
	"POST /api/documents/{id}/read":                            member,
	"GET /api/documents/{id}/file":                             member,
	"GET /api/documents/{id}/thumb":                            member,
	"GET /api/documents/counts":                                member,
	"POST /api/documents/{id}/restore":                         member,
	"DELETE /api/trash":                                        member,
	"DELETE /api/trash/{id}":                                   member,
	"GET /api/tag-rules":                                       member,
	"POST /api/tag-rules":                                      member,
	"DELETE /api/tag-rules/{id}":                               member,
	"POST /api/tag-rules/{id}/apply":                           member,
	"GET /api/tags":                                            member,
	"GET /api/world/v1/app":                                    public,
	"GET /api/world/v1/spaces/{kipitid}/documents":             agent,
	"POST /api/world/v1/spaces/{kipitid}/documents":            agent,
	"GET /api/world/v1/spaces/{kipitid}/documents/{id}":        agent,
	"GET /api/world/v1/spaces/{kipitid}/photos":                agent,
	"POST /api/world/v1/spaces/{kipitid}/photos":               agent,
	"POST /api/world/v1/spaces/{kipitid}/documents/{id}/photo": agent,
	"GET /api/world/v1/spaces/{kipitid}/photos/{id}/file":      agent,
	"GET /api/world/v1/spaces/{kipitid}/photos/{id}/thumb":     agent,
	"PUT /api/world/v1/spaces/{kipitid}/photos/{id}/like":      agent,
	"DELETE /api/world/v1/spaces/{kipitid}/photos/{id}/like":   agent,
	"DELETE /api/world/v1/spaces/{kipitid}/photos/{id}":        agent,
	"POST /api/world/v1/spaces/{kipitid}/videos":               agent,
	"PATCH /api/world/v1/spaces/{kipitid}/videos/{id}":         agent,
	"PUT /api/world/v1/spaces/{kipitid}/videos/{id}/thumb":     agent,
	"DELETE /api/world/v1/spaces/{kipitid}/videos/{id}":        agent,
}

// The social module's routes are all listed, so one it adds can't go unchecked.
func TestSocialRoutesListed(t *testing.T) {
	for _, route := range socialhttp.Routes {
		if _, ok := ownRoutes[route]; !ok {
			t.Errorf("ownRoutes lacks %s", route)
		}
	}
}

// split is a route's method and path; MCP's has none, being any.
func split(route string) (method, path string) {
	if method, path, ok := strings.Cut(route, " "); ok {
		return method, path
	}
	return http.MethodPost, route
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{space}", "01JDZ0000000000000000000ZW", "{code}", "NOSUCHCODE", "{kipitid}", "nope").Replace(pattern)
}

// Signed out, only public routes answer; members are refused admin routes. Connected to kipitid and
// sending email, so their routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		withOIDC(clienttest.NewKipitid(t, "kipitdocs", oidcSecret).Provider, false)(c)
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "spend@kipitdocs.test"
	})
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitdocs.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern := split(route)
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who != public) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"; who != public && signedOut != (who == agent) {
				t.Errorf("member signed out: %d %s", r.status, r)
			}
		})
	}
}

// A mutation from another site is refused before it reaches any route, even
// with a valid session; reads and the app itself are served with the
// security headers.
func TestCrossSiteAndHeaders(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	req, _ := http.NewRequest("POST", app.url+"/api/admin/invites", strings.NewReader(`{"email":"x@kipitdocs.test"}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := adm.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site invite: %d", res.StatusCode)
	}
	var pending []any
	adm.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("cross-site invite created: %v", pending)
	}

	want(t, "unknown endpoint", adm.do("GET", "/api/nope", nil, nil), http.StatusNotFound, "not_found")
	for _, p := range []string{"/", "/settings", "/api/health"} {
		r := adm.do("GET", p, nil, nil)
		if r.status >= 300 || r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %v", p, r.status, r.header)
		}
	}
}

// userID is the signed-in person's account id.
func userID(t *testing.T, c *client) string {
	t.Helper()
	var st struct{ User struct{ ID string } }
	want(t, "state", c.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	return st.User.ID
}
