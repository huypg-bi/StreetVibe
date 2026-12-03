import PaginatedList from "../../../shared/components/PaginatedList";
import StatusBadge from "../../../shared/components/StatusBadge";
import { formatVnd, formatVnDateTime } from "../../../shared/utils/pricing";
import { PAYOUT_BATCH_STATUS, PAYOUT_STATUS, shortOrderCode } from "../../../shared/utils/orderLabels";
import "../styles/supplierFinance.css";

const sumNet = (rows, statuses) =>
    rows.filter((row) => statuses.includes(row.payout_status)).reduce((total, row) => total + Number(row.net_payout || 0), 0);

export default function SupplierFinancePanel({ finance }) {
    const suborders = Array.isArray(finance?.suborders) ? finance.suborders : [];
    const payouts = Array.isArray(finance?.payouts) ? finance.payouts : [];

    return (
        <section className="supplier-finance-panel">
            <div className="supplier-finance-cards">
                <article>
                    <span>ĐÃ NHẬN TIỀN</span>
                    <strong>{formatVnd(sumNet(suborders, ["PAID"]))}</strong>
                    <small>Sàn đã chuyển khoản cho bạn</small>
                </article>
                <article>
                    <span>CHỜ SÀN CHUYỂN</span>
                    <strong>{formatVnd(sumNet(suborders, ["ELIGIBLE", "IN_PAYOUT"]))}</strong>
                    <small>Khách đã nhận hàng, đang chờ đối soát</small>
                </article>
                <article>
                    <span>CHƯA ĐỦ ĐIỀU KIỆN</span>
                    <strong>{formatVnd(sumNet(suborders, ["UNPAID"]))}</strong>
                    <small>Chờ giao hàng và khách bấm "Đã nhận hàng"</small>
                </article>
            </div>

            <h2 className="supplier-finance-heading">Chi tiết theo đơn</h2>
            {suborders.length === 0 ? (
                <p className="supplier-finance-empty">Chưa có đơn nào phát sinh doanh thu.</p>
            ) : (
                <>
                    <div className="supplier-finance-head" aria-hidden="true">
                        <span>MÃ ĐƠN</span><span>TIỀN HÀNG</span><span>PHÍ SÀN</span><span>BẠN NHẬN</span><span>CHI TRẢ</span>
                    </div>
                    <PaginatedList items={suborders}>
                        {(rows) => rows.map((order) => (
                            <div className="supplier-finance-row" key={order.id}>
                                <div className="supplier-finance-code">
                                    <strong>{shortOrderCode(order.id)}</strong>
                                    <small>{formatVnDateTime(order.created_at)}</small>
                                </div>
                                <span>{formatVnd(order.subtotal)}</span>
                                <span>-{formatVnd(order.commission_amount)} <small>({order.commission_rate}%)</small></span>
                                <strong>{formatVnd(order.net_payout)}</strong>
                                <StatusBadge map={PAYOUT_STATUS} value={order.payout_status} />
                            </div>
                        ))}
                    </PaginatedList>
                </>
            )}

            <h2 className="supplier-finance-heading">Lịch sử sàn chuyển khoản</h2>
            {payouts.length === 0 ? (
                <p className="supplier-finance-empty">Sàn chưa chuyển khoản đợt nào cho bạn.</p>
            ) : (
                payouts.map((payout) => (
                    <div className="supplier-finance-payout" key={payout.id}>
                        <div className="supplier-finance-code">
                            <strong>{formatVnd(payout.amount)}</strong>
                            <small>
                                {payout.paid_at ? `Chuyển lúc ${formatVnDateTime(payout.paid_at)}` : `Tạo lúc ${formatVnDateTime(payout.created_at)}`}
                                {payout.transaction_note ? ` // ${payout.transaction_note}` : ""}
                            </small>
                        </div>
                        <StatusBadge map={PAYOUT_BATCH_STATUS} value={payout.status} />
                    </div>
                ))
            )}
        </section>
    );
}
