// Tính số liệu cho trang tổng quan từ đơn hàng, kho và người dùng thật
export const LOW_STOCK = 5;
const VN_ZONE = "Asia/Ho_Chi_Minh";

// "2026-11-28" theo giờ Việt Nam
export const vnDayKey = (value) => new Date(value).toLocaleDateString("en-CA", { timeZone: VN_ZONE });

// Doanh thu chỉ tính đơn đã thanh toán
export const paidOrders = (orders) => orders.filter((order) => order.payment_status === "PAID");

export const sumAmount = (orders) => orders.reduce((total, order) => total + Number(order.total_amount || 0), 0);

// Doanh thu từng ngày trong `days` ngày gần nhất (tính cả hôm nay), theo ngày tạo đơn
export function revenueByDay(orders, days, now = new Date()) {
    const today = Date.parse(`${vnDayKey(now)}T00:00:00Z`);
    const series = Array.from({ length: days }, (_, index) => {
        const key = new Date(today - (days - 1 - index) * 86400000).toISOString().slice(0, 10);
        const [, month, day] = key.split("-");
        return { key, label: `${day}/${month}`, revenue: 0, orders: 0 };
    });
    const byKey = new Map(series.map((point) => [point.key, point]));
    for (const order of paidOrders(orders)) {
        const point = byKey.get(vnDayKey(order.created_at));
        if (!point) continue;
        point.revenue += Number(order.total_amount || 0);
        point.orders += 1;
    }
    return series;
}

// Mốc trên cùng của trục tung: số tròn 1, 2, 2.5 hoặc 5 nhân lũy thừa của 10
export function niceMax(value) {
    if (!(value > 0)) return 0;
    const base = 10 ** Math.floor(Math.log10(value));
    return [1, 2, 2.5, 5, 10].map((step) => step * base).find((limit) => limit >= value);
}

export function formatShortVnd(value) {
    const short = (number, unit) => `${number.toLocaleString("vi-VN", { maximumFractionDigits: 2 })} ${unit}`;
    if (value >= 1e9) return short(value / 1e9, "tỷ");
    if (value >= 1e6) return short(value / 1e6, "tr");
    if (value >= 1e3) return short(value / 1e3, "N");
    return String(value);
}

// Hàng bán được là tổng tồn của các màu, size; chưa có biến thể thì chưa bán được
export const availableStock = (product) =>
    (product.variants || []).reduce((total, variant) => total + Number(variant.stock_quantity || 0), 0);

export function stockState(product) {
    if (!product.variants?.length) return { label: "Chưa có size", tone: "dim" };
    const stock = availableStock(product);
    if (stock <= 0) return { label: "Hết hàng", tone: "alert" };
    return stock <= LOW_STOCK ? { label: "Sắp hết", tone: "alert" } : { label: "Còn hàng", tone: "outline" };
}

// Tồn ít xếp trước để thấy ngay chỗ cần nhập thêm
export const lowestStock = (products, count) =>
    [...products]
        .sort((a, b) => availableStock(a) - availableStock(b) || String(a.name).localeCompare(String(b.name), "vi"))
        .slice(0, count);
