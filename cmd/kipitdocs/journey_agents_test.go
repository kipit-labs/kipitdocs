package main

// AI agents: connecting one by signing in, and what its tools read and do. The MCP SDK's own client calls them.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitdocs/internal/config"
)

const (
	localURL      = "http://localhost"
	agentRedirect = "http://localhost:7/callback"
	agentVerifier = "a-verifier-of-at-least-forty-three-characters-0123"
)

// agentHost serves the document an agent describes itself with, on this machine: only an app at localhost fetches it.
func agentHost(t *testing.T) (clientID string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "http://" + r.Host + "/client.json", "client_name": "Test agent",
			"redirect_uris": []string{"http://localhost/callback"}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/client.json"
}

// atLocalhost serves a's database at localhost, with set too.
func (a *testApp) atLocalhost(t *testing.T, set func(*config.Config)) *testApp {
	return a.restarted(t, func(c *config.Config) { set(c); c.AppURL = localURL })
}

// at is c, with its session, on another server of the same database.
func (c *client) at(app *testApp) *client {
	moved := app.client(c.t)
	moved.http.Jar = c.http.Jar
	if !strings.HasPrefix(c.base, "http://127.") { // signed in through a provider, at the app's own URL
		moved.base = c.base
	}
	return moved
}

type agentTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string
}

// connectAgent has c let an agent in with scopes, and is the tokens the agent gets.
func connectAgent(t *testing.T, c *client, clientID string, scopes ...string) agentTokens {
	t.Helper()
	sum := sha256.Sum256([]byte(agentVerifier))
	ask := map[string]string{"response_type": "code", "client_id": clientID, "redirect_uri": agentRedirect, "state": "st", "scope": "read write",
		"resource": localURL + "/mcp", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256"}
	var consent struct {
		Name   string
		Scopes []string
	}
	want(t, "consent", c.do("POST", "/api/me/agents/consent", ask, &consent), http.StatusOK)
	if consent.Name != "Test agent" || !slices.Equal(consent.Scopes, []string{"read"}) {
		t.Fatalf("consent %+v", consent)
	}
	var to struct{ Redirect string }
	want(t, "allow", c.do("POST", "/api/me/agents", map[string]any{"request": ask, "scopes": scopes}, &to), http.StatusOK)
	back, err := url.Parse(to.Redirect)
	if err != nil || !strings.HasPrefix(to.Redirect, agentRedirect+"?") || back.Query().Get("state") != "st" || back.Query().Get("iss") != localURL {
		t.Fatalf("back to the agent at %q", to.Redirect)
	}
	return trade(t, c.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {back.Query().Get("code")},
		"redirect_uri": {agentRedirect}, "code_verifier": {agentVerifier}, "resource": {localURL + "/mcp"}}, c.http)
}

// trade gets tokens for a code or a refresh token.
func trade(t *testing.T, base string, form url.Values, by *http.Client) agentTokens {
	t.Helper()
	res, err := by.PostForm(base+"/api/auth/agents/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out agentTokens
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("tokens: %d %v", res.StatusCode, err)
	}
	return out
}

func dial(app *testApp, token string) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: app.url + "/mcp", HTTPClient: &http.Client{Transport: bearer{token, http.DefaultTransport}}, DisableStandaloneSSE: true}, nil)
}

// bearer sends each request with its token.
type bearer struct {
	token string
	next  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.next.RoundTrip(r)
}

// mcpClient is an agent talking to the app's tools with its token.
type mcpClient struct {
	t *testing.T
	s *mcp.ClientSession
}

func (a *testApp) agent(t *testing.T, token string) mcpClient {
	t.Helper()
	s, err := dial(a, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return mcpClient{t, s}
}

func (c mcpClient) tools() []string {
	c.t.Helper()
	res, err := c.s.ListTools(c.t.Context(), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func (c mcpClient) result(tool string, in map[string]any) *mcp.CallToolResult {
	c.t.Helper()
	res, err := c.s.CallTool(c.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		c.t.Fatalf("%s: %v", tool, err)
	}
	return res
}

// call calls a tool and decodes what it answers.
func (c mcpClient) call(tool string, in map[string]any, out any) {
	c.t.Helper()
	res := c.result(tool, in)
	if res.IsError {
		c.t.Fatalf("%s: %s", tool, said(res))
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatalf("%s: %v: %s", tool, err, raw)
	}
}

// refused checks that a tool refuses, saying part.
func (c mcpClient) refused(tool string, in map[string]any, part string) {
	c.t.Helper()
	if res := c.result(tool, in); !res.IsError || !strings.Contains(said(res), part) {
		c.t.Errorf("%s %v: error %v, %q; want %q", tool, in, res.IsError, said(res), part)
	}
}

func said(res *mcp.CallToolResult) string {
	var out strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			out.WriteString(t.Text)
		}
	}
	return out.String()
}

type toolDocument struct {
	ID, Title, Date, Status, Excerpt, Text string
	Tags                                   []string
	Pages, Next                            int
}

type toolDocuments struct {
	Documents []toolDocument
	Next      int
}

// Ana's agent finds a bill by a word in it and reads it, a long one part by part. It sees nothing of Bo's, nor what Ana
// threw away, and its token opens nothing else.
func TestJourneyAgent(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	bo := first.join(t, adm, "bo@kipitdocs.test", "Bo")
	app := first.atLocalhost(t, func(*config.Config) {})
	bo = bo.at(app)
	ana := first.join(t, adm, "ana@kipitdocs.test", "Ana").at(app)
	agent := agentHost(t)

	if _, err := dial(app, "guess"); err == nil {
		t.Fatal("a made-up token connects")
	}
	tokens := connectAgent(t, ana, agent, "read")
	tokens = trade(t, app.url, url.Values{"grant_type": {"refresh_token"}, "client_id": {agent}, "refresh_token": {tokens.Refresh}}, http.DefaultClient)
	c := app.agent(t, tokens.Access)
	if got := c.tools(); !slices.Equal(got, []string{"get_document", "list_tags", "search_documents"}) {
		t.Errorf("tools = %v", got)
	}

	water := addDocument(t, ana, "water.pdf", "Grenoble, le 14 novembre 2026. Montant réglé : 196,78 €")
	long := addDocument(t, ana, "long.pdf", strings.Repeat("é", 25_000)+" fin")
	trashed := addDocument(t, ana, "old.pdf", "Montant réglé, jeté")
	bos := addDocument(t, bo, "salary.pdf", "Montant réglé à Bo")
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, "tag", ana.do("PATCH", "/api/documents/"+water, map[string]any{"tags": []string{"Maison"}}, nil), http.StatusOK)
	want(t, "tag bo's", bo.do("PATCH", "/api/documents/"+bos, map[string]any{"tags": []string{"Travail"}}, nil), http.StatusOK)
	want(t, "throw away", ana.do("DELETE", "/api/documents/"+trashed, nil, nil), http.StatusNoContent)

	var list toolDocuments
	c.call("search_documents", map[string]any{"query": "regle"}, &list)
	if len(list.Documents) != 1 || list.Documents[0].ID != water || list.Documents[0].Date != "2026-11-14" ||
		!strings.Contains(list.Documents[0].Excerpt, "Montant réglé :") || list.Documents[0].Text != "" {
		t.Errorf("found %+v", list)
	}
	c.call("search_documents", map[string]any{"tag": "Maison"}, &list)
	if len(list.Documents) != 1 || list.Documents[0].ID != water {
		t.Errorf("by its tag %+v", list)
	}
	c.call("search_documents", nil, &list)
	if len(list.Documents) != 2 || list.Next != 0 {
		t.Errorf("all of them %+v", list)
	}
	var tags struct {
		Tags []struct {
			Name  string
			Count int
		}
	}
	c.call("list_tags", nil, &tags)
	if len(tags.Tags) != 1 || tags.Tags[0].Name != "Maison" || tags.Tags[0].Count != 1 {
		t.Errorf("tags %+v", tags)
	}

	var d toolDocument
	c.call("get_document", map[string]any{"id": water}, &d)
	if d.Title != "water" || !strings.Contains(d.Text, "196,78") || !slices.Equal(d.Tags, []string{"Maison"}) || d.Status != "read" || d.Next != 0 {
		t.Errorf("the bill %+v", d)
	}
	var start, rest toolDocument
	c.call("get_document", map[string]any{"id": long}, &start)
	c.call("get_document", map[string]any{"id": long, "skip": start.Next}, &rest)
	if start.Next != 20_000 || rest.Next != 0 || start.Text+rest.Text != strings.Repeat("é", 25_000)+" fin" {
		t.Errorf("a long text: next %d then %d, %d and %d bytes", start.Next, rest.Next, len(start.Text), len(rest.Text))
	}
	for what, id := range map[string]string{"bo's": bos, "one in the trash": trashed, "none": "nope"} {
		t.Run(what, func(t *testing.T) {
			mcpClient{t, c.s}.refused("get_document", map[string]any{"id": id}, "no such document")
		})
	}

	// The agent's token opens its tools alone, not the API.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, app.url+"/api/documents", nil)
	res, err := (&http.Client{Transport: bearer{tokens.Access, http.DefaultTransport}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the API with an agent's token: %d", res.StatusCode)
	}

	var agents []struct{ ID, Name string }
	want(t, "agents", ana.do("GET", "/api/me/agents", nil, &agents), http.StatusOK)
	if len(agents) != 1 || agents[0].Name != "Test agent" {
		t.Fatalf("agents %+v", agents)
	}
	want(t, "bo disconnects it", bo.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "disconnect", ana.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNoContent)
	if _, err := dial(app, tokens.Access); err == nil {
		t.Error("disconnected, it still connects")
	}
}

// Whatever ends a person's sessions ends their agents: a new password here, a sign-out everywhere or a ban at kipitid.
func TestJourneyAgentEndsWithSessions(t *testing.T) {
	agent := agentHost(t)
	ends := func(t *testing.T, app *testApp, c *client, what string, end func()) {
		t.Helper()
		token := connectAgent(t, c, agent, "read").Access
		app.agent(t, token)
		end()
		if _, err := dial(app, token); err == nil {
			t.Errorf("after %s, the agent still connects", what)
		}
	}

	first := newTestApp(t)
	adm := first.setUp(t)
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitdocs.test", "Ana").at(app)
	ends(t, app, ana, "a new password", func() {
		want(t, "password", ana.do("PUT", "/api/me/password", map[string]string{"currentPassword": password, "password": "another good password"}, nil), http.StatusNoContent)
	})

	k := clienttest.NewKipitid(t, "kipitdocs", oidcSecret)
	set := withOIDC(k.Provider, false)
	w := connectTo(t, k, newTestAppWith(t, set))
	cy := w.signIn("sub-cy", "Cy")
	local := w.app.atLocalhost(t, set)
	pull := func() {
		if err := local.sync(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ends(t, local, cy.at(local), "a sign-out everywhere", func() { k.SignOutEverywhere("sub-cy"); pull() })
	cy = w.signInFrom(&clienttest.User{Subject: "sub-cy"})
	ends(t, local, cy.at(local), "a ban", func() { k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Banned: true}); pull() })
}
