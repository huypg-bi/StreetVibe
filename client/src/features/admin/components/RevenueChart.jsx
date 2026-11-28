import { useState } from "react";
import { formatVnd } from "../../../shared/utils/pricing";
import { formatShortVnd, niceMax, revenueByDay } from "../utils/dashboardData";

const RANGES = [7, 14, 30];

// Biểu đồ cột doanh thu theo ngày. Ngày không có doanh thu thì không vẽ cột.
export default function RevenueChart({ orders }) {
    const [days, setDays] = useState(14);
    const series = orders ? revenueByDay(orders, days) : [];
    const total = series.reduce((sum, point) => sum + point.revenue, 0);
    const top = niceMax(Math.max(0, ...series.map((point) => point.revenue)));
    // Khoảng dài thì chỉ ghi nhãn cách ngày để không chồng chữ
    const labelEvery = days > 14 ? 5 : 1;

    return (
        <section className="dash-card">
            <header className="dash-card-head">
                <div>
                    <span className="dash-eyebrow">[REVENUE // THEO NGÀY]</span>
                    <h3>Biểu đồ doanh thu</h3>
                </div>
                <div className="dash-chart-tools">
                    <strong>{orders ? `${days} ngày: ${formatVnd(total)}` : "—"}</strong>
                    <div role="group" aria-label="Khoảng thời gian">
                        {RANGES.map((range) => (
                            <button key={range} type="button" aria-pressed={days === range} onClick={() => setDays(range)}>
                                {range} NGÀY
                            </button>
                        ))}
                    </div>
                </div>
            </header>

            {!orders ? (
                <p className="dash-empty">Chưa tải được dữ liệu đơn hàng.</p>
            ) : (
                <div className="dash-chart">
                    <div className="dash-chart-axis" aria-hidden="true">
                        <span>{top ? formatShortVnd(top) : ""}</span>
                        <span>{top ? formatShortVnd(top / 2) : ""}</span>
                        <span>0</span>
                    </div>
                    <div className="dash-chart-plot">
                        {series.map((point, index) => (
                            <div
                                key={point.key}
                                className="dash-chart-column"
                                tabIndex={0}
                                aria-label={`${point.label}: ${formatVnd(point.revenue)}, ${point.orders} đơn`}
                            >
                                <div className="dash-chart-track">
                                    {point.revenue > 0 && <div className="dash-chart-bar" style={{ height: `${(point.revenue / top) * 100}%` }} />}
                                </div>
                                <small>{(series.length - 1 - index) % labelEvery === 0 ? point.label : ""}</small>
                                <span className={`dash-chart-tip${index > series.length / 2 ? " left" : ""}`} role="tooltip">
                                    <b>{formatVnd(point.revenue)}</b>
                                    {point.label} · {point.orders} đơn
                                </span>
                            </div>
                        ))}
                    </div>
                </div>
            )}
            <p className="dash-note">Doanh thu tính từ các đơn đã thanh toán, xếp theo ngày đặt đơn (giờ Việt Nam).</p>
        </section>
    );
}
