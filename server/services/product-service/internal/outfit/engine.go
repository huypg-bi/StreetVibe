// Package outfit lọc sản phẩm theo lựa chọn của khách, ghép thành các bộ hợp lệ và tính giá.
// Mọi yêu cầu của khách được kiểm tra ở đây; AI chỉ được chọn trong các bộ do package này tạo ra,
// nên không thể bịa sản phẩm, giá hay đưa ra bộ lệch yêu cầu.
package outfit

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"streetvibe/product-service/internal/models"
)

type Slot string

const (
	SlotTop       Slot = "top"
	SlotBottom    Slot = "bottom"
	SlotShoes     Slot = "shoes"
	SlotSocks     Slot = "socks"
	SlotAccessory Slot = "accessory"
)

const (
	PriceBest   = "best"
	PriceSale   = "sale"
	PriceBudget = "budget"
)

// Tông màu chỉ xét trên áo, quần và giày
const (
	ToneAny     = "any"
	ToneNeutral = "neutral" // cả ba món đều trung tính
	ToneAccent  = "accent"  // đúng một món mang màu nổi
)

const (
	StatusOK          = "ok"
	StatusMissing     = "missing"     // nhãn đã chọn thiếu món, có thể bù bằng nhãn khác
	StatusUnavailable = "unavailable" // không nhãn nào có món phù hợp
	StatusNoMatch     = "no_match"    // có đủ món nhưng không đạt điều kiện
)

// Thứ tự hiển thị và ghép; ba món đầu là bắt buộc
var slotOrder = []Slot{SlotTop, SlotBottom, SlotShoes, SlotSocks, SlotAccessory}

var slotLabels = map[Slot]string{
	SlotTop: "áo", SlotBottom: "quần", SlotShoes: "giày", SlotSocks: "tất", SlotAccessory: "phụ kiện",
}

var neutralColors = []string{"Đen", "Trắng", "Xám", "Be"}

const (
	MaxOutfits = 3 // số bộ trả cho khách mỗi lượt

	bestTolerance      = 1.10 // "Giá tốt nhất" thiếu bộ thì nhận thêm bộ đắt hơn tối đa 10%
	maxCoreOptions     = 20   // số sản phẩm tối đa mỗi vị trí đem ghép
	maxOptionalOptions = 6
	maxChoiceSets      = 8  // số tổ hợp sản phẩm đưa cho AI lựa trong một nhóm ưu tiên
	maxCandidates      = 12 // tổng số bộ gửi cho AI, để tiết kiệm token
)

type Preferences struct {
	Gender           string
	TopSize          string
	BottomSize       string
	ShoeSize         string
	Brands           []string
	AllowOtherBrands bool
	PriceMode        string
	Budget           float64
	SportID          string
	SportName        string
	IncludeSocks     bool
	IncludeAccessory bool
	ColorTone        string
}

type Item struct {
	Slot      Slot    `json:"slot"`
	ProductID string  `json:"product_id"`
	VariantID string  `json:"variant_id"`
	Name      string  `json:"name"`
	Brand     string  `json:"brand"`
	Image     string  `json:"image"`
	Color     string  `json:"color"`
	Size      string  `json:"size"`
	Sport     string  `json:"sport"`
	Price     float64 `json:"price"`      // giá bán
	SalePrice float64 `json:"sale_price"` // giá khách trả lúc này
	OnSale    bool    `json:"on_sale"`
	Note      string  `json:"note,omitempty"`
	sportID   string
}

type Outfit struct {
	Items     []Item   `json:"items"`
	Total     float64  `json:"total"`
	ListTotal float64  `json:"list_total"`
	Savings   float64  `json:"savings"`
	Labels    []string `json:"labels"` // bộ này đáp ứng yêu cầu tới mức nào
	Reason    string   `json:"reason"` // lời giải thích của AI
	Set       int      `json:"-"`      // các bộ cùng sản phẩm, chỉ khác màu, chung số này
}

type Result struct {
	Status     string
	Message    string
	Missing    []string
	Notes      []string
	Candidates []Outfit
	Positions  [][]int // mỗi bộ trả cho khách được chọn trong các vị trí này của Candidates
}

var (
	bottomPattern = regexp.MustCompile(`pant|short|jogger|jean|trouser|cargo|legging|bottom|quan`)
	sockPattern   = regexp.MustCompile(`sock|(^|-)tat($|-)|(^|-)vo($|-)`)
)

// SlotOf xác định vị trí trong bộ đồ từ slug danh mục và nhóm cha.
func SlotOf(category *models.Category) (Slot, bool) {
	if category == nil || category.Parent == nil {
		return "", false
	}
	slug := strings.ToLower(category.Slug)
	// Bỏ tiền tố nhóm cha ("apparel-short") để không nhận nhầm
	slug = strings.TrimPrefix(slug, strings.ToLower(category.Parent.Slug)+"-")
	switch strings.ToLower(category.Parent.Slug) {
	case "apparel":
		// "t-shirt" chứa "shirt", không chứa "short"
		if bottomPattern.MatchString(slug) {
			return SlotBottom, true
		}
		return SlotTop, true
	case "footwear":
		if sockPattern.MatchString(slug) {
			return SlotSocks, true
		}
		return SlotShoes, true
	case "accessories":
		return SlotAccessory, true
	}
	return "", false
}

var sizeAliases = map[string][]string{
	"2XL": {"2XL", "XXL"}, "XXL": {"2XL", "XXL"},
	"3XL": {"3XL", "XXXL"}, "XXXL": {"3XL", "XXXL"},
}

func sizeMatches(name string, wanted ...string) bool {
	name = strings.TrimSpace(name)
	for _, size := range wanted {
		if strings.EqualFold(name, size) {
			return true
		}
	}
	return false
}

func apparelSizes(slot Slot, prefs Preferences) []string {
	size := prefs.TopSize
	if slot == SlotBottom {
		size = prefs.BottomSize
	}
	size = strings.ToUpper(strings.TrimSpace(size))
	if size == "" {
		return nil
	}
	if aliases, ok := sizeAliases[size]; ok {
		return aliases
	}
	// Quần nam đánh số: size 29 tương đương M
	if slot == SlotBottom && prefs.Gender == "Nam" && size == "M" {
		return []string{"M", "29"}
	}
	return []string{size}
}

// itemsFor trả các lựa chọn (mỗi màu một lựa chọn) còn hàng và đúng size của một sản phẩm.
func itemsFor(product models.Product, slot Slot, prefs Preferences) []Item {
	var inStock []models.ProductVariant
	for _, variant := range product.Variants {
		if variant.StockQuantity > 0 && variant.Color != nil && variant.Size != nil {
			inStock = append(inStock, variant)
		}
	}
	pick := func(match func(models.ProductVariant) bool, note string) []Item {
		seen := map[string]bool{}
		var items []Item
		for _, variant := range inStock {
			if !match(variant) || seen[variant.Color.Name] {
				continue
			}
			seen[variant.Color.Name] = true
			items = append(items, newItem(product, variant, slot, note))
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Color < items[j].Color })
		return items
	}

	switch slot {
	case SlotTop, SlotBottom:
		wanted := apparelSizes(slot, prefs)
		items := pick(func(v models.ProductVariant) bool { return sizeMatches(v.Size.Name, wanted...) }, "")
		// Form oversize thường bắt đầu từ L: khách mặc M vẫn chọn L được, kèm ghi chú
		if len(items) == 0 && strings.EqualFold(product.Fit, "OVERSIZED") && sizeMatches("M", wanted...) {
			items = pick(func(v models.ProductVariant) bool { return sizeMatches(v.Size.Name, "L") },
				"Form oversize không có size M, chọn size L nên mặc sẽ rộng hơn.")
		}
		return items
	case SlotShoes:
		return pick(func(v models.ProductVariant) bool { return sizeMatches(v.Size.Name, prefs.ShoeSize) }, "")
	case SlotSocks:
		return pick(func(v models.ProductVariant) bool {
			// Tất đăng ký theo size chân thì phải đúng size giày
			return v.Size.SizeType != "footwear" || sizeMatches(v.Size.Name, prefs.ShoeSize)
		}, "")
	default:
		return pick(func(models.ProductVariant) bool { return true }, "")
	}
}

func newItem(product models.Product, variant models.ProductVariant, slot Slot, note string) Item {
	item := Item{
		Slot: slot, ProductID: product.ID.String(), VariantID: variant.ID.String(),
		Name: product.Name, Brand: product.Brand, Image: product.Image,
		Color: variant.Color.Name, Size: variant.Size.Name,
		Price: product.Price, SalePrice: product.SalePrice, OnSale: product.IsOnSale, Note: note,
	}
	if product.Sport != nil && product.SportID != nil {
		item.Sport = product.Sport.Name
		item.sportID = product.SportID.String()
	}
	return item
}

// fitsGender: sản phẩm Unisex (hoặc chưa đặt) hợp với mọi khách.
func fitsGender(product models.Product, gender string) bool {
	return product.Gender == "" || product.Gender == models.GenderUnisex || product.Gender == gender
}

func inBrands(brand string, brands []string) bool {
	if len(brands) == 0 {
		return true
	}
	for _, wanted := range brands {
		if strings.EqualFold(strings.TrimSpace(brand), strings.TrimSpace(wanted)) {
			return true
		}
	}
	return false
}

func isRequired(slot Slot) bool {
	return slot == SlotTop || slot == SlotBottom || slot == SlotShoes
}

func isNeutral(color string) bool {
	color = strings.TrimSpace(color)
	for _, neutral := range neutralColors {
		if strings.EqualFold(color, neutral) {
			return true
		}
	}
	return false
}

// option là một sản phẩm cùng các màu dùng được. Giá, giảm giá và môn thể thao giống nhau ở mọi màu.
type option struct{ items []Item }

func (o option) first() Item { return o.items[0] }

func (o option) has(neutral bool) bool {
	for _, item := range o.items {
		if isNeutral(item.Color) == neutral {
			return true
		}
	}
	return false
}

// productSet là một tổ hợp sản phẩm, chưa chọn màu.
type productSet struct {
	parts  []option
	total  float64
	list   float64
	sales  int
	sports int
	tier   int // số nhỏ đáp ứng yêu cầu sát hơn
}

// Build ghép các bộ đồ đúng yêu cầu của khách.
func Build(products []models.Product, prefs Preferences) Result {
	preferred := map[Slot][]option{}
	others := map[Slot][]option{}
	for _, product := range products {
		slot, ok := SlotOf(product.Category)
		if !ok || !fitsGender(product, prefs.Gender) {
			continue
		}
		items := itemsFor(product, slot, prefs)
		if prefs.ColorTone == ToneNeutral && isRequired(slot) {
			neutral := items[:0]
			for _, item := range items {
				if isNeutral(item.Color) {
					neutral = append(neutral, item)
				}
			}
			items = neutral
		}
		if len(items) == 0 {
			continue
		}
		if inBrands(product.Brand, prefs.Brands) {
			preferred[slot] = append(preferred[slot], option{items})
		} else {
			others[slot] = append(others[slot], option{items})
		}
	}

	result := Result{Status: StatusOK}
	var slots []Slot
	pools := map[Slot][]option{}
	var fillable, unavailable []Slot
	for _, slot := range slotOrder {
		if (slot == SlotSocks && !prefs.IncludeSocks) || (slot == SlotAccessory && !prefs.IncludeAccessory) {
			continue
		}
		options := preferred[slot]
		if len(options) == 0 && len(others[slot]) > 0 {
			// Món tuỳ chọn được tự bù; món bắt buộc phải hỏi khách trước
			if !prefs.AllowOtherBrands && isRequired(slot) {
				fillable = append(fillable, slot)
				continue
			}
			options = others[slot]
			for _, entry := range options {
				for i := range entry.items {
					entry.items[i].Note = strings.TrimSpace(entry.items[i].Note + " Bù từ nhãn khác.")
				}
			}
		}
		if len(options) == 0 {
			if isRequired(slot) {
				unavailable = append(unavailable, slot)
			} else {
				result.Notes = append(result.Notes, fmt.Sprintf("Chưa có %s phù hợp nên các bộ không kèm %s.", slotLabels[slot], slotLabels[slot]))
			}
			continue
		}
		slots = append(slots, slot)
		pools[slot] = limitOptions(options, slot, prefs)
	}

	toneText := ""
	if prefs.ColorTone == ToneNeutral {
		toneText = " tông trung tính"
	}
	if len(unavailable) > 0 {
		parts := make([]string, len(unavailable))
		for i, slot := range unavailable {
			parts[i] = fmt.Sprintf("%s (%s)", slotLabels[slot], sizeText(slot, prefs))
		}
		return Result{Status: StatusUnavailable, Missing: labels(unavailable),
			Message: fmt.Sprintf("Chưa có sản phẩm còn hàng%s cho: %s.", toneText, strings.Join(parts, ", "))}
	}
	if len(fillable) > 0 {
		return Result{Status: StatusMissing, Missing: labels(fillable), Message: fmt.Sprintf(
			"Nhãn bạn chọn chưa có %s đúng size%s.", strings.Join(labels(fillable), ", "), toneText)}
	}

	sets := combine(slots, pools, prefs)
	if len(sets) == 0 {
		return Result{Status: StatusNoMatch, Message: "Không ghép được bộ có đúng 1 món màu nổi. Hãy chọn thêm nhãn hoặc đổi tông màu."}
	}
	return selectOutfits(sets, prefs, result)
}

func labels(slots []Slot) []string {
	out := make([]string, len(slots))
	for i, slot := range slots {
		out[i] = slotLabels[slot]
	}
	return out
}

func sizeText(slot Slot, prefs Preferences) string {
	switch slot {
	case SlotTop:
		return "size " + prefs.TopSize
	case SlotBottom:
		return "size " + prefs.BottomSize
	case SlotShoes, SlotSocks:
		return "size giày " + prefs.ShoeSize
	}
	return "còn hàng"
}

func matchesSport(item Item, prefs Preferences) bool {
	return prefs.SportID != "" && item.sportID == prefs.SportID
}

// limitOptions giữ số sản phẩm vừa phải, ưu tiên theo kiểu giá, và luôn còn món rẻ nhất
// cùng món rẻ nhất của mỗi loại màu để điều kiện giá và tông màu không bị sai.
func limitOptions(options []option, slot Slot, prefs Preferences) []option {
	limit := maxCoreOptions
	if !isRequired(slot) {
		limit = maxOptionalOptions
	}
	byPrice := func(a, b Item) bool {
		if a.SalePrice != b.SalePrice {
			return a.SalePrice < b.SalePrice
		}
		if matchesSport(a, prefs) != matchesSport(b, prefs) {
			return matchesSport(a, prefs)
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ProductID < b.ProductID
	}
	sorted := append([]option(nil), options...)
	sort.SliceStable(sorted, func(i, j int) bool { return byPrice(sorted[i].first(), sorted[j].first()) })
	var required []option // theo thứ tự giá tăng dần
	var neutral, accent bool
	for i, entry := range sorted {
		keep := i == 0
		if !neutral && entry.has(true) {
			neutral, keep = true, true
		}
		if !accent && entry.has(false) {
			accent, keep = true, true
		}
		if keep {
			required = append(required, entry)
		}
	}

	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].first(), sorted[j].first()
		if prefs.PriceMode == PriceSale && a.OnSale != b.OnSale {
			return a.OnSale
		}
		if prefs.PriceMode != PriceBest && matchesSport(a, prefs) != matchesSport(b, prefs) {
			return matchesSport(a, prefs)
		}
		return byPrice(a, b)
	})
	if len(sorted) <= limit {
		return sorted
	}
	kept := required
	taken := map[string]bool{}
	for _, entry := range kept {
		taken[entry.first().ProductID] = true
	}
	for _, entry := range sorted {
		if len(kept) >= limit {
			break
		}
		if !taken[entry.first().ProductID] {
			kept = append(kept, entry)
		}
	}
	return kept
}

// singleAccentPossible: có cách chọn màu để đúng một trong ba món chính mang màu nổi.
func singleAccentPossible(core []option) bool {
	for i := range core {
		if !core[i].has(false) {
			continue
		}
		rest := true
		for j := range core {
			if j != i && !core[j].has(true) {
				rest = false
			}
		}
		if rest {
			return true
		}
	}
	return false
}

// combine ghép mọi tổ hợp sản phẩm đạt tông màu. Ba vị trí bắt buộc luôn đứng đầu slots.
func combine(slots []Slot, pools map[Slot][]option, prefs Preferences) []productSet {
	var sets []productSet
	parts := make([]option, len(slots))
	var walk func(depth int)
	walk = func(depth int) {
		if depth == 3 && prefs.ColorTone == ToneAccent && !singleAccentPossible(parts[:3]) {
			return
		}
		if depth == len(slots) {
			set := productSet{parts: append([]option(nil), parts...)}
			for _, part := range parts {
				item := part.first()
				set.total += item.SalePrice
				set.list += item.Price
				if item.OnSale {
					set.sales++
				}
				if matchesSport(item, prefs) {
					set.sports++
				}
			}
			sets = append(sets, set)
			return
		}
		for _, entry := range pools[slots[depth]] {
			parts[depth] = entry
			walk(depth + 1)
		}
	}
	walk(0)
	return sets
}

// selectOutfits lọc theo kiểu giá và môn thể thao, chia nhóm ưu tiên rồi tạo danh sách cho AI lựa.
func selectOutfits(sets []productSet, prefs Preferences, result Result) Result {
	cheapest := sets[0].total
	mostSales := 0
	for _, set := range sets {
		cheapest = math.Min(cheapest, set.total)
		mostSales = max(mostSales, set.sales)
	}

	// priceTier: 0 đúng yêu cầu giá, 1 phần nới thêm, -1 loại
	priceTier := func(set productSet) int {
		switch prefs.PriceMode {
		case PriceSale:
			if set.sales == mostSales {
				return 0
			}
		case PriceBudget:
			if set.total <= prefs.Budget {
				return 0
			}
		default:
			if set.total-cheapest < 1 {
				return 0
			}
			if set.total <= cheapest*bestTolerance+0.001 {
				return 1
			}
		}
		return -1
	}
	if prefs.PriceMode == PriceSale && mostSales == 0 {
		return Result{Status: StatusNoMatch, Message: "Hiện không có món đang giảm giá phù hợp. Hãy thử kiểu giá khác."}
	}

	var matched []productSet
	mostSports, cheapestSports := 0, 0 // số món đúng môn tối đa: trong mọi bộ đạt giá, và trong nhóm đúng giá nhất
	for _, set := range sets {
		tier := priceTier(set)
		if tier < 0 {
			continue
		}
		mostSports = max(mostSports, set.sports)
		if tier == 0 {
			cheapestSports = max(cheapestSports, set.sports)
		}
		set.tier = tier
		matched = append(matched, set)
	}
	if len(matched) == 0 {
		message := fmt.Sprintf("Ngân sách chưa đủ. Bộ rẻ nhất phù hợp là %s.", formatVnd(cheapest))
		if prefs.IncludeSocks || prefs.IncludeAccessory {
			message += " Bạn có thể bỏ chọn tất hoặc phụ kiện."
		}
		return Result{Status: StatusNoMatch, Message: message}
	}

	// Môn thể thao: được ít hơn bộ nhiều nhất tối đa 1 món. Riêng bộ đúng môn nhất trong nhóm
	// đúng giá nhất luôn được giữ, vì yêu cầu về giá đứng trước.
	eligible := matched[:0]
	for _, set := range matched {
		keep := set.sports >= mostSports-1 || (set.tier == 0 && set.sports == cheapestSports)
		if prefs.SportID != "" && !keep {
			continue
		}
		set.tier *= len(slotOrder) + 1
		if prefs.SportID != "" {
			set.tier += mostSports - set.sports
		}
		eligible = append(eligible, set)
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		a, b := eligible[i], eligible[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if prefs.PriceMode != PriceBest {
			if left, right := a.list-a.total, b.list-b.total; left != right {
				return left > right
			}
		}
		return a.total < b.total
	})

	chosen, needs := shortlist(eligible)
	result.Candidates, result.Positions = candidates(chosen, needs, prefs, cheapest)

	if count := len(result.Positions); count < MaxOutfits {
		result.Notes = append(result.Notes, fmt.Sprintf("Chỉ có %d bộ đúng với yêu cầu của bạn.", count))
	}
	if prefs.SportID != "" && mostSports == 0 && !hasSport(chosen) {
		result.Notes = append(result.Notes, strings.TrimSpace("Chưa ghép được bộ có món đúng môn "+prefs.SportName)+" trong yêu cầu này.")
	}
	return result
}

func hasSport(groups [][]productSet) bool {
	for _, group := range groups {
		for _, set := range group {
			if set.sports > 0 {
				return true
			}
		}
	}
	return false
}

// shortlist lấy lần lượt từng nhóm ưu tiên tới khi đủ số bộ. needs[i] là số bộ phải chọn trong nhóm i,
// nên bộ ở nhóm sát yêu cầu hơn không bao giờ bị AI bỏ qua.
func shortlist(sorted []productSet) (groups [][]productSet, needs []int) {
	remaining := MaxOutfits
	for start := 0; start < len(sorted) && remaining > 0; {
		end := start
		for end < len(sorted) && sorted[end].tier == sorted[start].tier {
			end++
		}
		group := diverse(sorted[start:end], maxChoiceSets)
		need := min(remaining, len(group))
		groups, needs = append(groups, group), append(needs, need)
		remaining -= need
		start = end
	}
	return groups, needs
}

// diverse chọn các tổ hợp khác nhau rõ rệt (khác ít nhất 2 sản phẩm) trước, rồi mới bù tổ hợp gần giống.
func diverse(sorted []productSet, limit int) []productSet {
	var picked []productSet
	used := make([]bool, len(sorted))
	for _, minDifference := range []int{2, 1} {
		for i, set := range sorted {
			if len(picked) >= limit {
				return picked
			}
			if used[i] {
				continue
			}
			distinct := true
			for _, other := range picked {
				if difference(set, other) < minDifference {
					distinct = false
					break
				}
			}
			if distinct {
				picked = append(picked, set)
				used[i] = true
			}
		}
	}
	return picked
}

// difference đếm số sản phẩm của a không có trong b; đổi màu không tính là khác.
func difference(a, b productSet) int {
	ids := map[string]bool{}
	for _, part := range b.parts {
		ids[part.first().ProductID] = true
	}
	count := 0
	for _, part := range a.parts {
		if !ids[part.first().ProductID] {
			count++
		}
	}
	return count
}

// candidates chọn màu cho từng tổ hợp: mỗi tổ hợp có bản phối đẹp nhất, còn chỗ thì thêm bản phối khác.
func candidates(groups [][]productSet, needs []int, prefs Preferences, cheapest float64) ([]Outfit, [][]int) {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	extra := max(0, maxCandidates-total)

	var outfits []Outfit
	var positions [][]int
	set := 0
	for g, group := range groups {
		colorings := make([][][]Item, len(group))
		for i, entry := range group {
			colorings[i] = colorVariants(entry, prefs.ColorTone, 1+extra)
		}
		first := len(outfits)
		// Vòng đầu lấy bản phối đẹp nhất của mọi tổ hợp, các vòng sau thêm màu khác nếu còn chỗ
		for round, added := 0, true; added && (round == 0 || extra > 0); round++ {
			added = false
			for i, entry := range group {
				if round >= len(colorings[i]) || (round > 0 && extra == 0) {
					continue
				}
				if round > 0 {
					extra--
				}
				outfits = append(outfits, newOutfit(entry, colorings[i][round], set+i+1, prefs, cheapest))
				added = true
			}
		}
		set += len(group)
		allowed := make([]int, 0, len(outfits)-first)
		for i := first; i < len(outfits); i++ {
			allowed = append(allowed, i)
		}
		for range needs[g] {
			positions = append(positions, allowed)
		}
	}
	return outfits, positions
}

// colorVariants trả tối đa limit cách chọn màu đạt tông yêu cầu, bản hài hoà nhất đứng trước.
func colorVariants(set productSet, tone string, limit int) [][]Item {
	type scored struct {
		items []Item
		score int
	}
	var best []scored
	items := make([]Item, len(set.parts))
	var walk func(depth int)
	walk = func(depth int) {
		if depth == len(set.parts) {
			if tone == ToneAccent {
				accents := 0
				for _, item := range items {
					if isRequired(item.Slot) && !isNeutral(item.Color) {
						accents++
					}
				}
				if accents != 1 {
					return
				}
			}
			entry := scored{append([]Item(nil), items...), clash(items)}
			at := sort.Search(len(best), func(i int) bool { return best[i].score > entry.score })
			best = append(best[:at], append([]scored{entry}, best[at:]...)...)
			if len(best) > limit {
				best = best[:limit]
			}
			return
		}
		for _, item := range set.parts[depth].items {
			items[depth] = item
			walk(depth + 1)
		}
	}
	walk(0)
	out := make([][]Item, len(best))
	for i, entry := range best {
		out[i] = entry.items
	}
	return out
}

// clash chấm độ lệch màu theo cùng quy tắc phối trong prompt của stylist; càng thấp càng hài hoà.
func clash(items []Item) int {
	colors := map[Slot]string{}
	coreAccents, allColors := map[string]bool{}, map[string]bool{}
	for _, item := range items {
		color := strings.ToLower(item.Color)
		colors[item.Slot] = color
		allColors[color] = true
		if isRequired(item.Slot) && !isNeutral(color) {
			coreAccents[color] = true
		}
	}
	score := len(allColors)
	if len(coreAccents) > 1 {
		score += (len(coreAccents) - 1) * 100
	}
	for _, item := range items {
		color := strings.ToLower(item.Color)
		if !isRequired(item.Slot) && !isNeutral(color) && !coreAccents[color] {
			score += 50
		}
	}
	if !isNeutral(colors[SlotTop]) && !isNeutral(colors[SlotBottom]) {
		score += 20
	}
	if shoes := colors[SlotShoes]; !isNeutral(shoes) && shoes != colors[SlotTop] && shoes != colors[SlotBottom] {
		score += 10
	}
	return score
}

func newOutfit(set productSet, items []Item, number int, prefs Preferences, cheapest float64) Outfit {
	outfit := Outfit{
		Items: items, Total: set.total, ListTotal: set.list,
		Savings: math.Max(0, set.list-set.total), Set: number,
	}
	switch prefs.PriceMode {
	case PriceSale:
		outfit.Labels = append(outfit.Labels, fmt.Sprintf("%d/%d món đang giảm giá", set.sales, len(items)))
	case PriceBudget:
		if left := prefs.Budget - set.total; left >= 1 {
			outfit.Labels = append(outfit.Labels, "Còn dư "+formatVnd(left))
		} else {
			outfit.Labels = append(outfit.Labels, "Vừa đủ ngân sách")
		}
	default:
		if set.total-cheapest < 1 {
			outfit.Labels = append(outfit.Labels, "Rẻ nhất")
		} else {
			percent := math.Ceil((set.total/cheapest-1)*100 - 0.001)
			outfit.Labels = append(outfit.Labels, fmt.Sprintf("Đắt hơn %.0f%%", math.Max(1, percent)))
		}
	}
	if prefs.SportID != "" {
		outfit.Labels = append(outfit.Labels, strings.TrimSpace(
			fmt.Sprintf("%d/%d món đúng môn %s", set.sports, len(items), prefs.SportName)))
	}
	return outfit
}

func formatVnd(value float64) string {
	digits := fmt.Sprintf("%.0f", value)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return digits + "₫"
}
