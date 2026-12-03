import { useMemo, useState } from "react";
import PaginatedList from "../../../shared/components/PaginatedList";
import StatusBadge from "../../../shared/components/StatusBadge";
import { formatVnd, formatVnDateTime } from "../../../shared/utils/pricing";
import { PAYMENT_STATUS, shortOrderCode } from "../../../shared/utils/orderLabels";
import "../styles/adminOrders.css";

const FILTERS = [
    ["ALL", "Tất cả", () => true],
    ["UNPAID", "Chờ thanh toán", (o) => o.payment_status === "UNPAID"],
    ["PAID", "Đã thanh toán", (o) => o.payment_status === "PAID"],
    ["CLOSED", "Hủy / hết hạn", (o) => ["CANCELLED", "EXPIRED"].includes(o.payment_status)],
    ["REFUND", "Hoàn tiền", (o) => ["REFUND_REQUIRED", "REFUNDED"].includes(o.payment_status)],
];

const itemSummary = (items) => {
    const list = items || [];
    if (list.length === 0) return "—";
    const first = `${list[0].product_name} × ${list[0].quantity}`;
    return list.length > 1 ? `${first} (+${list.length - 1} sản phẩm khác)` : first;
};

export default function AdminOrdersPanel({ orders, onRefund }) {
    const [filter, setFilter] = useState("ALL");
    const safeOrders = useMemo(() => (Array.isArray(orders) ? orders : []), [orders]);
    const counts = useMemo(
        () => Object.fromEntries(FILTERS.map(([key, , test]) => [key, safeOrders.filter(test).length])),
        [safeOrders],
    );
    const visible = useMemo(() => {
        const test = FILTERS.find(([key]) => key === filter)[2];
        return safeOrders.filter(test);
    }, [safeOrders, filter]);

    const refundDue = safeOrders.filter((o) => o.payment_status === "REFUND_REQUIRED").length;

    return (
        <section className="admin-orders">
            <h2 className="admin-orders-title">Đơn hàng // {safeOrders.length} đơn</h2>
            {refundDue > 0 && (
                <div className="admin-orders-alert" role="alert">
                    <span>[CẦN HOÀN TIỀN] // {refundDue} đơn đã nhận tiền nhưng không thực hiện được. Hãy chuyển khoản trả khách rồi bấm "ĐÃ HOÀN TIỀN".</span>
                    <button type="button" onClick={() => setFilter("REFUND")}>XEM ĐƠN</button>
                </div>
            )}

            <div className="admin-orders-filters">
                {FILTERS.map(([key, label]) => (
                    <button
                        type="button"
                        key={key}
                        className={filter === key ? "admin-orders-chip is-active" : "admin-orders-chip"}
                        onClick={() => setFilter(key)}
                    >
                        {label} ({counts[key]})
                    </button>
                ))}
            </div>

            <div className="admin-orders-head" aria-hidden="true">
                <span>MÃ ĐƠN // GIỜ ĐẶT</span>
                <span>SẢN PHẨM</span>
                <span>SỐ TIỀN</span>
                <span>TRẠNG THÁI</span>
                <span />
            </div>

            {visible.length === 0 ? (
                <p className="admin-orders-empty">Không có đơn nào trong mục này.</p>
            ) : (
                <PaginatedList items={visible} resetKey={filter}>
                    {(rows) => rows.map((order) => (
                        <article className="admin-orders-row" key={order.id}>
                            <div className="admin-orders-code">
                                <strong>{shortOrderCode(order.id)}</strong>
                                <small>{formatVnDateTime(order.created_at)}</small>
                            </div>
                            <div className="admin-orders-items">
                                <span>{itemSummary(order.items)}</span>
                                {order.voucher_code && <small>VOUCHER {order.voucher_code} // -{formatVnd(order.discount_amount)}</small>}
                            </div>
                            <strong className="admin-orders-amount">{formatVnd(order.payable_amount || order.total_amount)}</strong>
                            <div className="admin-orders-status">
                                <StatusBadge map={PAYMENT_STATUS} value={order.payment_status} />
                                {order.paid_at && <small>Trả lúc {formatVnDateTime(order.paid_at)}</small>}
                            </div>
                            <div className="admin-orders-actions">
                                {["PAID", "REFUND_REQUIRED"].includes(order.payment_status) && (
                                    <button type="button" onClick={() => onRefund(order)}>ĐÃ HOÀN TIỀN</button>
                                )}
                            </div>
                        </article>
                    ))}
                </PaginatedList>
            )}
        </section>
    );
}
