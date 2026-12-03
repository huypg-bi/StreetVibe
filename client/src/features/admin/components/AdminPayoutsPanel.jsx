import PaginatedList from "../../../shared/components/PaginatedList";
import StatusBadge from "../../../shared/components/StatusBadge";
import { formatVnd, formatVnDateTime } from "../../../shared/utils/pricing";
import { PAYOUT_BATCH_STATUS } from "../../../shared/utils/orderLabels";
import "../styles/payoutsPanel.css";

// API có thể trả null cho danh sách rỗng: luôn chuẩn hóa để không bao giờ lỗi trang trắng.
const asArray = (value) => (Array.isArray(value) ? value : []);

export default function AdminPayoutsPanel({ data, onCreate, onMarkPaid }) {
    const suppliers = asArray(data?.suppliers);
    const payouts = asArray(data?.payouts);
    const summary = data?.summary || {};

    return (
        <section className="payouts-panel">
            <h2 className="payouts-title">Chi trả cho supplier</h2>

            <div className="payouts-summary">
                <article>
                    <span>CẦN CHUYỂN CHO SUPPLIER</span>
                    <strong>{formatVnd(summary.awaiting_payout)}</strong>
                    <small>Tiền hàng khách đã nhận, đã trừ phí sàn</small>
                </article>
                <article>
                    <span>PHÍ SÀN ĐƯỢC GIỮ</span>
                    <strong>{formatVnd(summary.commission_to_keep)}</strong>
                    <small>Phần sàn giữ lại từ các đơn trên</small>
                </article>
                <article>
                    <span>ĐỢT CHI CHỜ CHUYỂN KHOẢN</span>
                    <strong>{formatVnd(summary.payouts_in_progress)}</strong>
                    <small>Đã tạo đợt nhưng chưa bấm đã chuyển</small>
                </article>
            </div>

            <ol className="payouts-steps">
                <li>Khách bấm "Đã nhận hàng" → đơn xuất hiện ở mục "Chờ chi trả".</li>
                <li>Bấm "TẠO ĐỢT CHI", chuyển khoản đúng số tiền "CHUYỂN CHO SUPPLIER" vào tài khoản ngân hàng ghi bên dưới.</li>
                <li>Chuyển xong thì bấm "ĐÃ CHUYỂN KHOẢN" ở mục "Lịch sử đợt chi".</li>
            </ol>

            <h3 className="payouts-heading">Chờ chi trả</h3>
            {suppliers.length === 0 ? (
                <p className="payouts-empty">Chưa có đơn nào đủ điều kiện chi trả.</p>
            ) : suppliers.map((row) => (
                <article className="payouts-card" key={row.supplier_id}>
                    <div className="payouts-card-main">
                        <strong>{row.brand_name || row.supplier_id}</strong>
                        <small>{row.eligible_count} đơn đã hoàn tất</small>
                        <small className="payouts-bank">NGÂN HÀNG // {row.bank_account_info || "CHƯA CÓ THÔNG TIN"}</small>
                    </div>
                    <dl className="payouts-figures">
                        <div><dt>Tiền hàng</dt><dd>{formatVnd(row.eligible_subtotal)}</dd></div>
                        <div><dt>Phí sàn giữ lại</dt><dd>-{formatVnd(row.commission_amount)}</dd></div>
                        <div className="is-total"><dt>Chuyển cho supplier</dt><dd>{formatVnd(row.payout_amount)}</dd></div>
                    </dl>
                    <button type="button" className="payouts-action" onClick={() => onCreate(row)}>TẠO ĐỢT CHI</button>
                </article>
            ))}

            <h3 className="payouts-heading">Lịch sử đợt chi</h3>
            {payouts.length === 0 ? (
                <p className="payouts-empty">Chưa có đợt chi nào.</p>
            ) : (
                <PaginatedList items={payouts}>
                    {(rows) => rows.map((payout) => (
                        <article className="payouts-card" key={payout.id}>
                            <div className="payouts-card-main">
                                <strong>{payout.brand_name || payout.supplier_id}</strong>
                                <small>Tạo lúc {formatVnDateTime(payout.created_at)}</small>
                                <small className="payouts-bank">{payout.bank_account_info || "CHƯA CÓ THÔNG TIN NGÂN HÀNG"}</small>
                                {payout.transaction_note && <small>GHI CHÚ // {payout.transaction_note}</small>}
                            </div>
                            <dl className="payouts-figures">
                                <div className="is-total"><dt>Số tiền</dt><dd>{formatVnd(payout.amount)}</dd></div>
                                {payout.paid_at && <div><dt>Chuyển lúc</dt><dd>{formatVnDateTime(payout.paid_at)}</dd></div>}
                            </dl>
                            <div className="payouts-side">
                                <StatusBadge map={PAYOUT_BATCH_STATUS} value={payout.status} />
                                {payout.status !== "PAID" && (
                                    <button type="button" className="payouts-action" onClick={() => onMarkPaid(payout)}>ĐÃ CHUYỂN KHOẢN</button>
                                )}
                            </div>
                        </article>
                    ))}
                </PaginatedList>
            )}
        </section>
    );
}
