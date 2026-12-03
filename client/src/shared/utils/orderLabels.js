// Nhãn tiếng Việt cho trạng thái đơn hàng / thanh toán / chi trả, dùng chung cho Admin và Supplier.
// tone: neutral | wait | ok | bad — chỉ để chọn màu huy hiệu.

export const PAYMENT_STATUS = {
    UNPAID: { label: "Chờ thanh toán", tone: "wait" },
    PAID: { label: "Đã thanh toán", tone: "ok" },
    EXPIRED: { label: "Hết hạn thanh toán", tone: "bad" },
    CANCELLED: { label: "Đã hủy", tone: "bad" },
    REFUND_REQUIRED: { label: "Cần hoàn tiền", tone: "bad" },
    REFUNDED: { label: "Đã hoàn tiền", tone: "neutral" },
};

export const ORDER_STATUS = {
    PENDING: { label: "Chờ thanh toán", tone: "wait" },
    PROCESSING: { label: "Đang xử lý", tone: "ok" },
    COMPLETED: { label: "Hoàn tất", tone: "ok" },
    CANCELLED: { label: "Đã hủy", tone: "bad" },
};

export const FULFILLMENT_STATUS = {
    AWAITING_PAYMENT: { label: "Chờ khách thanh toán", tone: "wait" },
    PENDING: { label: "Chờ xác nhận", tone: "wait" },
    PACKING: { label: "Đang đóng gói", tone: "neutral" },
    READY_TO_SHIP: { label: "Sẵn sàng giao", tone: "neutral" },
    SHIPPED: { label: "Đang giao", tone: "neutral" },
    COMPLETED: { label: "Khách đã nhận", tone: "ok" },
    CANCELLED: { label: "Đã hủy", tone: "bad" },
    EXPIRED: { label: "Hết hạn", tone: "bad" },
};

export const PAYOUT_STATUS = {
    UNPAID: { label: "Chưa đủ điều kiện", tone: "neutral" },
    ELIGIBLE: { label: "Chờ sàn chuyển khoản", tone: "wait" },
    IN_PAYOUT: { label: "Đang đối soát", tone: "wait" },
    PAID: { label: "Đã nhận tiền", tone: "ok" },
    VOID: { label: "Không phát sinh", tone: "bad" },
};

export const PAYOUT_BATCH_STATUS = {
    PENDING: { label: "Chờ chuyển khoản", tone: "wait" },
    PAID: { label: "Đã chuyển khoản", tone: "ok" },
};

// Mã đơn ngắn dễ đọc, ví dụ #8C501C86, thay cho UUID dài.
export const shortOrderCode = (id) => `#${String(id || "").replace(/-/g, "").slice(0, 8).toUpperCase()}`;

// Luôn trả về một mục hợp lệ để giao diện không bao giờ lỗi vì trạng thái lạ.
export const labelOf = (map, key) => map[key] || { label: key || "—", tone: "neutral" };
