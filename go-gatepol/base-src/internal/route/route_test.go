package route

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"/export", "/export", true},
		{"/export", "/export/", true},
		{"/export", "/export?fmt=csv", true},
		{"/export", "/exports", false},
		{"/api/*/items", "/api/v1/items", true},
		{"/api/*/items", "/api/v1/x/items", false},
		{"/api/**", "/api", true},
		{"/api/**", "/api/a/b/c", true},
		{"/api/**", "/apix", false},
		{"/**", "/anything/at/all", true},
		{"/", "/", true},
		{"/", "/x", false},
	}
	for _, c := range cases {
		if got := Match(c.pat, c.path); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.pat, c.path, got)
		}
	}
}

func TestBest(t *testing.T) {
	pats := []string{"/**", "/api/**", "/api/*/items", "/api/v1/items", "/api/*/*"}
	cases := map[string]string{
		"/api/v1/items": "/api/v1/items",
		"/api/v2/items": "/api/*/items",
		"/api/v2/users": "/api/*/*",
		"/api/v2":       "/api/**",
		"/health":       "/**",
	}
	for path, want := range cases {
		if got, ok := Best(pats, path); !ok || got != want {
			t.Errorf("Best(%q) = %q, want %q", path, got, want)
		}
	}
	if _, ok := Best([]string{"/a"}, "/b"); ok {
		t.Error("no match expected")
	}
}

func TestValidate(t *testing.T) {
	for _, ok := range []string{"/", "/a/b", "/a/*/c", "/a/**"} {
		if err := Validate(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"a", "/a//b", "/a/**/b", "/a*", "/a/b*c"} {
		if Validate(bad) == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}
