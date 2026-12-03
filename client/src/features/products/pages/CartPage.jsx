import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, RefreshCw, Trash2 } from "lucide-react";
import { useAuth } from "../../auth/hooks/useAuth";
import { getCart, removeCartItem, updateCartQuantity } from "../api/productsApi";
import { checkout, getMyOrders, getPayment } from "../../../shared/api/orderApi";
import { quoteVoucher } from "../../../shared/api/marketplaceApi";
import PaymentQrPanel from "../components/PaymentQrPanel";
import "../styles/atelierBrutal.css";
import "../styles/paymentQr.css";
import DiscountTag from "../../../shared/components/DiscountTag";
import ProductPrice from "../../../shared/components/ProductPrice";
import SoldOutOverlay from "../../../shared/components/SoldOutOverlay";
import { formatVnd, getEffectivePrice } from "../../../shared/utils/pricing";
import { useCurrency } from "../../../shared/hooks/useCurrency";
import { getErrorMessage, toast } from "../../../shared/utils/toast";

export default function CartPage() {
    const { user, token } = useAuth();
    const { currency, formatMoney } = useCurrency();
    const [cartItems, setCartItems] = useState([]);
    const [loading, setLoading] = useState(true);
    const [pendingItemIds, setPendingItemIds] = useState([]);
    const [recipient, setRecipient] = useState({});
    const [voucherInput, setVoucherInput] = useState("");
    const [quote, setQuote] = useState(null);
    const [quoting, setQuoting] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    // Đơn đang chờ thanh toán: có mã QR hiển thị ngay trên trang
    const [activeOrder, setActiveOrder] = useState(null);

    const loadCart = useCallback(async () => {
        if (!token) {
            setCartItems([]);
            setLoading(false);
            return;
        }
        try {
            const response = await getCart({ refreshPrices: true });
            setCartItems(response.result.items);
        } catch (loadError) {
            console.error("Lỗi khi tải giỏ hàng:", loadError);
            toast.error("Không thể tải giỏ hàng. Vui lòng thử lại.");
        } finally {
            setLoading(false);
        }
    }, [token]);

    useEffect(() => {
        const timeout = setTimeout(loadCart, 0);
        return () => clearTimeout(timeout);
    }, [loadCart]);

    // Quay lại trang khi đang có đơn chờ thanh toán thì hiện lại đúng mã QR đó
    useEffect(() => {
        if (!token) return undefined;
        let active = true;
        (async () => {
            try {
                const orders = await getMyOrders();
                const open = orders.find((order) => order.payment_status === "UNPAID"
                    && order.payment_expires_at && new Date(order.payment_expires_at) > new Date());
                if (!open) return;
                const payment = await getPayment(open.id);
                if (active && payment) setActiveOrder({ orderId: open.id, payment });
            } catch (resumeError) {
                console.error("Không thể tải đơn đang chờ thanh toán:", resumeError);
            }
        })();
        return () => { active = false; };
    }, [token]);

    const refreshCart = () => {
        setLoading(true);
        loadCart();
    };

    const updateItems = async (item, quantity) => {
        if (pendingItemIds.includes(item.id)) return;

        setPendingItemIds((ids) => [...ids, item.id]);
        try {
            if (quantity === 0) await removeCartItem(item.id);
            else await updateCartQuantity(item.id, quantity);
            // Tải lại giỏ để giữ đúng giá đang áp dụng
            await loadCart();
            if (quantity === 0) toast.success("Đã xóa sản phẩm khỏi giỏ hàng.");
        } catch (updateError) {
            console.error("Lỗi khi cập nhật giỏ hàng:", updateError);
            toast.error(getErrorMessage(updateError, "Không thể cập nhật giỏ hàng. Vui lòng thử lại."));
        } finally {
            setPendingItemIds((ids) => ids.filter((id) => id !== item.id));
        }
    };

    // Chỉ tính những sản phẩm đã chọn màu, size và còn hàng
    const subtotal = cartItems.filter((item) => item.variant_id && item.available !== 0).reduce(
        (total, item) => total + getEffectivePrice(item.product) * item.quantity,
        0
    );

    // Chỉ gửi lựa chọn của khách; giá, voucher và số tiền cuối cùng do server tính
    const checkoutItems = useMemo(
        () => cartItems
            .filter((item) => item.variant_id && item.available !== 0)
            .map((item) => ({ variant_id: item.variant_id, quantity: item.quantity })),
        [cartItems]
    );
    const itemsKey = JSON.stringify(checkoutItems);
    const activeQuote = quote && quote.key === itemsKey ? quote : null;
    const discount = activeQuote ? activeQuote.discountAmount : 0;
    const total = Math.max(0, subtotal - discount);

    const applyVoucher = async () => {
        const code = voucherInput.trim();
        if (!code) return;
        if (checkoutItems.length === 0) {
            toast.error("Giỏ hàng chưa có sản phẩm hợp lệ để áp voucher.");
            return;
        }
        setQuoting(true);
        try {
            const result = await quoteVoucher(code, checkoutItems);
            setQuote({
                key: itemsKey,
                code: result.voucher_code,
                discountAmount: Number(result.discount_amount) || 0,
                capped: Boolean(result.discount_capped),
            });
            toast.success("Đã áp dụng voucher.");
        } catch (quoteError) {
            setQuote(null);
            toast.error(getErrorMessage(quoteError, "Voucher không hợp lệ."));
        } finally {
            setQuoting(false);
        }
    };

    const handleCheckoutSubmit = async (event) => {
        event.preventDefault();
        if (submitting || checkoutItems.length === 0) return;
        const name = (recipient.name !== undefined ? recipient.name : user?.name || "").trim();
        const phone = (recipient.phone || "").trim();
        const address = (recipient.address || "").trim();
        if (!phone || !address) {
            toast.error("Vui lòng nhập số điện thoại và địa chỉ nhận hàng.");
            return;
        }
        setSubmitting(true);
        try {
            const data = await checkout({
                shipping_address: [name, phone, address].filter(Boolean).join(" / "),
                voucher_code: voucherInput.trim(),
                items: checkoutItems,
            });
            setActiveOrder({ orderId: data.order.id, payment: data.payment });
        } catch (checkoutError) {
            const apiError = checkoutError?.response?.data?.error;
            if (apiError?.code === "PENDING_ORDER_EXISTS" && apiError.details?.order_id) {
                try {
                    const payment = await getPayment(apiError.details.order_id);
                    if (payment) setActiveOrder({ orderId: apiError.details.order_id, payment });
                } catch (resumeError) {
                    console.error("Không thể mở lại đơn đang chờ:", resumeError);
                }
                toast.error(apiError.message);
            } else {
                console.error("Lỗi khi đặt hàng:", checkoutError);
                toast.error(getErrorMessage(checkoutError, "Không thể đặt hàng. Vui lòng thử lại."));
            }
        } finally {
            setSubmitting(false);
        }
    };

    // Server đã xóa các sản phẩm vừa mua khỏi giỏ khi ghi nhận thanh toán
    const handlePaid = useCallback(() => {
        setQuote(null);
        setVoucherInput("");
        window.setTimeout(loadCart, 1500);
    }, [loadCart]);

    const handlePaymentClosed = useCallback(() => {
        setActiveOrder(null);
        setQuote(null);
        loadCart();
    }, [loadCart]);

    return (
        <main className="atelier-cart-page page-frames">
            <div className="catalog-header-bar">
                <div>
                    <span className="mono-spec" style={{ color: "#d32f2f" }}>[ CART // ACCOUNT SYNC ]</span>
                    <h1>GIỎ HÀNG &amp; THANH TOÁN</h1>
                </div>
            </div>

            <div className="atelier-checkout-grid">
                <div className="reservation-tray-col">
                    <div className="cart-list-heading">
                        <span className="mono-spec">SẢN PHẨM TRONG GIỎ [{cartItems.length}]</span>
                        <button
                            type="button"
                            className="cart-refresh-button"
                            onClick={refreshCart}
                            disabled={loading}
                            aria-label="Tải lại giỏ hàng"
                        >
                            <RefreshCw size={15} className={loading ? "cart-spin" : ""} />
                        </button>
                    </div>

                    {!token ? (
                        <div className="cart-empty-state">
                            <p>Đăng nhập để xem giỏ hàng được lưu cho tài khoản của bạn.</p>
                            <Link to="/login" className="btn-brutal">[ĐĂNG NHẬP]</Link>
                        </div>
                    ) : loading && cartItems.length === 0 ? (
                        <div className="cart-empty-state">Đang tải giỏ hàng...</div>
                    ) : cartItems.length === 0 ? (
                        <div className="cart-empty-state">
                            <p>Giỏ hàng của bạn đang trống.</p>
                            <Link to="/best-seller" className="btn-brutal">[TIẾP TỤC MUA SẮM]</Link>
                        </div>
                    ) : (
                        cartItems.map((item) => {
                            const product = item.product || {};
                            const busy = pendingItemIds.includes(item.id);
                            const soldOut = item.available === 0;
                            const stockWarning = !item.variant_id
                                ? "Chưa chọn màu và size. Hãy xóa và thêm lại."
                                : soldOut
                                    ? "Đã hết hàng, không tính vào tổng tiền."
                                    : item.available !== null && item.quantity > item.available
                                        ? `Chỉ còn ${item.available} sản phẩm, hãy giảm số lượng.`
                                        : "";
                            return (
                                <div className={`cart-item-row${busy ? " is-updating" : ""}`} key={item.id}>
                                    <Link
                                        to={`/product/${product._id}`}
                                        className="cart-item-thumb"
                                        aria-label={`Xem ${product.name || "sản phẩm"}`}
                                    >
                                        {product.image
                                            ? <img src={product.image} alt={product.name || "Sản phẩm"} />
                                            : <span className="cart-image-placeholder">NO IMAGE</span>}
                                        {soldOut && <SoldOutOverlay compact />}
                                    </Link>
                                    <div className="cart-item-desc">
                                        <h4>{product.name || "Sản phẩm không có tên"}</h4>
                                        <strong>
                                            <ProductPrice product={product} />
                                        </strong>
                                        <DiscountTag product={product} />
                                        {item.variant_id && (
                                            <p className="cart-item-variant">MÀU: {item.color_name} // SIZE: {item.size_name}</p>
                                        )}
                                        {stockWarning && <p className="cart-item-warning">{stockWarning}</p>}
                                    </div>
                                    <div className="cart-item-controls">
                                        <div className="qty-stepper-box">
                                            <button
                                                type="button"
                                                onClick={() => updateItems(item, Math.max(1, item.quantity - 1))}
                                                disabled={busy || item.quantity <= 1}
                                                aria-label="Giảm số lượng"
                                            >-</button>
                                            <span>{item.quantity}</span>
                                            <button
                                                type="button"
                                                onClick={() => updateItems(item, item.quantity + 1)}
                                                disabled={busy || !item.variant_id || (item.available !== null && item.quantity >= item.available)}
                                                aria-label="Tăng số lượng"
                                            >+</button>
                                        </div>
                                        <button
                                            type="button"
                                            onClick={() => updateItems(item, 0)}
                                            disabled={busy}
                                            className="cart-remove-button"
                                            title="Xóa sản phẩm"
                                            aria-label={`Xóa ${product.name || "sản phẩm"} khỏi giỏ`}
                                        >
                                            <Trash2 size={16} />
                                        </button>
                                    </div>
                                </div>
                            );
                        })
                    )}

                    <div className="cart-total-summary">
                        <div><span>TẠM TÍNH</span><span>{formatMoney(subtotal)}</span></div>
                        <div><span>PHÍ VẬN CHUYỂN</span><span>{formatMoney(0)}</span></div>
                        {discount > 0 && (
                            <div className="payment-voucher-discount">
                                <span>VOUCHER {activeQuote.code}</span><span>-{formatMoney(discount)}</span>
                            </div>
                        )}
                        <div className="cart-grand-total"><span>TỔNG CỘNG</span><span>{formatMoney(total)}</span></div>
                        {currency === "USD" && <p>Giá USD chỉ để tham khảo. Thanh toán bằng VND: <b>{formatVnd(total)}</b>.</p>}
                        {activeQuote?.capped && <p>Mức giảm đã được giới hạn tối đa cho đơn hàng này.</p>}
                        {token && !activeOrder && cartItems.length > 0 && (
                            <div className="payment-voucher-box">
                                <div className="payment-voucher-row">
                                    <input
                                        type="text"
                                        placeholder="MÃ VOUCHER"
                                        value={voucherInput}
                                        maxLength={50}
                                        onChange={(event) => setVoucherInput(event.target.value)}
                                        aria-label="Mã voucher"
                                    />
                                    <button type="button" onClick={applyVoucher} disabled={quoting || !voucherInput.trim()}>
                                        {quoting ? "..." : "ÁP DỤNG"}
                                    </button>
                                </div>
                            </div>
                        )}
                        <p>Thanh toán bằng mã QR VietQR ngay trên trang này. Đơn hàng được giữ trong 5 phút.</p>
                    </div>
                </div>

                {activeOrder ? (
                    <div className="checkout-payment-col">
                        <PaymentQrPanel
                            key={activeOrder.orderId}
                            orderId={activeOrder.orderId}
                            initialPayment={activeOrder.payment}
                            onPaid={handlePaid}
                            onClosed={handlePaymentClosed}
                        />
                    </div>
                ) : (
                <form className="checkout-payment-col" onSubmit={handleCheckoutSubmit}>
                    <section className="cart-recipient-section">
                        <div className="mono-spec cart-section-heading">[01 // THÔNG TIN TÀI KHOẢN]</div>
                        <div className="cart-recipient-fields">
                            <input
                                type="text"
                                placeholder="HỌ VÀ TÊN"
                                value={recipient.name !== undefined ? recipient.name : user?.name || ""}
                                onChange={(event) => setRecipient((value) => ({ ...value, name: event.target.value }))}
                            />
                            <input
                                type="email"
                                placeholder="EMAIL"
                                value={recipient.email !== undefined ? recipient.email : user?.email || ""}
                                onChange={(event) => setRecipient((value) => ({ ...value, email: event.target.value }))}
                            />
                            <input
                                type="tel"
                                placeholder="SỐ ĐIỆN THOẠI"
                                value={recipient.phone || ""}
                                onChange={(event) => setRecipient((value) => ({ ...value, phone: event.target.value }))}
                            />
                            <input
                                type="text"
                                placeholder="ĐỊA CHỈ NHẬN HÀNG"
                                value={recipient.address || ""}
                                onChange={(event) => setRecipient((value) => ({ ...value, address: event.target.value }))}
                            />
                        </div>
                        {!user && <p className="cart-account-note">Đăng nhập để hiển thị thông tin tài khoản của bạn.</p>}
                    </section>

                    <section className="cart-recipient-section">
                        <div className="mono-spec cart-section-heading">[02 // THANH TOÁN]</div>
                        <p className="cart-account-note">
                            Thanh toán qua mã QR VietQR (payOS). Mã hiển thị ngay trên trang này sau khi bạn đặt hàng.
                        </p>
                        <button
                            type="submit"
                            className="btn-brutal cart-checkout-button"
                            disabled={submitting || !token || checkoutItems.length === 0}
                        >
                            {submitting ? "[ĐANG TẠO MÃ QR...]" : <>[ĐẶT HÀNG &amp; THANH TOÁN QR &bull; {formatMoney(total)}] <ArrowRight size={18} /></>}
                        </button>
                    </section>
                </form>
                )}
            </div>
        </main>
    );
}
