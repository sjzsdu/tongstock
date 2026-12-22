package universe

import "testing"

// 目录里第一个是默认池：不指定股票池时用它。
func TestCatalogStartsWithTheDefaultPool(t *testing.T) {
	catalog := Catalog()
	if len(catalog) == 0 {
		t.Fatal("the pool catalogue is empty")
	}
	if catalog[0].ID != DefaultPoolID {
		t.Fatalf("the first pool is %q, want the default %q", catalog[0].ID, DefaultPoolID)
	}
	if Default().ID != DefaultPoolID {
		t.Fatalf("Default() = %q, want %q", Default().ID, DefaultPoolID)
	}
}

// 内置池与自建池引用都是已知的池；别的 ID 不是。
func TestByIDKnowsBuiltinAndCustomPools(t *testing.T) {
	if _, ok := ByID("universe_gem"); !ok {
		t.Fatal("universe_gem must be a known pool")
	}
	pool, ok := ByID(CustomPrefix + "abc123")
	if !ok {
		t.Fatal("a custom pool reference must be a known pool")
	}
	if !pool.IsCustom() || pool.CustomPoolID != "abc123" {
		t.Fatalf("custom pool not parsed: %+v", pool)
	}
	if _, ok := ByID("universe_csi300"); ok {
		t.Fatal("a pool without local constituents must not be in the catalogue")
	}
	if IsKnown("") {
		t.Fatal("an empty pool id must not be known")
	}
}

// 未知池不能悄悄变成默认池：页面要能显示「未知池」。
func TestUnknownPoolKeepsItsOwnName(t *testing.T) {
	if Label("universe_csi300") != "universe_csi300" {
		t.Fatalf("an unknown pool must keep its id as the label, got %q", Label("universe_csi300"))
	}
	if Label("universe_gem") != "创业板" {
		t.Fatalf("a known pool must have its Chinese name, got %q", Label("universe_gem"))
	}
	if Label("") != Default().Name {
		t.Fatalf("an empty pool id means the default pool, got %q", Label(""))
	}
}

// 板块由代码前缀决定：它是时点安全的，能用于历史回测的股票池。
func TestBoardOfFollowsTheCodePrefix(t *testing.T) {
	cases := map[string]string{
		"600000": BoardMain,
		"000001": BoardMain,
		"002415": BoardMain,
		"300001": BoardGEM,
		"301001": BoardGEM,
		"688001": BoardSTAR,
		"830799": BoardBeijing,
		"430047": BoardBeijing,
	}
	for code, want := range cases {
		if got := BoardOf(code); got != want {
			t.Errorf("BoardOf(%q) = %q, want %q", code, got, want)
		}
	}
}
