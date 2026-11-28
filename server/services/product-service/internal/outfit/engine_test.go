package outfit

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"streetvibe/product-service/internal/models"
	"streetvibe/shared/aiapi"

	"github.com/google/uuid"
)

func category(parent, slug string) *models.Category {
	return &models.Category{Slug: slug, Parent: &models.Category{Slug: parent}}
}

var (
	tee      = category("apparel", "t-shirt")
	shorts   = category("apparel", "apparel-short")
	sneakers = category("footwear", "sneakers")
	sock     = category("footwear", "sock")
)

// product tạo sản phẩm có đủ mọi cặp màu × size.
func product(name, brand string, cat *models.Category, price, sale float64, sizeType string, colors []string, sizes ...string) models.Product {
	p := models.Product{ID: uuid.New(), Name: name, Brand: brand, Category: cat, Price: price, SalePrice: sale, IsOnSale: sale < price}
	for _, name := range colors {
		color := &models.Color{ID: uuid.New(), Name: name}
		for _, size := range sizes {
			p.Variants = append(p.Variants, models.ProductVariant{
				ID: uuid.New(), ColorID: color.ID, Color: color, StockQuantity: 5,
				Size: &models.Size{Name: size, SizeType: sizeType},
			})
		}
	}
	return p
}

var black = []string{"Đen"}

func top(name string, price float64, colors ...string) models.Product {
	return product(name, "Puma", tee, price, price, "apparel", orBlack(colors), "M")
}

func bottom(name string, price float64, colors ...string) models.Product {
	return product(name, "Puma", shorts, price, price, "apparel", orBlack(colors), "M")
}

func shoes(name string, price float64, colors ...string) models.Product {
	return product(name, "Puma", sneakers, price, price, "footwear", orBlack(colors), "41")
}

func orBlack(colors []string) []string {
	if len(colors) == 0 {
		return black
	}
	return colors
}

func prefs() Preferences {
	return Preferences{Gender: "Nam", TopSize: "M", BottomSize: "M", ShoeSize: "41", PriceMode: PriceBest, ColorTone: ToneAny}
}

// chosen là các bộ khách nhận khi không có AI.
func chosen(result Result) []Outfit {
	candidates := make([]aiapi.Candidate, len(result.Candidates))
	for i, outfit := range result.Candidates {
		candidates[i].Set = outfit.Set
	}
	var out []Outfit
	for _, pick := range aiapi.Resolve(candidates, result.Positions, nil) {
		out = append(out, result.Candidates[pick.Index])
	}
	return out
}

func totals(outfits []Outfit) []float64 {
	out := make([]float64, len(outfits))
	for i, outfit := range outfits {
		out[i] = outfit.Total
	}
	return out
}

func TestSlotOf(t *testing.T) {
	cases := map[[2]string]Slot{
		{"apparel", "t-shirt"}: SlotTop, {"apparel", "hoodie"}: SlotTop, {"apparel", "apparel-jacket"}: SlotTop,
		{"apparel", "apparel-short"}: SlotBottom, {"apparel", "apparel-sport-pant"}: SlotBottom, {"apparel", "apparel-jogger"}: SlotBottom,
		{"footwear", "sneakers"}: SlotShoes, {"footwear", "sock"}: SlotSocks,
		{"accessories", "accessories-bag"}: SlotAccessory,
	}
	for input, want := range cases {
		if got, ok := SlotOf(category(input[0], input[1])); !ok || got != want {
			t.Errorf("%v: got %q want %q", input, got, want)
		}
	}
}

func TestBestPriceWindow(t *testing.T) {
	// Một bộ rẻ nhất (2000), một bộ đắt hơn 5%, một bộ đắt hơn 10%, một bộ đắt hơn 25%
	items := []models.Product{
		top("A", 500), top("B", 600), top("C", 700), top("D", 1000),
		bottom("Q", 500), shoes("G", 1000),
	}
	result := Build(items, prefs())
	got := chosen(result)
	if !slices.Equal(totals(got), []float64{2000, 2100, 2200}) {
		t.Fatalf("phải lấy bộ rẻ nhất rồi tới các bộ trong khoảng 10%%: %v", totals(got))
	}
	if got[0].Labels[0] != "Rẻ nhất" || got[1].Labels[0] != "Đắt hơn 5%" || got[2].Labels[0] != "Đắt hơn 10%" {
		t.Fatalf("nhãn sai: %v %v %v", got[0].Labels, got[1].Labels, got[2].Labels)
	}
	// Vị trí đầu chỉ được chọn bộ rẻ nhất, AI không thể bỏ qua
	for _, index := range result.Positions[0] {
		if result.Candidates[index].Total != 2000 {
			t.Fatalf("vị trí đầu lẫn bộ đắt hơn: %v", result.Candidates[index].Total)
		}
	}

	items[1], items[2] = top("B", 500), top("C", 500)
	if got := chosen(Build(items, prefs())); !slices.Equal(totals(got), []float64{2000, 2000, 2000}) {
		t.Fatalf("đủ 3 bộ rẻ nhất thì không lấy bộ đắt hơn: %v", totals(got))
	}

	far := []models.Product{top("A", 500), top("D", 1000), bottom("Q", 500), shoes("G", 1000)}
	short := Build(far, prefs())
	if len(short.Positions) != 1 || len(short.Notes) != 1 {
		t.Fatalf("chỉ được 1 bộ, không chèn bộ lệch quá 10%%: %+v", short.Positions)
	}
}

func TestColorOnlyIsNotAnotherOutfit(t *testing.T) {
	items := []models.Product{top("A", 500, "Đen", "Đỏ", "Trắng"), bottom("Q", 500, "Đen", "Xám"), shoes("G", 1000)}
	result := Build(items, prefs())
	if len(result.Positions) != 1 || len(result.Candidates) < 2 {
		t.Fatalf("đổi màu không tính là bộ khác, nhưng AI vẫn được chọn màu: %d %d", len(result.Positions), len(result.Candidates))
	}
	// Bản phối đứng đầu ít màu nhất
	for _, item := range result.Candidates[0].Items {
		if item.Color != "Đen" {
			t.Fatalf("bản phối mặc định phải hài hoà: %+v", result.Candidates[0].Items)
		}
	}
}

func TestSale(t *testing.T) {
	items := []models.Product{
		product("Sale", "Puma", tee, 700, 600, "apparel", black, "M"), top("B", 500), top("C", 520),
		product("QSale", "Puma", shorts, 900, 800, "apparel", black, "M"), bottom("Q", 500),
		product("GSale", "Puma", sneakers, 2000, 1500, "footwear", black, "41"), shoes("G", 1000),
	}
	p := prefs()
	p.PriceMode = PriceSale
	result := Build(items, p)
	got := chosen(result)
	if len(got) != 1 || got[0].Savings != 100+100+500 || got[0].Labels[0] != "3/3 món đang giảm giá" {
		t.Fatalf("chỉ 1 bộ đạt nhiều món giảm nhất thì chỉ trả 1: %+v", got)
	}
	items[0] = top("Sale", 700)
	items[3] = bottom("QSale", 900)
	items[5] = shoes("GSale", 2000)
	if got := Build(items, p); got.Status != StatusNoMatch {
		t.Fatalf("không có món giảm giá: %s", got.Status)
	}
}

func TestBudget(t *testing.T) {
	items := []models.Product{top("A", 500), top("B", 900), bottom("Q", 500), shoes("G", 1000), shoes("H", 1800)}
	p := prefs()
	p.PriceMode, p.Budget = PriceBudget, 2500
	got := chosen(Build(items, p))
	if len(got) != 2 {
		t.Fatalf("chỉ có 2 bộ trong ngân sách: %v", totals(got))
	}
	for _, outfit := range got {
		if outfit.Total > 2500 || !strings.HasPrefix(outfit.Labels[0], "Còn dư") {
			t.Fatalf("sai ngân sách: %v %v", outfit.Total, outfit.Labels)
		}
	}
	p.Budget = 100
	if got := Build(items, p); got.Status != StatusNoMatch || !strings.Contains(got.Message, "2.000₫") {
		t.Fatalf("phải báo giá bộ rẻ nhất: %+v", got)
	}
}

func accents(outfit Outfit) int {
	count := 0
	for _, item := range outfit.Items {
		if isRequired(item.Slot) && !isNeutral(item.Color) {
			count++
		}
	}
	return count
}

func TestColorTone(t *testing.T) {
	items := []models.Product{
		top("A", 500, "Đỏ", "Đen"), top("B", 500, "Cam"), bottom("Q", 500, "Xám", "Xanh lá"), shoes("G", 1000, "Trắng", "Đỏ"),
		product("Tất", "Puma", sock, 100, 100, "footwear", []string{"Hồng"}, "41"),
	}
	p := prefs()
	p.IncludeSocks = true
	p.ColorTone = ToneNeutral
	for _, outfit := range Build(items, p).Candidates {
		if accents(outfit) != 0 || outfit.Items[0].Name != "A" {
			t.Fatalf("tông trung tính sai: %+v", outfit.Items)
		}
	}
	p.ColorTone = ToneAccent
	result := Build(items, p)
	if result.Status != StatusOK {
		t.Fatalf("%+v", result)
	}
	for _, outfit := range result.Candidates {
		if accents(outfit) != 1 {
			t.Fatalf("phải đúng 1 món màu nổi: %+v", outfit.Items)
		}
	}
	// Hai món chỉ có màu nổi thì không thể đúng 1 điểm nhấn
	loud := []models.Product{top("A", 500, "Đỏ"), bottom("Q", 500, "Cam"), shoes("G", 1000)}
	if got := Build(loud, p); got.Status != StatusNoMatch {
		t.Fatalf("phải no_match: %+v", got)
	}
	p.ColorTone = ToneNeutral
	if got := Build(loud, p); got.Status != StatusUnavailable || !strings.Contains(got.Message, "tông trung tính") {
		t.Fatalf("phải báo thiếu món trung tính: %+v", got)
	}
}

func sporty(p models.Product, id uuid.UUID) models.Product {
	p.SportID, p.Sport = &id, &models.Sport{ID: id, Name: "Gym"}
	return p
}

func TestSport(t *testing.T) {
	gym := uuid.New()
	items := []models.Product{
		sporty(top("A", 500), gym), top("B", 500), top("C", 500),
		sporty(bottom("Q", 500), gym), bottom("R", 500),
		sporty(shoes("G", 1000), gym), shoes("H", 1000),
	}
	p := prefs()
	p.SportID, p.SportName = gym.String(), "Gym"
	got := chosen(Build(items, p))
	if got[0].Labels[1] != "3/3 món đúng môn Gym" {
		t.Fatalf("bộ đầu phải nhiều món đúng môn nhất: %v", got[0].Labels)
	}
	if len(got) != 3 {
		t.Fatalf("còn bộ ít hơn 1 món để đủ 3: %d", len(got))
	}
	for _, outfit := range got[1:] {
		if outfit.Labels[1] != "2/3 món đúng môn Gym" {
			t.Fatalf("chỉ được ít hơn tối đa 1 món: %v", outfit.Labels)
		}
	}
	// Có bộ 2 món đúng môn trong khoảng 10% thì không chèn bộ rẻ nhất không món nào đúng môn
	priced := []models.Product{
		sporty(top("A", 500), gym), top("B", 500), sporty(top("C", 550), gym),
		sporty(bottom("Q", 550), gym), bottom("R", 500), shoes("G", 2000),
	}
	picked := chosen(Build(priced, p))
	if len(picked) != 3 || picked[0].Labels[0] != "Rẻ nhất" || picked[0].Labels[1] != "1/3 món đúng môn Gym" {
		t.Fatalf("bộ rẻ nhất đúng môn nhất phải đứng đầu: %+v", picked)
	}
	for _, outfit := range picked {
		if outfit.Labels[1] == "0/3 món đúng môn Gym" {
			t.Fatalf("không được lệch môn 2 món: %v %v", outfit.Total, outfit.Labels)
		}
	}
	p.SportID = uuid.NewString()
	none := Build(items, p)
	if none.Status != StatusOK || !strings.Contains(strings.Join(none.Notes, " "), "đúng môn Gym") {
		t.Fatalf("không có món đúng môn thì báo: %+v", none.Notes)
	}
}

func TestBrandMissingThenFill(t *testing.T) {
	items := []models.Product{
		product("Áo", "Adidas", tee, 500, 500, "apparel", black, "M"), top("Áo P", 100), bottom("Q", 500), shoes("G", 1000),
		product("Tất", "Puma", sock, 100, 100, "footwear", black, "41"),
	}
	p := prefs()
	p.Brands, p.IncludeSocks = []string{"Adidas"}, true
	result := Build(items, p)
	if result.Status != StatusMissing || !slices.Equal(result.Missing, []string{"quần", "giày"}) {
		t.Fatalf("phải hỏi khách trước khi bù món bắt buộc: %+v", result)
	}
	p.AllowOtherBrands = true
	filled := Build(items, p)
	if filled.Status != StatusOK {
		t.Fatalf("%+v", filled)
	}
	for _, outfit := range filled.Candidates {
		if outfit.Items[0].Brand != "Adidas" || outfit.Items[0].Note != "" {
			t.Fatalf("vị trí đã có nhãn chọn thì không lấy nhãn khác: %+v", outfit.Items[0])
		}
		for _, item := range outfit.Items[1:] {
			if !strings.Contains(item.Note, "Bù từ nhãn khác") {
				t.Fatalf("món bù phải có ghi chú: %+v", item)
			}
		}
	}
}

func TestSizes(t *testing.T) {
	items := []models.Product{top("A", 500), bottom("Q", 500), shoes("G", 1000)}
	p := prefs()
	p.ShoeSize = "44"
	if got := Build(items, p); got.Status != StatusUnavailable {
		t.Fatalf("không có giày size 44: %+v", got)
	}

	oversize := product("Áo rộng", "Puma", tee, 100, 100, "apparel", black, "L", "XL")
	if len(itemsFor(oversize, SlotTop, prefs())) != 0 {
		t.Fatal("form thường không được tự đổi size")
	}
	oversize.Fit = "OVERSIZED"
	got := itemsFor(oversize, SlotTop, prefs())
	if len(got) != 1 || got[0].Size != "L" || got[0].Note == "" {
		t.Fatalf("oversize: khách mặc M phải được L kèm ghi chú: %+v", got)
	}
	small := prefs()
	small.TopSize = "S"
	if len(itemsFor(oversize, SlotTop, small)) != 0 {
		t.Fatal("chỉ nới từ M lên L")
	}
	alias := product("Áo XXL", "Puma", tee, 100, 100, "apparel", black, "XXL")
	big := prefs()
	big.TopSize = "2XL"
	if len(itemsFor(alias, SlotTop, big)) != 1 {
		t.Fatal("2XL và XXL là một")
	}
}

func TestGender(t *testing.T) {
	female := top("Áo Nữ", 100)
	female.Gender = "Nữ"
	items := []models.Product{female, top("A", 500), bottom("Q", 500), shoes("G", 1000)}
	for _, outfit := range Build(items, prefs()).Candidates {
		if outfit.Items[0].Name == "Áo Nữ" {
			t.Fatal("khách Nam không được gợi ý đồ Nữ")
		}
	}
}

// Dữ liệu ngẫu nhiên, đối chiếu từng quy tắc với cách tính vét cạn.
func TestRulesOnRandomCatalogs(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	palette := []string{"Đen", "Trắng", "Xám", "Đỏ", "Cam", "Xanh lá"}
	gym := uuid.New()
	for round := range 400 {
		var items []models.Product
		build := []func(string, float64, ...string) models.Product{top, bottom, shoes}
		for _, make := range build {
			for range 1 + random.Intn(30) {
				colors := []string{palette[random.Intn(len(palette))]}
				if random.Intn(2) == 0 {
					colors = append(colors, palette[random.Intn(len(palette))])
				}
				price := float64(1000 + random.Intn(8)*40)
				item := make(uuid.NewString(), price, slices.Compact(colors)...)
				if random.Intn(3) == 0 {
					item.SalePrice, item.IsOnSale = price-30, true
				}
				if random.Intn(3) == 0 {
					item = sporty(item, gym)
				}
				items = append(items, item)
			}
		}
		p := prefs()
		p.PriceMode = []string{PriceBest, PriceSale, PriceBudget}[random.Intn(3)]
		p.ColorTone = []string{ToneAny, ToneNeutral, ToneAccent}[random.Intn(3)]
		p.Budget = float64(2900 + random.Intn(800))
		if random.Intn(2) == 0 {
			p.SportID, p.SportName = gym.String(), "Gym"
		}
		result := Build(items, p)
		if result.Status != StatusOK {
			continue
		}

		// Vét cạn: giá thấp nhất và số món giảm nhiều nhất trong các bộ đạt tông màu
		cheapest, mostSales := 1e18, 0
		usable := func(item models.Product) (neutral, accent bool) {
			for _, variant := range item.Variants {
				if isNeutral(variant.Color.Name) {
					neutral = true
				} else {
					accent = true
				}
			}
			return
		}
		slotOf := func(item models.Product) Slot { slot, _ := SlotOf(item.Category); return slot }
		pool := map[Slot][]models.Product{}
		for _, item := range items {
			pool[slotOf(item)] = append(pool[slotOf(item)], item)
		}
		for _, a := range pool[SlotTop] {
			for _, b := range pool[SlotBottom] {
				for _, c := range pool[SlotShoes] {
					trio := []models.Product{a, b, c}
					valid := p.ColorTone == ToneAny
					if p.ColorTone == ToneNeutral {
						valid = true
						for _, item := range trio {
							neutral, _ := usable(item)
							valid = valid && neutral
						}
					}
					if p.ColorTone == ToneAccent {
						for i := range trio {
							ok := true
							for j, item := range trio {
								neutral, accent := usable(item)
								ok = ok && ((i == j && accent) || (i != j && neutral))
							}
							valid = valid || ok
						}
					}
					if !valid {
						continue
					}
					sales := 0
					for _, item := range trio {
						if item.IsOnSale {
							sales++
						}
					}
					cheapest = min(cheapest, a.SalePrice+b.SalePrice+c.SalePrice)
					mostSales = max(mostSales, sales)
				}
			}
		}

		if len(result.Candidates) > maxCandidates || len(result.Positions) == 0 || len(result.Positions) > MaxOutfits {
			t.Fatalf("vòng %d: %d bộ, %d vị trí", round, len(result.Candidates), len(result.Positions))
		}
		for _, outfit := range result.Candidates {
			if p.ColorTone == ToneNeutral && accents(outfit) != 0 || p.ColorTone == ToneAccent && accents(outfit) != 1 {
				t.Fatalf("vòng %d: sai tông %s: %+v", round, p.ColorTone, outfit.Items)
			}
			sales := 0
			for _, item := range outfit.Items {
				if item.OnSale {
					sales++
				}
			}
			switch p.PriceMode {
			case PriceBest:
				if outfit.Total > cheapest*bestTolerance+0.001 {
					t.Fatalf("vòng %d: quá 10%%: %v so với %v", round, outfit.Total, cheapest)
				}
			case PriceSale:
				if sales != mostSales {
					t.Fatalf("vòng %d: %d món giảm, tối đa %d", round, sales, mostSales)
				}
			case PriceBudget:
				if outfit.Total > p.Budget {
					t.Fatalf("vòng %d: vượt ngân sách", round)
				}
			}
		}
		got := chosen(result)
		if len(got) != len(result.Positions) {
			t.Fatalf("vòng %d: không lấp đủ vị trí", round)
		}
		seen := map[string]bool{}
		for _, outfit := range got {
			key := outfit.Items[0].ProductID + outfit.Items[1].ProductID + outfit.Items[2].ProductID
			if seen[key] {
				t.Fatalf("vòng %d: hai bộ cùng sản phẩm", round)
			}
			seen[key] = true
		}
		if p.PriceMode == PriceBest && p.SportID == "" && got[0].Total != cheapest {
			t.Fatalf("vòng %d: thiếu bộ rẻ nhất %v, được %v", round, cheapest, got[0].Total)
		}
	}
}
