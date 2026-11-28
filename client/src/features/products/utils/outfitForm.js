// Lựa chọn trong popup tạo outfit và kết quả lần ghép gần nhất
import { profileGenderOf, recommendSize } from "./sizeAdvisor";

export const SHOE_SIZE_KEY = "streetvibe:shoe-size";
const SESSION_KEY = "streetvibe:outfit";

export function initialForm(user) {
    return {
        gender: "",
        height: user?.height_cm ? String(user.height_cm) : "",
        weight: user?.weight_kg ? String(user.weight_kg) : "",
        topSize: null, // null = theo gợi ý từ số đo
        bottomSize: null,
        shoeSize: localStorage.getItem(SHOE_SIZE_KEY) || "",
        brands: [],
        priceMode: "best",
        budget: "",
        budgetCurrency: "VND", // loại tiền khách đã gõ ngân sách
        colorTone: "any",
        sportId: "",
        includeSocks: false,
        includeAccessory: false,
    };
}

// Bộ lọc ở cột trái điền sẵn nhãn và môn. Chỉ ghi đè khi bộ lọc vừa đổi, để giữ lựa chọn khách đã sửa trong popup.
export function applyCatalogFilters(form, previous, current) {
    const next = { ...form };
    if (current.brand !== previous.brand) next.brands = current.brand ? [current.brand] : [];
    if (current.sportId !== previous.sportId) next.sportId = current.sportId;
    return next;
}

// Giới tính lấy từ hồ sơ; chỉ khi hồ sơ chưa chọn Nam/Nữ mới chọn trong popup
export function resolveSizes(form, user) {
    const profileGender = profileGenderOf(user);
    const gender = profileGender || form.gender;
    const suggested = (garment) =>
        recommendSize({ gender, garment, heightCm: form.height, weightKg: form.weight })?.size || "";
    return {
        profileGender,
        gender,
        topSize: form.topSize ?? suggested("top"),
        bottomSize: form.bottomSize ?? suggested("bottom"),
    };
}

// Ngân sách gửi lên server luôn là VND
export function budgetInVnd(form, rate) {
    const typed = Number(form.budget) || 0;
    if (form.budgetCurrency !== "USD") return typed;
    return rate ? Math.round(typed * rate) : 0;
}

// Số hiện trong ô nhập theo loại tiền đang xem; giữ nguyên chữ khách gõ nếu chưa đổi loại tiền
export function budgetForInput(form, currency, rate) {
    if (form.budget === "" || (form.budgetCurrency || "VND") === currency) return form.budget;
    const vnd = budgetInVnd(form, rate);
    if (!vnd) return "";
    return String(currency === "USD" ? Math.round((vnd / rate) * 100) / 100 : vnd);
}

// Giữ trong phiên của tab: mở một món để xem rồi quay lại vẫn còn kết quả, không mất lượt
export function readSavedOutfit() {
    try {
        return JSON.parse(sessionStorage.getItem(SESSION_KEY));
    } catch {
        return null;
    }
}

export function writeSavedOutfit(saved) {
    sessionStorage.setItem(SESSION_KEY, JSON.stringify(saved));
}
