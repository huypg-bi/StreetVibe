import { useCallback, useEffect, useMemo, useState } from "react";
import { getCurrency } from "../api/currencyApi";
import { formatUsd, formatVnd } from "../utils/pricing";
import { toast } from "../utils/toast";
import { CurrencyContext } from "./CurrencyContext";

const STORAGE_KEY = "streetvibe:currency";
const readPreference = (value) => (value === "USD" ? "USD" : "VND");
// Số tiền VND do server viết sẵn trong câu, ví dụ "Còn dư 500.000₫" (kết quả lưu từ trước còn khoảng trắng)
const VND_IN_TEXT = /\d+(?:\.\d{3})* ?₫/g;

// Loại tiền hiển thị dùng chung cho mọi trang mua sắm; giá gốc và thanh toán luôn là VND
export function CurrencyProvider({ children }) {
    const [preferred, setPreferred] = useState(() => readPreference(localStorage.getItem(STORAGE_KEY)));
    const [rate, setRate] = useState(null); // số VND cho 1 USD

    const loadRate = useCallback(async () => {
        const data = await getCurrency();
        if (!(data?.usd_rate > 0)) throw new Error("Tỷ giá không hợp lệ");
        setRate(data.usd_rate);
    }, []);

    useEffect(() => {
        // eslint-disable-next-line react-hooks/set-state-in-effect -- setState chạy sau await
        loadRate().catch((error) => console.error("Không thể tải tỷ giá:", error));
    }, [loadRate]);

    // Đổi ở tab này thì các tab đang mở khác cũng đổi theo
    useEffect(() => {
        const sync = (event) => {
            if (event.key === STORAGE_KEY) setPreferred(readPreference(event.newValue));
        };
        window.addEventListener("storage", sync);
        return () => window.removeEventListener("storage", sync);
    }, []);

    // Chưa có tỷ giá thì vẫn hiện VND, không đoán
    const currency = preferred === "USD" && rate ? "USD" : "VND";

    const formatMoney = useCallback(
        (vnd) => (currency === "USD" ? formatUsd(Number(vnd || 0) / rate) : formatVnd(vnd)),
        [currency, rate]
    );

    const convertText = useCallback(
        (text) => String(text || "").replace(VND_IN_TEXT, (amount) => formatMoney(Number(amount.replace(/\D/g, "")))),
        [formatMoney]
    );

    const toggleCurrency = useCallback(async () => {
        const next = currency === "USD" ? "VND" : "USD";
        if (next === "USD" && !rate) {
            try {
                await loadRate();
            } catch (error) {
                console.error("Không thể tải tỷ giá:", error);
                toast.error("Chưa tải được tỷ giá. Vui lòng thử lại.");
                return;
            }
        }
        localStorage.setItem(STORAGE_KEY, next);
        setPreferred(next);
    }, [currency, rate, loadRate]);

    const value = useMemo(
        () => ({ currency, rate, formatMoney, convertText, toggleCurrency, applyRate: setRate }),
        [currency, rate, formatMoney, convertText, toggleCurrency]
    );

    return <CurrencyContext.Provider value={value}>{children}</CurrencyContext.Provider>;
}
