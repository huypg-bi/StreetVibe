import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "../../auth/hooks/useAuth";
import { getProduct } from "../api/productsApi";
import { useWishlist } from "../hooks/useWishlist";
import AtelierProductCard from "../components/AtelierProductCard";
import "../styles/atelierBrutal.css";
import "../styles/wishlist.css";

// Luôn đọc sản phẩm trực tiếp để giá, giảm giá và tồn kho đúng với hiện tại.
// Server chỉ trả sản phẩm đang bán, nên 404 nghĩa là đã bị ẩn hoặc xóa.
async function loadDetail(id) {
    try {
        return [id, { product: await getProduct(id) }];
    } catch (error) {
        if (error.response?.status === 404) return [id, { gone: true }];
        console.error("Không thể tải sản phẩm yêu thích:", error);
        return [id, { failed: true }];
    }
}

function WishlistItem({ id, detail, onRemove, onRetry }) {
    const product = detail?.product;
    const removeButton = (
        <button type="button" className="btn-brutal-outline" onClick={() => onRemove(id)}>
            BỎ YÊU THÍCH
        </button>
    );

    if (product) {
        return (
            <div className="wishlist-item">
                <AtelierProductCard product={product} />
                <div className="wishlist-actions">
                    <Link to={`/product/${id}`} className="btn-brutal">
                        {product.is_sold_out ? "HẾT HÀNG // XEM" : "CHỌN SIZE"}
                    </Link>
                    {removeButton}
                </div>
            </div>
        );
    }

    return (
        <div className="wishlist-item">
            <article className="wishlist-placeholder">
                {!detail && <strong>[ĐANG TẢI]</strong>}
                {detail?.gone && (
                    <>
                        <strong>[NGỪNG BÁN]</strong>
                        <p>Sản phẩm này không còn được bán.</p>
                    </>
                )}
                {detail?.failed && (
                    <>
                        <strong>[LỖI TẢI]</strong>
                        <p>Chưa tải được sản phẩm này.</p>
                        <button type="button" className="btn-brutal-outline" onClick={() => onRetry(id)}>THỬ LẠI</button>
                    </>
                )}
            </article>
            <div className="wishlist-actions">{removeButton}</div>
        </div>
    );
}

export default function WishlistPage() {
    const { token } = useAuth();
    const { wishlistIds, status, toggleWishlist, reload } = useWishlist();
    const [details, setDetails] = useState({}); // id -> { product } | { gone } | { failed }

    useEffect(() => {
        const missing = wishlistIds.filter((id) => !details[id]);
        if (missing.length === 0) return undefined;
        let active = true;
        Promise.all(missing.map(loadDetail)).then((entries) => {
            if (active) setDetails((current) => ({ ...current, ...Object.fromEntries(entries) }));
        });
        return () => { active = false; };
    }, [wishlistIds, details]);

    const retry = (id) => setDetails((current) => ({ ...current, [id]: undefined }));

    let content;
    if (!token) {
        content = (
            <div className="wishlist-state">
                <p>Vui lòng đăng nhập để xem sản phẩm yêu thích của bạn.</p>
                <Link to="/login" className="btn-brutal">ĐĂNG NHẬP</Link>
            </div>
        );
    } else if (status === "loading") {
        content = <div className="wishlist-state" role="status"><p>Đang tải danh sách...</p></div>;
    } else if (status === "error") {
        content = (
            <div className="wishlist-state">
                <p>Không thể tải danh sách yêu thích.</p>
                <button type="button" className="btn-brutal" onClick={reload}>THỬ LẠI</button>
            </div>
        );
    } else if (wishlistIds.length === 0) {
        content = (
            <div className="wishlist-state">
                <p>Bạn chưa lưu sản phẩm nào. Bấm biểu tượng trái tim ở trang chi tiết sản phẩm để lưu lại.</p>
                <Link to="/best-seller" className="btn-brutal">XEM CATALOG</Link>
            </div>
        );
    } else {
        content = (
            <div className="wishlist-grid">
                {wishlistIds.map((id) => (
                    <WishlistItem key={id} id={id} detail={details[id]} onRemove={toggleWishlist} onRetry={retry} />
                ))}
            </div>
        );
    }

    return (
        <main className="wishlist-page page-frames">
            <div className="wishlist-header">
                <div>
                    <span>[SAVED ITEMS // WISHLIST]</span>
                    <h1>Sản phẩm yêu thích</h1>
                </div>
                {token && status === "ready" && <p>{wishlistIds.length} SẢN PHẨM</p>}
            </div>
            {content}
        </main>
    );
}
