import { Heart } from "lucide-react";
import { useWishlist } from "../hooks/useWishlist";
import "../styles/wishlist.css";

// Nút tim ở trang chi tiết sản phẩm
export default function WishlistButton({ productId, productName }) {
    const { wishlistIds, toggleWishlist } = useWishlist();
    const saved = wishlistIds.includes(productId);
    const label = saved ? "Bỏ yêu thích" : "Thêm vào yêu thích";

    return (
        <button
            type="button"
            className={`wishlist-heart${saved ? " active" : ""}`}
            aria-pressed={saved}
            aria-label={`${label} ${productName}`}
            title={label}
            onClick={() => toggleWishlist(productId)}
        >
            <Heart size={20} fill={saved ? "currentColor" : "none"} />
        </button>
    );
}
