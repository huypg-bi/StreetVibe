import { BrowserRouter } from "react-router-dom";
import { AuthProvider } from "../features/auth/store/authStore";
import { WishlistProvider } from "../features/products/store/WishlistProvider";
import ToastContainer from "../shared/components/ToastContainer";
import { CurrencyProvider } from "../shared/store/CurrencyProvider";

export default function AppProviders({ children }) {
    return (
        <BrowserRouter>
            <CurrencyProvider>
                <AuthProvider>
                    <WishlistProvider>{children}</WishlistProvider>
                </AuthProvider>
            </CurrencyProvider>
            <ToastContainer />
        </BrowserRouter>
    );
}
