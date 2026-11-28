import { useContext } from "react";
import { CurrencyContext } from "../store/CurrencyContext";

export function useCurrency() {
    const context = useContext(CurrencyContext);

    if (!context) {
        throw new Error("useCurrency must be used within CurrencyProvider");
    }

    return context;
}
