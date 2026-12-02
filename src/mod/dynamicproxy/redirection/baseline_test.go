package redirection

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func baselineTable(regex, sensitive bool, rules ...RedirectRule) *RuleTable {
	table := &RuleTable{AllowRegex: regex, CaseSensitive: sensitive}
	for i := range rules {
		rule := &rules[i]
		rule.parent = table
		table.rules.Store(rule.RedirectURL, rule)
	}
	return table
}

func baselineRule(from, to string, exact bool) RedirectRule {
	return RedirectRule{
		Enabled: true, RedirectURL: from, TargetURL: to,
		RequireExactMatch: exact, DeviceType: "all", StatusCode: http.StatusTemporaryRedirect,
	}
}

func TestBaselineMatch(t *testing.T) {
	prefix := baselineRule("old.example.test", "new.example.test", false)
	exact := baselineRule("old.example.test/api", "api.example.test", true)
	disabled := baselineRule("old.example.test/api/private", "private.example.test", false)
	disabled.Enabled = false
	pattern := baselineRule("^old[0-9]+\\.example\\.test(/.*)?$", "new.example.test", false)
	invalid := baselineRule("[", "invalid.example.test", false)

	cases := []struct {
		name, input, want string
		regex, sensitive bool
		rules []RedirectRule
	}{
		{"prefix", "old.example.test/page", prefix.RedirectURL, false, false, []RedirectRule{prefix}},
		{"prefix miss", "other.example.test/", "", false, false, []RedirectRule{prefix}},
		{"exact", "old.example.test/api", exact.RedirectURL, false, false, []RedirectRule{exact}},
		{"exact trailing slash", "old.example.test/api/", exact.RedirectURL, false, false, []RedirectRule{exact}},
		{"exact child miss", "old.example.test/api/users", "", false, false, []RedirectRule{exact}},
		{"longest match", "old.example.test/api", exact.RedirectURL, false, false, []RedirectRule{prefix, exact}},
		{"disabled skipped", "old.example.test/api/private", prefix.RedirectURL, false, false, []RedirectRule{prefix, disabled}},
		{"insensitive prefix", "OLD.EXAMPLE.TEST/page", prefix.RedirectURL, false, false, []RedirectRule{prefix}},
		{"sensitive prefix", "OLD.EXAMPLE.TEST/page", "", false, true, []RedirectRule{prefix}},
		{"insensitive exact", "OLD.EXAMPLE.TEST/API", exact.RedirectURL, false, false, []RedirectRule{exact}},
		{"sensitive exact", "OLD.EXAMPLE.TEST/API", "", false, true, []RedirectRule{exact}},
		{"regex match", "old123.example.test/page", pattern.RedirectURL, true, false, []RedirectRule{pattern}},
		{"regex miss", "old.example.test/page", "", true, false, []RedirectRule{pattern}},
		{"invalid regex skipped", "old123.example.test/page", pattern.RedirectURL, true, false, []RedirectRule{invalid, pattern}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := baselineTable(tc.regex, tc.sensitive, tc.rules...).MatchRedirectRule(tc.input)
			if tc.want == "" {
				if got != nil { t.Fatalf("unexpected match: %q", got.RedirectURL) }
			} else if got == nil || got.RedirectURL != tc.want {
				t.Fatalf("match = %#v, want %q", got, tc.want)
			}
		})
	}
}

func TestBaselineDeviceFilter(t *testing.T) {
	for _, tc := range []struct {
		name, filter, agent string
		want bool
	}{
		{"all", "all", "", true},
		{"legacy empty", "", "", true},
		{"desktop", "desktop", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", true},
		{"desktop rejects mobile", "desktop", "Mozilla/5.0 (iPhone; Mobile)", false},
		{"mobile", "mobile", "Mozilla/5.0 (Android)", true},
		{"mobile rejects desktop", "mobile", "curl/8.0", false},
		{"tablet", "mobile", "Mozilla/5.0 (iPad)", true},
		{"case insensitive agent", "mobile", "ANDROID", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := baselineRule("old.example.test", "new.example.test", false)
			rule.DeviceType = tc.filter
			req := httptest.NewRequest(http.MethodGet, "https://old.example.test/", nil)
			req.Header.Set("User-Agent", tc.agent)
			if got := baselineTable(false, false, rule).IsRedirectable(req); got != tc.want {
				t.Fatalf("IsRedirectable = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestBaselineResponse(t *testing.T) {
	for _, tc := range []struct {
		name, target, request, want string
		copyPath bool
	}{
		{"implicit HTTP", "new.example.test", "/page?q=1", "http://new.example.test", false},
		{"explicit HTTPS", "https://new.example.test", "/page?q=1", "https://new.example.test", false},
		{"explicit HTTP", "http://new.example.test", "/", "http://new.example.test", false},
		{"copy path", "https://new.example.test", "/page?q=1", "https://new.example.test/page?q=1", true},
		{"trailing slash", "https://new.example.test/base/", "/page", "https://new.example.test/base/page", true},
		{"base path", "https://new.example.test/base", "/page", "https://new.example.test/base/page", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, code := range []int{301, 302, 303, 307, 308} {
				rule := baselineRule("old.example.test", tc.target, false)
				rule.ForwardChildpath = tc.copyPath
				rule.StatusCode = code
				table := baselineTable(false, false, rule)
				req := httptest.NewRequest(http.MethodGet, "https://old.example.test"+tc.request, nil)
				if !table.IsRedirectable(req) { t.Fatal("request not redirectable") }
				rec := httptest.NewRecorder()
				got := table.HandleRedirect(rec, req)
				if got != code || rec.Code != code || rec.Header().Get("Location") != tc.want {
					t.Fatalf("status = %d/%d, Location = %q; want %d, %q", got, rec.Code, rec.Header().Get("Location"), code, tc.want)
				}
			}
		})
	}
}

func TestBaselinePersistence(t *testing.T) {
	dir := t.TempDir()
	table, err := NewRuleTable(dir, false, false, nil)
	if err != nil { t.Fatal(err) }
	if err := table.AddRedirectRule("old.example.test", "new.example.test", true, 307, false, "all"); err != nil { t.Fatal(err) }
	if err := table.ToggleEnableRedirectRule("old.example.test", false); err != nil { t.Fatal(err) }
	if err := table.EditRedirectRule("old.example.test", "renamed.example.test", "new.example.test", true, 307, false, "all"); err != nil { t.Fatal(err) }
	reloaded, err := NewRuleTable(dir, false, false, nil)
	if err != nil { t.Fatal(err) }
	rules := reloaded.GetAllRedirectRules()
	if len(rules) != 1 || rules[0].Enabled || rules[0].RedirectURL != "renamed.example.test" || !rules[0].ForwardChildpath {
		t.Fatalf("unexpected persisted rules: %#v", rules)
	}
	if err := reloaded.DeleteRedirectRule("renamed.example.test"); err != nil { t.Fatal(err) }
	reloaded, err = NewRuleTable(dir, false, false, nil)
	if err != nil { t.Fatal(err) }
	if len(reloaded.GetAllRedirectRules()) != 0 { t.Fatal("deleted rule persisted") }
}
