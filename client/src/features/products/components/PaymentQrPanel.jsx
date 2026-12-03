import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { QRCodeSVG } from "qrcode.react";
import { cancelOrder, getPayment } from "../../../shared/api/orderApi";
import { formatVnd } from "../../../shared/utils/pricing";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import "../styles/paymentQr.css";

const POLL_MS = 3000;

const pad = (value) => String(value).padStart(2, "0");

// Hiển thị mã VietQR ngay trên trang này (không chuyển sang trang payOS) và theo dõi đến khi có kết quả.
export default function PaymentQrPanel({ orderId, initialPayment, onPaid, onClosed }) {
    const [payment, setPayment] = useState(initialPayment);
    const [now, setNow] = useState(() => Date.now());
    const [cancelling, setCancelling] = useState(false);
    const finishedRef = useRef(false);

    const expiresAt = new Date(payment.expires_at).getTime();
    const remaining = Math.max(0, Math.floor((expiresAt - now) / 1000));
    const paid = payment.status === "PAID";
    // Chỉ coi là hết hạn khi server đã hủy; vài giây sau 00:00 vẫn chờ xác nhận để không bỏ sót khách trả sát giờ
    const closed = payment.status === "CANCELLED";

    useEffect(() => {
        if (paid || closed) return undefined;
        const tick = window.setInterval(() => setNow(Date.now()), 1000);
        return () => window.clearInterval(tick);
    }, [paid, closed]);

    useEffect(() => {
        if (paid || closed) return undefined;
        let active = true;
        const poll = window.setInterval(async () => {
            try {
                const latest = await getPayment(orderId);
                if (active && latest) setPayment(latest);
            } catch (pollError) {
                console.error("Không thể kiểm tra trạng thái thanh toán:", pollError);
            }
        }, POLL_MS);
        return () => {
            active = false;
            window.clearInterval(poll);
        };
    }, [orderId, paid, closed]);

    useEffect(() => {
        if (paid && !finishedRef.current) {
            finishedRef.current = true;
            onPaid?.();
        }
    }, [paid, onPaid]);

    const handleCancel = async () => {
        setCancelling(true);
        try {
            await cancelOrder(orderId);
            toast.success("Đã hủy đơn hàng.");
            onClosed?.();
        } catch (cancelError) {
            console.error("Không thể hủy đơn:", cancelError);
            toast.error(getErrorMessage(cancelError, "Không thể hủy đơn. Vui lòng thử lại."));
        } finally {
            setCancelling(false);
        }
    };

    if (paid) {
        return (
            <section className="payment-qr-panel payment-qr-success">
                <span className="mono-spec payment-qr-tag">[ PAYMENT // CONFIRMED ]</span>
                <h3>ĐÃ NHẬN THANH TOÁN {formatVnd(payment.amount)}</h3>
                <p>Cảm ơn bạn. Đơn hàng đang được thương hiệu chuẩn bị. Khi nhận được hàng, hãy bấm "Đã nhận hàng" trong hồ sơ của bạn.</p>
                <Link to="/profile" className="btn-brutal">[XEM ĐƠN HÀNG]</Link>
            </section>
        );
    }

    if (closed) {
        return (
            <section className="payment-qr-panel payment-qr-expired">
                <span className="mono-spec payment-qr-tag">[ PAYMENT // EXPIRED ]</span>
                <h3>MÃ THANH TOÁN ĐÃ HẾT HẠN</h3>
                <p>Đơn hàng được giữ trong 5 phút. Hàng sẽ được trả về kho, bạn có thể đặt lại.</p>
                <button type="button" className="btn-brutal" onClick={() => onClosed?.()}>[ĐẶT LẠI]</button>
            </section>
        );
    }

    return (
        <section className="payment-qr-panel">
            <span className="mono-spec payment-qr-tag">[ PAYMENT // VIETQR ]</span>
            <div className="payment-qr-timer" aria-live="polite">
                <span>{remaining === 0 ? "ĐANG XÁC NHẬN KẾT QUẢ..." : "GIỮ ĐƠN CÒN"}</span>
                <strong className={remaining <= 60 ? "is-urgent" : ""}>{pad(Math.floor(remaining / 60))}:{pad(remaining % 60)}</strong>
            </div>

            <div className="payment-qr-code">
                <QRCodeSVG value={payment.qr_code} size={224} level="M" marginSize={2} title="Mã QR thanh toán" />
            </div>
            <p className="payment-qr-hint">Mở app ngân hàng, quét mã QR để thanh toán. Trang sẽ tự cập nhật khi tiền về.</p>

            <dl className="payment-qr-details">
                <div><dt>SỐ TIỀN</dt><dd>{formatVnd(payment.amount)}</dd></div>
                <div><dt>NGƯỜI NHẬN</dt><dd>{payment.account_name}</dd></div>
                <div><dt>SỐ TÀI KHOẢN</dt><dd>{payment.account_number}</dd></div>
                <div><dt>NỘI DUNG</dt><dd>{payment.description}</dd></div>
            </dl>
            <p className="payment-qr-hint">Giữ nguyên số tiền và nội dung chuyển khoản để đơn được ghi nhận tự động.</p>

            <button type="button" className="payment-qr-cancel" onClick={handleCancel} disabled={cancelling}>
                {cancelling ? "ĐANG HỦY..." : "[HỦY ĐƠN HÀNG]"}
            </button>
        </section>
    );
}
