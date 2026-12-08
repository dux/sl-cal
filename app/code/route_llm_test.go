package code

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dux/sl-cal/lux/crypt"
)

func TestLLMLink(t *testing.T) {
	ta := newTestApp(t)
	ana, bob := ta.user("ana@example.com"), ta.user("bob@example.com")
	space := ta.space(ana)
	private := ta.task(bob, ta.space(bob), "Private invoice")
	ta.task(ana, space, "Send invoice")
	ta.task(ana, space, "Review invoice")
	guest := ta.browser("")
	mustPage(t, "profile guest", guest.Get(site+"/profile"), 401, "Sign in")
	profile := ta.browser(ana.Email).Get(site + "/profile")
	mustPage(t, "profile", profile, 200, "user-profile", "/llm?token=")
	// Extract the actual link emitted in the profile's HTML-escaped props.
	start := strings.Index(profile.Body, "/llm?token=")
	if start < 0 {
		t.Fatal("profile missing LLM link")
	}
	token := strings.Split(profile.Body[start+len("/llm?token="):], "&#34;")[0]
	if _, err := url.QueryUnescape(token); err != nil {
		t.Fatal(err)
	}
	help := guest.Get(site + "/llm?token=" + token)
	mustPage(t, "LLM help", help, 200, "/api/task/create", "/api/task/search", token, space.Ref)
	mustPage(t, "missing token", guest.Get(site+"/llm"), 401)
	mustPage(t, "bad token", guest.Get(site+"/llm?token=invalid"), 401)
	b := ta.browser("")
	b.Header.Set("Authorization", "Bearer "+token)
	call := func(action, body string, status int) string {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, site+"/api/"+action, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		r := b.Do(req)
		if r.Status != status {
			t.Fatalf("%s = %d: %s", action, r.Status, r.Body)
		}
		return r.Body
	}
	call("task/create", `{"space_ref":"`+space.Ref+`","name":"Pay invoice"}`, 200)
	result := call("task/search", `{"q":"INVOICE","limit":1}`, 200)
	var page struct {
		Data struct {
			Items []taskFullJSON `json:"items"`
			Next  *int           `json:"next_offset"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(result), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Data.Items) != 1 || page.Data.Next == nil || *page.Data.Next != 1 {
		t.Fatalf("bad page: %s", result)
	}
	result = call("task/search", `{"q":"invoice","offset":1}`, 200)
	if strings.Contains(result, private.Ref) {
		t.Fatal("search leaked another space")
	}
	call("task/show", `{"ref":"`+private.Ref+`"}`, 403)
	call("task/search", `{"space_ref":"`+private.SpaceRef+`"}`, 403)
	call("task/search", `{"from":"bad"}`, 400)
	call("task/search", `{"offset":-1}`, 400)
	expired, err := crypt.Sign(llmKey(ta.sys()), llmIdentity{ana.Ref, ana.SessionVersion}, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	b.Header.Set("Authorization", "Bearer "+expired)
	call("auth/me", `{}`, 401)
	b.Header.Set("Authorization", "Bearer "+token)
	call("auth/logout_all", `{}`, 200)
	call("auth/me", `{}`, 401)
	mustPage(t, "revoked link", guest.Get(site+"/llm?token="+token), 401)
}
