import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../../auth/hooks/useAuth";
import { addWishlist, getWishlist, removeWishlist } from "../api/productsApi";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import { WishlistContext } from "./WishlistContext";

const NO_IDS = [];

// Danh sách yêu thích dùng chung cho header, thẻ sản phẩm và trang wishlist
export function WishlistProvider({ children }) {
    const { token } = useAuth();
    const navigate = useNavigate();
    const [saved, setSaved] = useState({ token: null, ids: NO_IDS, failed: false });
    const [attempt, setAttempt] = useState(0);
    const pending = useRef(new Set()); // sản phẩm đang gửi, tránh bấm tim liên tục
    // Chỉ dùng dữ liệu của đúng phiên đăng nhập hiện tại
    const current = token && saved.token === token ? saved : null;
    const wishlistIds = current?.ids ?? NO_IDS;
    const status = !current ? "loading" : current.failed ? "error" : "ready";

    useEffect(() => {
        if (!token) return undefined;
        let active = true;
        getWishlist()
            .then((data) => {
                if (active) setSaved({ token, ids: data.result.products.map((item) => item._id), failed: false });
            })
            .catch((error) => {
                console.error("Không thể tải wishlist:", error);
                if (active) setSaved({ token, ids: NO_IDS, failed: true });
            });
        return () => { active = false; };
    }, [token, attempt]);

    const reload = useCallback(() => setAttempt((value) => value + 1), []);

    const toggleWishlist = useCallback(async (id) => {
        if (!token) {
            toast.error("Vui lòng đăng nhập để dùng wishlist");
            navigate("/login");
            return;
        }
        if (pending.current.has(id)) return;
        pending.current.add(id);
        const removing = wishlistIds.includes(id);
        try {
            await (removing ? removeWishlist(id) : addWishlist(id));
            // Danh sách chưa tải xong thì tải lại, tránh ghi đè bằng dữ liệu thiếu
            if (status !== "ready") reload();
            else {
                setSaved((previous) => {
                    if (previous.token !== token) return previous;
                    const others = previous.ids.filter((item) => item !== id);
                    return { ...previous, ids: removing ? others : [...others, id] };
                });
            }
            toast.success(removing ? "Đã xóa khỏi wishlist." : "Đã thêm vào wishlist.");
        } catch (error) {
            console.error("Lỗi khi cập nhật wishlist:", error);
            toast.error(getErrorMessage(error, "Không thể cập nhật wishlist."));
        } finally {
            pending.current.delete(id);
        }
    }, [token, wishlistIds, status, reload, navigate]);

    const value = useMemo(
        () => ({ wishlistIds, status, toggleWishlist, reload }),
        [wishlistIds, status, toggleWishlist, reload]
    );

    return <WishlistContext.Provider value={value}>{children}</WishlistContext.Provider>;
}
