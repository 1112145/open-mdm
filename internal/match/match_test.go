package match

import (
	"math"
	"testing"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/models"
)

func customer(t testing.TB) *model.Model {
	t.Helper()
	all, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	return all["customer"]
}

func TestNormalize(t *testing.T) {
	for _, c := range []struct{ kind, in, want string }{
		{"name", "  Nguyễn  Văn ĐỨC ", "nguyen van duc"},
		{"email", " An@Example.COM ", "an@example.com"},
		{"phone", "090 123 4567", "84901234567"},
		{"phone", "+84 (90) 123-4567", "84901234567"},
		{"phone", "0084901234567", "84901234567"},
		{"phone", "", ""},
	} {
		if got := Normalize(c.kind, "84", c.in); got != c.want {
			t.Errorf("Normalize(%s, %q) = %q, want %q", c.kind, c.in, got, c.want)
		}
	}
}

func TestJaroWinkler(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want float64
	}{{"martha", "marhta", 0.9611}, {"dixon", "dicksonx", 0.8133}, {"abc", "xyz", 0}, {"", "a", 0}} {
		if got := JaroWinkler(c.a, c.b); math.Abs(got-c.want) > 0.0001 {
			t.Errorf("JaroWinkler(%q, %q) = %.4f, want %.4f", c.a, c.b, got, c.want)
		}
	}
}

func TestKeysIgnoreNameOrder(t *testing.T) {
	m := customer(t)
	a := Keys(m, Prepare(m, map[string]string{"name": "Trần Thị Bình"}))
	b := Keys(m, Prepare(m, map[string]string{"name": "Binh Tran Thi"}))
	if a[0] != b[0] {
		t.Errorf("keys differ: %q, %q", a[0], b[0])
	}
}

func TestScoreDecisions(t *testing.T) {
	m := customer(t)
	base := map[string]string{"name": "Nguyễn Văn An", "email": "an@example.com", "phone": "0901234567"}
	for name, c := range map[string]struct {
		other map[string]string
		want  Decision
	}{
		"same person":               {map[string]string{"name": "Nguyen Van An", "email": "AN@example.com", "phone": "+84901234567"}, Auto},
		"name and email":            {map[string]string{"name": "Nguyen Van An", "email": "an@example.com"}, Auto},
		"similar name, same phone":  {map[string]string{"name": "Nguyễn Văn Anh", "phone": "0901234567"}, Review},
		"same name only":            {map[string]string{"name": "Nguyễn Văn An"}, NoMatch},
		"same name, other contacts": {map[string]string{"name": "Nguyễn Văn An", "email": "x@example.com", "phone": "0999999999"}, NoMatch},
	} {
		if score, got := Score(m, Prepare(m, base), Prepare(m, c.other)); got != c.want {
			t.Errorf("%s: decision %d (score %.3f), want %d", name, got, score, c.want)
		}
	}
}

func BenchmarkScore(b *testing.B) {
	m := customer(b)
	x := Prepare(m, map[string]string{"name": "Nguyễn Văn An", "email": "an@example.com", "phone": "0901234567"})
	y := Prepare(m, map[string]string{"name": "Nguyễn Văn Anh", "email": "anh@example.com", "phone": "0901234567"})
	for b.Loop() {
		Score(m, x, y)
	}
}
