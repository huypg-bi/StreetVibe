import { useContext } from "react";
import { WishlistContext } from "../store/WishlistContext";

export function useWishlist() {
    const context = useContext(WishlistContext);

    if (!context) {
        throw new Error("useWishlist must be used within WishlistProvider");
    }

    return context;
}
