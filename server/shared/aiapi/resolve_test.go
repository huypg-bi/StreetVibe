package aiapi

import (
	"reflect"
	"testing"
)

func TestResolve(t *testing.T) {
	// 0 và 1 cùng sản phẩm (khác màu); vị trí đầu bắt buộc lấy bộ 0 hoặc 1
	candidates := []Candidate{{Set: 1}, {Set: 1}, {Set: 2}, {Set: 3}, {Set: 4}}
	positions := [][]int{{0, 1}, {2, 3, 4}, {2, 3, 4}}

	cases := map[string]struct {
		picks []Pick
		want  []Pick
	}{
		"không có AI":         {nil, []Pick{{Index: 0}, {Index: 2}, {Index: 3}}},
		"giữ lựa chọn của AI": {[]Pick{{1, "a"}, {4, "b"}, {2, "c"}}, []Pick{{1, "a"}, {4, "b"}, {2, "c"}}},
		"chọn trùng":          {[]Pick{{0, "a"}, {3, "b"}, {3, "c"}}, []Pick{{0, "a"}, {3, "b"}, {Index: 2}}},
		"ra ngoài nhóm":       {[]Pick{{4, "a"}, {2, "b"}, {3, "c"}}, []Pick{{Index: 0}, {2, "b"}, {3, "c"}}},
		"bù không được lấn bộ AI đã chọn": {[]Pick{{0, "a"}, {Index: -1}, {2, "c"}}, []Pick{{0, "a"}, {Index: 3}, {2, "c"}}},
	}
	for name, test := range cases {
		if got := Resolve(candidates, positions, test.picks); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %+v want %+v", name, got, test.want)
		}
	}
}
