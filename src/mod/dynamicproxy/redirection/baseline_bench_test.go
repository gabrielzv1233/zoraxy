package redirection

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func benchmarkBaselineTable(n int, mode string, disabled bool) (*RuleTable, string) {
	table := &RuleTable{AllowRegex: mode == "regex" || mode == "complex-regex"}
	for i := 0; i < n; i++ {
		host := fmt.Sprintf("old%04d.example.test", i)
		pattern := host
		switch mode {
		case "regex":
			pattern = fmt.Sprintf("^old%04d\\.example\\.test(/.*)?$", i)
		case "complex-regex":
			pattern = fmt.Sprintf("^old%04d\\.example\\.test/(api|dashboard)/([a-z0-9-]+)(/[^?]*)?$", i)
		}
		rule := baselineRule(pattern, "https://new.example.test", mode == "exact")
		rule.Enabled = !disabled || i == n-1
		rule.ForwardChildpath = true
		rule.DeviceType = "mobile"
		rule.parent = table
		table.rules.Store(pattern, &rule)
	}
	return table, fmt.Sprintf("old%04d.example.test", n-1)
}

func BenchmarkBaselineMatch(b *testing.B) {
	for _, n := range []int{1, 10, 100, 1000} {
		for _, mode := range []string{"exact", "prefix", "regex", "complex-regex"} {
			for _, scenario := range []string{"hit", "miss", "mostly-disabled"} {
				b.Run(fmt.Sprintf("%s/%d/%s", mode, n, scenario), func(b *testing.B) {
					table, host := benchmarkBaselineTable(n, mode, scenario == "mostly-disabled")
					if scenario == "miss" {
						host = "absent.example.test"
					}
					input := host + "/"
					if mode != "exact" {
						input += "api/users/list"
					}
					want := scenario != "miss"
					if (table.MatchRedirectRule(input) != nil) != want {
						b.Fatal("invalid benchmark fixture")
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						table.MatchRedirectRule(input)
					}
				})
			}
		}
	}
}

func BenchmarkBaselineHandler(b *testing.B) {
	for _, n := range []int{1, 10, 100, 1000} {
		for _, mode := range []string{"exact", "prefix", "regex", "complex-regex"} {
			for _, scenario := range []string{"hit", "miss", "wrong-device"} {
				b.Run(fmt.Sprintf("%s/%d/%s", mode, n, scenario), func(b *testing.B) {
					table, host := benchmarkBaselineTable(n, mode, false)
					if scenario == "miss" {
						host = "absent.example.test"
					}
					url := "https://" + host + "/"
					if mode != "exact" {
						url += "api/users/list"
					}
					req := httptest.NewRequest(http.MethodGet, url+"?q=1", nil)
					req.Header.Set("User-Agent", "Mozilla/5.0 (Android; Mobile)")
					if scenario == "wrong-device" {
						req.Header.Set("User-Agent", "curl/8.0")
					}
					if table.IsRedirectable(req) != (scenario == "hit") {
						b.Fatal("invalid benchmark fixture")
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						if table.IsRedirectable(req) {
							table.HandleRedirect(httptest.NewRecorder(), req)
						}
					}
				})
			}
		}
	}
}

func BenchmarkBaselineConcurrent(b *testing.B) {
	for _, mode := range []string{"prefix", "regex"} {
		b.Run(mode, func(b *testing.B) {
			table, host := benchmarkBaselineTable(100, mode, false)
			req := httptest.NewRequest(http.MethodGet, "https://"+host+"/api/users/list?q=1", nil)
			req.Header.Set("User-Agent", "Mozilla/5.0 (Android; Mobile)")
			if !table.IsRedirectable(req) {
				b.Fatal("invalid benchmark fixture")
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if table.IsRedirectable(req) {
						table.HandleRedirect(httptest.NewRecorder(), req)
					}
				}
			})
		})
	}
}
