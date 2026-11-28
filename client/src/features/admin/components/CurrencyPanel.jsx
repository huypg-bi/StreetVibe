import { useEffect, useState } from "react";
import { getCurrency, updateCurrency } from "../../../shared/api/currencyApi";
import { useCurrency } from "../../../shared/hooks/useCurrency";
import { formatUsd, formatVnd, formatVnDateTime } from "../../../shared/utils/pricing";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import "../styles/currencyPanel.css";

const MIN_RATE = 10000;
const MAX_RATE = 100000;
const EXAMPLES = [630000, 1700000, 7850000];

const isValidRate = (value) => Number.isInteger(value) && value >= MIN_RATE && value <= MAX_RATE;

// Admin đặt tỷ giá dùng để hiển thị giá bằng USD trên cửa hàng
export default function CurrencyPanel() {
    const { applyRate } = useCurrency();
    const [saved, setSaved] = useState(null); // { usd_rate, updated_at }
    const [input, setInput] = useState("");
    const [saving, setSaving] = useState(false);
    const rate = Number(input);

    useEffect(() => {
        let active = true;
        getCurrency()
            .then((data) => {
                if (!active) return;
                setSaved(data);
                setInput(String(data.usd_rate));
            })
            .catch((error) => {
                console.error("Không thể tải tỷ giá:", error);
                if (active) toast.error("Không thể tải tỷ giá.");
            });
        return () => { active = false; };
    }, []);

    const submit = async (event) => {
        event.preventDefault();
        if (!isValidRate(rate)) {
            toast.error(`Tỷ giá phải là số nguyên từ ${formatVnd(MIN_RATE)} đến ${formatVnd(MAX_RATE)}.`);
            return;
        }
        setSaving(true);
        try {
            const data = await updateCurrency(rate);
            setSaved(data);
            applyRate(data.usd_rate);
            toast.success("Đã cập nhật tỷ giá.");
        } catch (error) {
            console.error("Không thể lưu tỷ giá:", error);
            toast.error(getErrorMessage(error, "Không thể lưu tỷ giá."));
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="currency-panel">
            <header>
                <h1>Tỷ giá USD</h1>
                <p>Dùng để hiển thị giá bằng USD khi khách bấm nút đổi tiền. Giá sản phẩm và thanh toán vẫn bằng VND.</p>
            </header>

            <form onSubmit={submit} noValidate>
                <label htmlFor="currency-rate">1 USD BẰNG BAO NHIÊU ĐỒNG (₫)</label>
                <div className="currency-panel-row">
                    <input
                        id="currency-rate"
                        type="number"
                        inputMode="numeric"
                        min={MIN_RATE}
                        max={MAX_RATE}
                        step="1"
                        value={input}
                        disabled={!saved}
                        onChange={(event) => setInput(event.target.value)}
                    />
                    <button type="submit" disabled={!saved || saving || rate === saved.usd_rate}>
                        {saving ? "ĐANG LƯU..." : "LƯU TỶ GIÁ"}
                    </button>
                </div>
                <small>
                    {saved?.updated_at
                        ? `Cập nhật lần cuối: ${formatVnDateTime(saved.updated_at)}`
                        : saved ? "Đang dùng tỷ giá mặc định." : "Đang tải..."}
                </small>
            </form>

            <section>
                <h2>Ví dụ quy đổi</h2>
                {isValidRate(rate) ? (
                    <ul>
                        {EXAMPLES.map((price) => (
                            <li key={price}><span>{formatVnd(price)}</span><b>{formatUsd(price / rate)}</b></li>
                        ))}
                    </ul>
                ) : (
                    <p>Nhập tỷ giá từ {formatVnd(MIN_RATE)} đến {formatVnd(MAX_RATE)} để xem ví dụ.</p>
                )}
            </section>
        </div>
    );
}
