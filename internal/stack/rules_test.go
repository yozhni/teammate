package stack

import "testing"

func TestMatchDependency(t *testing.T) {
	cases := []struct {
		name   string
		dep    string
		needle string
		want   bool
	}{
		{"exact", "react", "react", true},
		{"companion-prefix", "react-dom", "react", true},
		{"module-path-suffix", "github.com/gin-gonic/gin", "gin-gonic/gin", true},
		{"python-extra", "django-cors-headers", "django", true},
		{"false-positive", "ginx", "gin", false},
		{"unrelated", "lodash", "react", false},
		{"empty-needle", "react", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchDependency(tc.dep, tc.needle); got != tc.want {
				t.Errorf("matchDependency(%q, %q) = %v, want %v", tc.dep, tc.needle, got, tc.want)
			}
		})
	}
}

func TestMatchFrameworks(t *testing.T) {
	cases := []struct {
		name string
		deps map[string]string
		want []string
	}{
		{"go-gin", map[string]string{"github.com/gin-gonic/gin": "v1.9.0", "gorm.io/gorm": "v1.25.0"}, []string{"gin", "gorm"}},
		{"no-false-positive", map[string]string{"github.com/gin-gonic/ginx": "v1.0.0"}, nil},
		{"js-react", map[string]string{"react": "^18.0.0", "react-dom": "^18.0.0"}, []string{"react"}},
		{"python", map[string]string{"django": "4.2", "pytest": "7.0"}, []string{"django", "pytest"}},
		{"empty", map[string]string{}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := matchFrameworks(tc.deps)
			if len(got) != len(tc.want) {
				t.Fatalf("matchFrameworks() = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("matchFrameworks()[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}
