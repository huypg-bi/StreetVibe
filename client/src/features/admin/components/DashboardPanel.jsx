import { useCallback, useEffect, useState } from "react";
import { Activity, ArrowRight, Clock, Package, RefreshCw, TrendingUp } from "lucide-react";
import { getUsers } from "../api/adminApi";
import { getAdminDashboard, getAdminInventory } from "../../../shared/api/marketplaceApi";
import { getAdminOrders } from "../../../shared/api/orderApi";
import { formatVnd, formatVnDateTime, getEffectivePrice } from "../../../shared/utils/pricing";
import { toast } from "../../../shared/utils/toast";
import { availableStock, lowestStock, paidOrders, stockState, sumAmount } from "../utils/dashboardData";
import RevenueChart from "./RevenueChart";
import "../styles/dashboard.css";

const ROWS = 8;
const PAYMENT_LABELS = { UNPAID: "Chưa thanh toán", PAID: "Đã thanh toán", REFUNDED: "Đã hoàn tiền" };
const ORDER_LABELS = { PENDING: "Chờ xử lý" };
const MODERATION_LABELS = { PENDING: "Chờ duyệt", NEEDS_REVIEW: "Cần rà soát", REJECTED: "Bị từ chối", HIDDEN: "Đang ẩn" };

const SOURCES = {
    stats: getAdminDashboard,
    orders: getAdminOrders,
    inventory: getAdminInventory,
    users: async () => (await getUsers({ limit: 1000 }))?.users || [],
};

// Nguồn nào lỗi thì để null: hiện "—" chứ không hiện số 0 gây hiểu nhầm
async function loadDashboard() {
    const entries = Object.entries(SOURCES);
    const results = await Promise.allSettled(entries.map(([, load]) => load()));
    results.filter((result) => result.status === "rejected").forEach((result) => console.error("Lỗi khi tải tổng quan:", result.reason));
    return {
        data: Object.fromEntries(entries.map(([key], index) => [key, results[index].status === "fulfilled" ? results[index].value : null])),
        failed: results.some((result) => result.status === "rejected"),
    };
}

function Kpi({ label, icon: Icon, value, note }) {
    return (
        <article className="dash-kpi">
            <div>
                <span>{label}</span>
                <Icon size={16} />
            </div>
            <strong>{value}</strong>
            <small>{note}</small>
        </article>
    );
}

export default function DashboardPanel({ onOpenInventory }) {
    const [data, setData] = useState({ stats: null, orders: null, inventory: null, users: null });
    const [loading, setLoading] = useState(true);

    const apply = useCallback((result) => {
        setData(result.data);
        setLoading(false);
        if (result.failed) toast.error("Một số số liệu chưa tải được. Hãy thử tải lại.");
    }, []);

    useEffect(() => {
        let active = true;
        loadDashboard().then((result) => { if (active) apply(result); });
        return () => { active = false; };
    }, [apply]);

    const refresh = () => {
        setLoading(true);
        loadDashboard().then(apply);
    };

    const { stats, orders, users } = data;
    const products = data.inventory?.items || null;
    const paid = orders ? paidOrders(orders) : [];
    const waiting = orders ? orders.filter((order) => order.status === "PENDING").length : 0;
    const supplierRequests = users ? users.filter((user) => user.supplier_requested && user.role !== "supplier").length : 0;
    const customers = new Map((users || []).map((user) => [user.id, user.name || user.email]));
    const missing = loading ? "..." : "—";

    return (
        <div className="dash">
            <header className="dash-header">
                <h1>Tổng quan vận hành</h1>
                <button type="button" onClick={refresh} disabled={loading} title="Tải lại số liệu" aria-label="Tải lại số liệu">
                    <RefreshCw size={15} className={loading ? "spin" : ""} />
                </button>
            </header>

            <div className="dash-kpis">
                <Kpi
                    label="Tổng doanh thu" icon={TrendingUp}
                    value={orders ? formatVnd(sumAmount(paid)) : missing}
                    note={orders ? `${paid.length} đơn đã thanh toán` : "Đơn đã thanh toán"}
                />
                <Kpi
                    label="Sản phẩm chờ kiểm duyệt" icon={Activity}
                    value={stats ? stats.pending_products + stats.review_products : missing}
                    note={stats ? `${stats.pending_products} chờ duyệt · ${stats.review_products} cần rà soát` : "Chờ duyệt và cần rà soát"}
                />
                <Kpi
                    label="Đơn hàng chờ xử lý" icon={Clock}
                    value={orders ? waiting : missing}
                    note={orders ? `Trên tổng ${orders.length} đơn hàng` : "Đơn hàng"}
                />
                <Kpi
                    label="Nhà cung cấp chờ duyệt" icon={Package}
                    value={users && stats ? supplierRequests + stats.pending_suppliers : missing}
                    note={users && stats ? `${supplierRequests} yêu cầu mới · ${stats.pending_suppliers} hồ sơ chờ` : "Yêu cầu và hồ sơ"}
                />
            </div>

            <RevenueChart orders={orders} />

            <section className="dash-card">
                <header className="dash-card-head">
                    <div>
                        <span className="dash-eyebrow">[INVENTORY // TỒN THẤP TRƯỚC]</span>
                        <h3>Bảng điều hành kho chi tiết</h3>
                        {data.inventory && (
                            <p>
                                {data.inventory.summary.total_products} sản phẩm ·{" "}
                                {products.reduce((sum, product) => sum + availableStock(product), 0).toLocaleString("vi-VN")} đơn vị trong kho
                            </p>
                        )}
                    </div>
                    <button type="button" className="dash-link" onClick={onOpenInventory}>
                        [XEM TOÀN BỘ KHO] <ArrowRight size={18} />
                    </button>
                </header>
                {!products ? (
                    <p className="dash-empty">{loading ? "Đang tải kho hàng..." : "Chưa tải được dữ liệu kho."}</p>
                ) : products.length === 0 ? (
                    <p className="dash-empty">Chưa có sản phẩm nào.</p>
                ) : (
                    <div className="dash-table-wrap">
                        <table className="dash-table dash-inventory">
                            <colgroup><col /><col /><col /><col /><col /><col /></colgroup>
                            <thead>
                                <tr><th>Mã SKU</th><th>Tên sản phẩm</th><th>Nhà cung cấp</th><th className="center">Tồn kho</th><th className="center">Giá bán</th><th className="center">Trạng thái</th></tr>
                            </thead>
                            <tbody>
                                {lowestStock(products, ROWS).map((product) => {
                                    const state = stockState(product);
                                    return (
                                        <tr key={product.id}>
                                            <td><b>{product.sku || "—"}</b></td>
                                            <td title={product.name}>
                                                <div className="dash-name">
                                                    <span>{product.name}</span>
                                                    {MODERATION_LABELS[product.status] && <small>{MODERATION_LABELS[product.status]}</small>}
                                                </div>
                                            </td>
                                            <td>{product.supplier?.brand_name || "—"}</td>
                                            <td className="center"><b>{availableStock(product)}</b></td>
                                            <td className="center">{formatVnd(getEffectivePrice(product))}</td>
                                            <td className="center"><span className={`dash-tag ${state.tone}`}>{state.label}</span></td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </section>

            <section className="dash-card">
                <header className="dash-card-head">
                    <div>
                        <span className="dash-eyebrow">[ORDERS // MỚI NHẤT]</span>
                        <h3>Luồng đơn hàng mới nhất</h3>
                    </div>
                </header>
                {!orders ? (
                    <p className="dash-empty">{loading ? "Đang tải đơn hàng..." : "Chưa tải được dữ liệu đơn hàng."}</p>
                ) : orders.length === 0 ? (
                    <p className="dash-empty">Chưa có đơn hàng nào.</p>
                ) : (
                    <div className="dash-table-wrap">
                        <table className="dash-table dash-orders">
                            <colgroup><col /><col /><col /><col /><col /><col /><col /></colgroup>
                            <thead>
                                <tr><th>Mã đơn</th><th>Thời gian</th><th>Khách hàng</th><th>Sản phẩm</th><th className="center">Giá trị</th><th className="center">Thanh toán</th><th className="center">Xử lý</th></tr>
                            </thead>
                            <tbody>
                                {orders.slice(0, ROWS).map((order) => (
                                    <tr key={order.id}>
                                        <td><b>#{order.id.slice(0, 8).toUpperCase()}</b></td>
                                        <td>{formatVnDateTime(order.created_at)}</td>
                                        <td>{customers.get(order.user_id) || "Không rõ"}</td>
                                        <td>
                                            {order.items?.[0]?.product_name || "—"}
                                            {order.items?.length > 1 && ` (+${order.items.length - 1} món)`}
                                        </td>
                                        <td className="center">{formatVnd(order.total_amount)}</td>
                                        <td className="center">
                                            <span className={`dash-tag ${order.payment_status === "PAID" ? "paid" : "outline"}`}>
                                                {PAYMENT_LABELS[order.payment_status] || order.payment_status}
                                            </span>
                                        </td>
                                        <td className="center">{ORDER_LABELS[order.status] || order.status}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </section>
        </div>
    );
}
