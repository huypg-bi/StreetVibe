import { apiClient } from "./apiClient";

export async function checkout(payload) {
    const res = await apiClient.post("/orders/checkout", payload);
    return res.data?.data || null;
}

export async function getMyOrders() {
    const res = await apiClient.get("/orders/my");
    return res.data?.data?.items || [];
}

export async function getAdminOrders(params = {}) {
    const res = await apiClient.get("/orders/admin", { params });
    return res.data?.data?.items || [];
}

export async function updateAdminOrder(id, payload) {
    const res = await apiClient.put(`/orders/admin/${id}`, payload);
    return res.data?.data || null;
}

// Thanh toán payOS: mã QR do server trả về, frontend tự vẽ trên trang của mình
export async function getPayment(orderId) {
    const res = await apiClient.get(`/payments/order/${orderId}`);
    return res.data?.data || null;
}

export async function cancelOrder(orderId) {
    const res = await apiClient.post(`/orders/${orderId}/cancel`);
    return res.data?.data || null;
}

// Khách xác nhận đã nhận hàng để sàn chi trả cho supplier
export async function confirmReceived(orderId) {
    const res = await apiClient.post(`/orders/${orderId}/confirm-received`);
    return res.data?.data || null;
}
