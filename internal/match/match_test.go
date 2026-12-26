package match

import (
	"math"
	"slices"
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
		if got := Normalize(&model.Attribute{Normalizer: c.kind}, "84", c.in); got != c.want {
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

func share(a, b []int64) bool {
	return slices.ContainsFunc(a, func(k int64) bool { return slices.Contains(b, k) })
}

func TestKeys(t *testing.T) {
	m := customer(t)
	for _, c := range []struct {
		name string
		a, b map[string]string
		want bool
	}{
		{"typo in name and phone", map[string]string{"name": "Tran Thi Binh", "phone": "0901234567"},
			map[string]string{"name": "Tran Thi Bnih", "phone": "0901234568"}, true},
		{"typo in name and email", map[string]string{"name": "Tran Thi Binh", "email": "binhtran@example.com"},
			map[string]string{"name": "Tran Thi Bnih", "email": "bnihtran@example.com"}, true},
		{"strangers", map[string]string{"name": "Tran Thi Binh", "phone": "0901234567"},
			map[string]string{"name": "Le Van Nam", "phone": "0987654321"}, false},
	} {
		if got := share(Keys(m, Prepare(m, c.a)), Keys(m, Prepare(m, c.b))); got != c.want {
			t.Errorf("%s: share a key = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNameKeyIgnoresWordOrder(t *testing.T) {
	m := customer(t)
	if Key(m, "name", "tran thi binh") != Key(m, "name", "binh tran thi") {
		t.Error("the keys differ")
	}
}

func TestOneEdit(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"abcd", "abxd", true}, {"abcd", "acbd", true}, {"abcd", "abd", true}, {"abcd", "abcde", true},
		{"abcd", "badc", false}, {"abcd", "ab", false}, {"abcd", "wxyz", false}, {"đaäb", "đäab", true}} {
		if oneEdit(c.a, c.b) != c.want || oneEdit(c.b, c.a) != c.want {
			t.Errorf("oneEdit(%q, %q) should be %v", c.a, c.b, c.want)
		}
	}
}

func TestIgnoreWords(t *testing.T) {
	all, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	m := all["supplier"]
	a := Prepare(m, map[string]string{"name": "Công ty TNHH Minh Phát"})
	b := Prepare(m, map[string]string{"name": "MINH PHAT CO., LTD"})
	if a["name"] != "minh phat" || b["name"] != "minh phat" {
		t.Errorf("got %q and %q", a["name"], b["name"])
	}
}

func TestStatistical(t *testing.T) {
	m := *customer(t)
	m.Matching.Method = "statistical"
	m.Matching.Statistical = &model.Statistical{Prior: 0.01, Auto: 0.99, Review: 0.5, Attributes: map[string]model.Level{
		"name":  {M: [3]float64{0.8, 0.15, 0.05}, U: [3]float64{0.0001, 0.005, 0.9949}, Common: map[string]float64{"nguyen van an": 0.05}},
		"phone": {M: [3]float64{0.8, 0.1, 0.1}, U: [3]float64{0.00001, 0.0001, 0.99989}},
		"email": {M: [3]float64{0.8, 0.1, 0.1}, U: [3]float64{0.00001, 0.0001, 0.99989}},
	}}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	s := func(a, b map[string]string) (float64, Decision) { return Score(&m, Prepare(&m, a), Prepare(&m, b)) }
	if p, d := s(map[string]string{"name": "Tran Binh", "phone": "0901234567"}, map[string]string{"name": "Tran Binh", "phone": "0901234567"}); d != Auto {
		t.Errorf("same name and phone: %v (%.4f)", d, p)
	}
	if _, d := s(map[string]string{"name": "Tran Binh"}, map[string]string{"name": "Tran Binh"}); d != NoMatch {
		t.Error("one shared attribute must not be enough")
	}
	rare, _ := s(map[string]string{"name": "Tran Binh", "phone": "0901111111"}, map[string]string{"name": "Tran Binh", "phone": "0902222222"})
	common, _ := s(map[string]string{"name": "Nguyen Van An", "phone": "0901111111"}, map[string]string{"name": "Nguyen Van An", "phone": "0902222222"})
	if common >= rare {
		t.Errorf("a common name counts for %.4f, a rare one for %.4f", common, rare)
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
