package aiapi

// Resolve trả một bộ cho mỗi vị trí, các bộ không trùng sản phẩm. Lựa chọn hợp lệ của AI được giữ;
// vị trí AI chọn sai, chọn trùng hoặc bỏ trống thì lấy bộ chưa dùng đầu tiên và không kèm lời giải thích.
// Gọi với picks rỗng để lấy kết quả theo thứ tự của bộ lọc.
func Resolve(candidates []Candidate, positions [][]int, picks []Pick) []Pick {
	chosen := make([]*Pick, len(positions))
	used := map[int]bool{} // theo Candidate.Set
	free := func(position, index int) bool {
		for _, allowed := range positions[position] {
			if allowed == index {
				return index >= 0 && index < len(candidates) && !used[candidates[index].Set]
			}
		}
		return false
	}
	take := func(position int, pick Pick) {
		chosen[position] = &pick
		used[candidates[pick.Index].Set] = true
	}

	for i := range positions {
		if i < len(picks) && free(i, picks[i].Index) {
			take(i, picks[i])
		}
	}
	var result []Pick
	for i := range positions {
		if chosen[i] == nil {
			for _, index := range positions[i] {
				if free(i, index) {
					take(i, Pick{Index: index})
					break
				}
			}
		}
		if chosen[i] != nil {
			result = append(result, *chosen[i])
		}
	}
	return result
}
