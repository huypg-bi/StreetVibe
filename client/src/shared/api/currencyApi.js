import { apiClient } from "./apiClient";

// { usd_rate: số VND cho 1 USD, updated_at }
export async function getCurrency() {
    const res = await apiClient.get("/marketplace/currency");
    return res.data?.data || null;
}

export async function updateCurrency(usdRate) {
    const res = await apiClient.put("/marketplace/admin/currency", { usd_rate: usdRate });
    return res.data?.data || null;
}
