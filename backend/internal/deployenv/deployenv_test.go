package deployenv

import "testing"

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// Production is FLY_APP_NAME set or MEMBA_ENV=production; nothing else.
func TestProduction(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set: dev", nil, false},
		{"Fly alone", map[string]string{FlyAppEnv: "memba-backend"}, true},
		{"MEMBA_ENV alone", map[string]string{EnvVar: "production"}, true},
		{"MEMBA_ENV case and spaces", map[string]string{EnvVar: " Production "}, true},
		{"both", map[string]string{FlyAppEnv: "memba-backend", EnvVar: "production"}, true},
		{"Fly wins over another MEMBA_ENV", map[string]string{FlyAppEnv: "memba-backend", EnvVar: "development"}, true},
		{"other MEMBA_ENV value: dev", map[string]string{EnvVar: "development"}, false},
		{"prod is not production", map[string]string{EnvVar: "prod"}, false},
		{"any non-empty Fly app, as before", map[string]string{FlyAppEnv: " "}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Production(envOf(c.env)); got != c.want {
				t.Fatalf("Production(%v) = %v, want %v", c.env, got, c.want)
			}
		})
	}
}

// OnFly reads FLY_APP_NAME only: MEMBA_ENV never turns on Fly-only behavior.
func TestOnFly(t *testing.T) {
	if OnFly(envOf(map[string]string{EnvVar: "production"})) {
		t.Fatal("MEMBA_ENV=production must not mean Fly")
	}
	if !OnFly(envOf(map[string]string{FlyAppEnv: "memba-backend"})) {
		t.Fatal("FLY_APP_NAME set must mean Fly")
	}
	if OnFly(envOf(nil)) {
		t.Fatal("nothing set must not mean Fly")
	}
}

// UnknownEnv flags a MEMBA_ENV value that is neither empty nor production nor
// development, so a typo such as "prod" is reported at startup.
func TestUnknownEnv(t *testing.T) {
	for v, want := range map[string]bool{"": false, "production": false, "PRODUCTION": false, "development": false, "prod": true, "staging": true} {
		if got := UnknownEnv(envOf(map[string]string{EnvVar: v})); got != want {
			t.Fatalf("UnknownEnv(%q) = %v, want %v", v, got, want)
		}
	}
}
