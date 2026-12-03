import { useMemo, useState } from "react";
import PaginatedList from "../../../shared/components/PaginatedList";
import StatusBadge from "../../../shared/components/StatusBadge";
import { formatVnd, formatVnDateTime } from "../../../shared/utils/pricing";
import { FULFILLMENT_STATUS, shortOrderCode } from "../../../shared/utils/orderLabels";
import "../styles/supplierOrders.css";

// COMPLETED chỉ có khi khách bấm "Đã nhận hàng"; supplier chỉ đẩy đơn đến SHIPPED hoặc hủy
const SUPPLIER_STEPS = ["PENDING", "PACKING", "READY_TO_SHIP", "SHIPPED", "CANCELLED"];

const FILTERS = [
    ["ALL", "Tất cả", () => true],
    ["TODO", "Cần xử lý", (o) => ["PENDING", "PACKING", "READY_TO_SHIP"].includes(o.fulfillment_status)],
    ["SHIPPING", "Đang giao", (o) => o.fulfillment_status === "SHIPPED"],
    ["DONE", "Khách đã nhận", (o) => o.fulfillment_status === "COMPLETED"],
    ["CANCELLED", "Đã hủy", (o) => o.fulfillment_status === "CANCELLED"],
];

export default function SupplierOrdersPanel({ suborders, onChangeStatus }) {
    const [filter, setFilter] = useState("TODO");
    const all = useMemo(() => (Array.isArray(suborders) ? suborders : []), [suborders]);
    const counts = useMemo(
        () => Object.fromEntries(FILTERS.map(([key, , test]) => [key, all.filter(test).length])),
        [all],
    );
    const visible = useMemo(() => all.filter(FILTERS.find(([key]) => key === filter)[2]), [all, filter]);

    return (
        <section className="supplier-suborder-panel">
            <div className="supplier-suborder-filters">
                {FILTERS.map(([key, label]) => (
                    <button
                        type="button"
                        key={key}
                        className={filter === key ? "supplier-suborder-chip is-active" : "supplier-suborder-chip"}
                        onClick={() => setFilter(key)}
                    >
                        {label} ({counts[key]})
                    </button>
                ))}
            </div>

            {visible.length === 0 ? (
                <p className="supplier-suborder-empty">Không có đơn nào trong mục này.</p>
            ) : (
                <PaginatedList items={visible} resetKey={filter}>
                    {(rows) => rows.map((order) => {
                        const locked = ["COMPLETED", "CANCELLED"].includes(order.fulfillment_status);
                        return (
                            <article className="supplier-suborder-card" key={order.id}>
                                <header className="supplier-suborder-top">
                                    <div>
                                        <strong className="supplier-suborder-code">{shortOrderCode(order.id)}</strong>
                                        <small>{formatVnDateTime(order.created_at)}</small>
                                    </div>
                                    <StatusBadge map={FULFILLMENT_STATUS} value={order.fulfillment_status} />
                                </header>

                                <ul className="supplier-suborder-items">
                                    {(order.items || []).map((item) => (
                                        <li key={item.id}>
                                            <span className="supplier-suborder-name">{item.product_name || "Sản phẩm"} × {item.quantity}</span>
                                            <small>
                                                {[item.color_name, item.size_name].filter(Boolean).join(" / ") || "—"} // SKU {item.sku || "—"}
                                            </small>
                                        </li>
                                    ))}
                                </ul>

                                <footer className="supplier-suborder-bottom">
                                    <dl className="supplier-suborder-money">
                                        <div><dt>Tiền hàng</dt><dd>{formatVnd(order.subtotal)}</dd></div>
                                        <div><dt>Phí sàn ({order.commission_rate}%)</dt><dd>-{formatVnd(order.commission_amount)}</dd></div>
                                        <div className="is-total"><dt>Bạn nhận</dt><dd>{formatVnd(order.net_payout)}</dd></div>
                                    </dl>
                                    <label className="supplier-suborder-update">
                                        <span>CẬP NHẬT TRẠNG THÁI</span>
                                        {locked ? (
                                            <em>{order.fulfillment_status === "COMPLETED" ? "Khách đã xác nhận nhận hàng" : "Đơn đã hủy"}</em>
                                        ) : (
                                            <select
                                                value={order.fulfillment_status}
                                                onChange={(e) => onChangeStatus(order, e.target.value)}
                                            >
                                                {SUPPLIER_STEPS.map((status) => (
                                                    <option key={status} value={status}>{FULFILLMENT_STATUS[status].label}</option>
                                                ))}
                                            </select>
                                        )}
                                    </label>
                                </footer>
                            </article>
                        );
                    })}
                </PaginatedList>
            )}
        </section>
    );
}
