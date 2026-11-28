import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Sparkles } from "lucide-react";
import { getBrands } from "../api/productsApi";
import { getAttributes } from "../../../shared/api/marketplaceApi";
import { filterSizesByFootwear, sortSizeNames } from "../utils/categoryHierarchy";
import { SIZE_GENDERS } from "../utils/sizeAdvisor";
import { budgetForInput, budgetInVnd, resolveSizes } from "../utils/outfitForm";
import { useCurrency } from "../../../shared/hooks/useCurrency";
import { formatVnd } from "../../../shared/utils/pricing";
import { toast } from "../../../shared/utils/toast";

const PRICE_MODES = [
    { value: "best", label: "Giá tốt nhất", hint: "Rẻ nhất trước, thiếu bộ thì đắt hơn tối đa 10%" },
    { value: "sale", label: "Đang giảm giá", hint: "Chỉ các bộ nhiều món giảm nhất" },
    { value: "budget", label: "Dưới ngân sách", hint: "Không vượt số tiền bạn nhập" },
];

const COLOR_TONES = [
    { value: "neutral", label: "Trung tính", hint: "Áo, quần, giày chỉ đen, trắng, xám, be" },
    { value: "accent", label: "Có điểm nhấn", hint: "Đúng 1 trong 3 món mang màu nổi" },
    { value: "any", label: "Không quan trọng", hint: "Màu nào cũng được" },
];

function ModeGroup({ name, options, value, onChange }) {
    return (
        <div className="outfit-modes">
            {options.map((option) => (
                <label key={option.value} className="outfit-mode">
                    <input type="radio" name={name} checked={value === option.value} onChange={() => onChange(option.value)} />
                    <strong>{option.label}</strong>
                    <small>{option.hint}</small>
                </label>
            ))}
        </div>
    );
}

export default function OutfitForm({
    user, form, quota, quotaText, feedback, submitting, onChange, onSubmit, onShowResult, onClose,
}) {
    const [options, setOptions] = useState({ brands: [], sports: [], sizes: [], loading: true });
    const outOfTurns = quota?.remaining === 0;
    const { currency, rate, convertText } = useCurrency();
    const inUsd = currency === "USD";

    useEffect(() => {
        let active = true;
        Promise.all([getBrands(), getAttributes()])
            .then(([brands, attributes]) => {
                if (!active) return;
                setOptions({ brands, sports: attributes?.sports || [], sizes: attributes?.sizes || [], loading: false });
            })
            .catch((error) => {
                console.error("Không thể tải lựa chọn ghép outfit:", error);
                if (!active) return;
                setOptions((current) => ({ ...current, loading: false }));
                toast.error("Không thể tải lựa chọn ghép outfit. Vui lòng thử lại.");
            });
        return () => { active = false; };
    }, []);

    const { profileGender, gender, topSize, bottomSize } = resolveSizes(form, user);
    const footwear = new Set(filterSizesByFootwear(options.sizes, true).map((size) => size.name));
    const shoeSizes = sortSizeNames([...footwear]);
    const apparelSizes = sortSizeNames(options.sizes.filter((size) => !footwear.has(size.name)).map((size) => size.name));

    // Đổi số đo thì size áo, quần quay về theo gợi ý
    const updateMeasure = (changes) => onChange({ ...changes, topSize: null, bottomSize: null });
    const toggleBrand = (brand, checked) =>
        onChange({ brands: checked ? [...form.brands, brand] : form.brands.filter((item) => item !== brand) });

    return (
        <form
            className="outfit-form"
            onSubmit={(event) => {
                event.preventDefault();
                onSubmit(false);
            }}
        >
            <fieldset>
                <legend>01 // SỐ ĐO CỦA BẠN</legend>
                <div className="outfit-grid">
                    <label>
                        GIỚI TÍNH
                        <select value={gender} disabled={Boolean(profileGender)} onChange={(event) => updateMeasure({ gender: event.target.value })}>
                            <option value="">Chọn giới tính</option>
                            {SIZE_GENDERS.map((value) => <option key={value} value={value}>{value}</option>)}
                        </select>
                        {profileGender && <small>Theo hồ sơ. <Link to="/profile">Đổi</Link></small>}
                    </label>
                    <label>
                        CHIỀU CAO (CM)
                        <input type="number" min="50" max="250" value={form.height} onChange={(event) => updateMeasure({ height: event.target.value })} />
                    </label>
                    <label>
                        CÂN NẶNG (KG)
                        <input type="number" min="20" max="300" step="0.1" value={form.weight} onChange={(event) => updateMeasure({ weight: event.target.value })} />
                    </label>
                    <label>
                        SIZE ÁO
                        <select value={topSize} onChange={(event) => onChange({ topSize: event.target.value })}>
                            <option value="">Chọn size</option>
                            {apparelSizes.map((size) => <option key={size} value={size}>{size}</option>)}
                        </select>
                    </label>
                    <label>
                        SIZE QUẦN
                        <select value={bottomSize} onChange={(event) => onChange({ bottomSize: event.target.value })}>
                            <option value="">Chọn size</option>
                            {apparelSizes.map((size) => <option key={size} value={size}>{size}</option>)}
                        </select>
                    </label>
                    <label>
                        SIZE GIÀY
                        <select value={form.shoeSize} onChange={(event) => onChange({ shoeSize: event.target.value })}>
                            <option value="">Chọn size</option>
                            {shoeSizes.map((size) => <option key={size} value={size}>{size}</option>)}
                        </select>
                    </label>
                </div>
                <p className="outfit-hint">Size áo, quần được gợi ý từ giới tính và số đo, bạn có thể chọn lại.</p>
            </fieldset>

            <fieldset>
                <legend>02 // NHÃN HÀNG</legend>
                <div className="outfit-chips">
                    {options.brands.map((brand) => (
                        <label key={brand} className="outfit-chip">
                            <input type="checkbox" checked={form.brands.includes(brand)} onChange={(event) => toggleBrand(brand, event.target.checked)} />
                            {brand}
                        </label>
                    ))}
                </div>
                <p className="outfit-hint">Không chọn nhãn nào nghĩa là lấy tất cả nhãn. Nhãn và môn được điền sẵn theo bộ lọc của trang.</p>
            </fieldset>

            <fieldset>
                <legend>03 // KIỂU GIÁ</legend>
                <ModeGroup name="price-mode" options={PRICE_MODES} value={form.priceMode} onChange={(priceMode) => onChange({ priceMode })} />
                {form.priceMode === "budget" && (
                    <label>
                        NGÂN SÁCH CHO CẢ BỘ ({inUsd ? "$" : "₫"})
                        <input
                            type="number"
                            min={inUsd ? "0.01" : "1"}
                            step="any"
                            placeholder={inUsd ? "Ví dụ: 150" : "Ví dụ: 4000000"}
                            value={budgetForInput(form, currency, rate)}
                            onChange={(event) => onChange({ budget: event.target.value, budgetCurrency: currency })}
                        />
                        {inUsd && budgetInVnd(form, rate) > 0 && <small>≈ {formatVnd(budgetInVnd(form, rate))}</small>}
                    </label>
                )}
            </fieldset>

            <fieldset>
                <legend>04 // TÔNG MÀU MUỐN MẶC</legend>
                <ModeGroup name="color-tone" options={COLOR_TONES} value={form.colorTone} onChange={(colorTone) => onChange({ colorTone })} />
            </fieldset>

            <fieldset>
                <legend>05 // TÙY CHỌN THÊM</legend>
                <label>
                    MÔN THỂ THAO
                    <select value={form.sportId} onChange={(event) => onChange({ sportId: event.target.value })}>
                        <option value="">Không ưu tiên môn nào</option>
                        {options.sports.map((sport) => <option key={sport.id} value={sport.id}>{sport.name}</option>)}
                    </select>
                </label>
                <div className="outfit-chips">
                    <label className="outfit-chip">
                        <input type="checkbox" checked={form.includeSocks} onChange={(event) => onChange({ includeSocks: event.target.checked })} />
                        Thêm tất
                    </label>
                    <label className="outfit-chip">
                        <input type="checkbox" checked={form.includeAccessory} onChange={(event) => onChange({ includeAccessory: event.target.checked })} />
                        Thêm phụ kiện
                    </label>
                </div>
            </fieldset>

            {feedback && (
                <div className="outfit-feedback" role="status">
                    <p>{convertText(feedback.message)}</p>
                    {feedback.status === "missing" && (
                        <button type="button" className="btn-brutal-outline" disabled={submitting || outOfTurns} onClick={() => onSubmit(true)}>
                            BÙ BẰNG NHÃN KHÁC
                        </button>
                    )}
                </div>
            )}

            {quotaText && <p className={`outfit-quota${outOfTurns ? " empty" : ""}`} role="status">{quotaText} trên máy này.</p>}

            <div className="outfit-actions">
                <button type="button" className="btn-brutal-outline" onClick={onClose}>ĐÓNG</button>
                {onShowResult && <button type="button" className="btn-brutal-outline" onClick={onShowResult}>XEM KẾT QUẢ TRƯỚC</button>}
                <button type="submit" className="btn-brutal" disabled={submitting || options.loading || outOfTurns}>
                    <Sparkles size={15} />
                    {submitting ? "AI ĐANG CHỌN ĐỒ..." : "GHÉP OUTFIT"}
                </button>
            </div>
        </form>
    );
}
