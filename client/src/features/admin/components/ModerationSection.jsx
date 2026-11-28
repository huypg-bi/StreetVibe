import { useCallback, useEffect, useRef, useState } from "react";
import { Eye, Sparkles } from "lucide-react";
import PaginatedList from "../../../shared/components/PaginatedList";
import {
    cancelModeration,
    deleteModeratedProduct,
    getModerationJob,
    moderateProduct,
    runModeration,
} from "../../../shared/api/marketplaceApi";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import "../styles/moderation.css";

const POLL_MS = 2000;
const BATCH = 10;
const STATUS_LABELS = {
    PENDING: "Chờ duyệt",
    NEEDS_REVIEW: "Cần rà soát",
    APPROVED: "Đã duyệt",
    REJECTED: "Từ chối",
    HIDDEN: "Đã ẩn",
};
const RESULT_LABELS = { approved: "Tự duyệt", review: "Cần rà soát", skipped: "Giữ chờ duyệt" };
const APPROVED_BY = { ai: "AI đã duyệt", admin: "Admin đã duyệt" };
// Nút hiện theo trạng thái; server cũng chặn theo đúng quy tắc này
const ACTIONS = {
    PENDING: ["approve", "reject"],
    NEEDS_REVIEW: ["approve", "reject", "hide"],
    APPROVED: ["hide", "remove"],
    REJECTED: ["remove"],
    HIDDEN: ["restore", "remove"],
};

const statusText = (product) =>
    (product.status === "APPROVED" && APPROVED_BY[product.reviewed_by]) || STATUS_LABELS[product.status] || product.status;

function JobProgress({ job, onStop, onShowReview }) {
    const share = job.total ? (job.done / job.total) * 100 : 0;
    return (
        <div className="moderation-job" role="status">
            <div className="moderation-job-head">
                <strong>{job.running ? `AI ĐANG DUYỆT ${job.done}/${job.total}` : `KẾT QUẢ ĐỢT DUYỆT ${job.done}/${job.total}`}</strong>
                <span>Tự duyệt: {job.approved} · Cần rà soát: {job.review} · Giữ chờ duyệt: {job.skipped}</span>
            </div>
            <div className="moderation-bar"><div style={{ width: `${share}%` }} /></div>
            <p>{job.running ? `${job.current} — ${job.message}` : job.message}</p>
            {job.items.length > 0 && (
                <ul>
                    {job.items.map((item) => (
                        <li key={item.product_id} className={item.severe ? "severe" : ""}>
                            <b>[{RESULT_LABELS[item.result]}]</b> {item.name}
                            {item.notes.length > 0 && <span> — {item.notes.join("; ")}</span>}
                        </li>
                    ))}
                </ul>
            )}
            <div className="moderation-job-actions">
                {job.running && <button type="button" onClick={onStop}>DỪNG</button>}
                {!job.running && job.review > 0 && <button type="button" onClick={onShowReview}>XEM MỤC CẦN RÀ SOÁT</button>}
            </div>
        </div>
    );
}

// Kiểm duyệt sản phẩm: AI chỉ chạy khi Admin bấm nút, bài AI không chắc nằm ở mục "Cần rà soát".
export default function ModerationSection({ products, onChanged, onView }) {
    const [status, setStatus] = useState("PENDING");
    const [job, setJob] = useState(null);
    const [starting, setStarting] = useState(false);
    const wasRunning = useRef(false);
    const countOf = (value) => products.filter((product) => product.status === value).length;
    const visible = status === "ALL" ? products : products.filter((product) => product.status === status);
    const running = Boolean(job?.running);

    const refreshJob = useCallback(async () => {
        try {
            const data = await getModerationJob();
            setJob(data?.job || null);
        } catch (error) {
            console.error("Không thể đọc tiến độ duyệt:", error);
        }
    }, []);

    // Mở lại trang khi đợt duyệt còn chạy thì vẫn thấy tiến độ
    useEffect(() => {
        const timer = setTimeout(refreshJob, 0);
        return () => clearTimeout(timer);
    }, [refreshJob]);

    useEffect(() => {
        if (!running) return undefined;
        const timer = setInterval(refreshJob, POLL_MS);
        return () => clearInterval(timer);
    }, [running, refreshJob]);

    // Đợt duyệt vừa xong thì tải lại danh sách sản phẩm
    useEffect(() => {
        if (wasRunning.current && !running) onChanged();
        wasRunning.current = running;
    }, [running, onChanged]);

    const start = async () => {
        setStarting(true);
        try {
            const data = await runModeration();
            setJob(data?.job || null);
        } catch (error) {
            console.error("Không thể bắt đầu AI duyệt:", error);
            toast.error(getErrorMessage(error, "Không thể bắt đầu AI duyệt."));
            await refreshJob();
        } finally {
            setStarting(false);
        }
    };

    const stop = async () => {
        try {
            await cancelModeration();
            await refreshJob();
        } catch (error) {
            console.error("Không thể dừng:", error);
            toast.error("Không thể dừng đợt duyệt.");
        }
    };

    const decide = async (product, nextStatus, reason = "") => {
        try {
            await moderateProduct(product.id, nextStatus, reason);
            toast.success(`Đã chuyển sang "${STATUS_LABELS[nextStatus]}".`);
        } catch (error) {
            console.error(error);
            toast.error(getErrorMessage(error, "Thao tác không thành công."));
        }
        await onChanged();
    };

    // Supplier dựa vào lý do để sửa rồi gửi lại, nên bắt buộc nhập
    const reject = (product) => {
        const reason = window.prompt("Lý do từ chối (Supplier sẽ thấy để sửa):", (product.review_notes || []).join("; "));
        if (reason === null) return;
        if (!reason.trim()) {
            toast.error("Vui lòng nhập lý do từ chối.");
            return;
        }
        decide(product, "REJECTED", reason.trim());
    };

    const remove = async (product) => {
        if (!window.confirm(`Xóa sản phẩm "${product.name}"? Supplier cũng sẽ không còn thấy sản phẩm này.`)) return;
        try {
            await deleteModeratedProduct(product.id);
            toast.success("Đã xóa sản phẩm.");
        } catch (error) {
            console.error(error);
            toast.error(getErrorMessage(error, "Không thể xóa sản phẩm."));
        }
        await onChanged();
    };

    const buttons = {
        approve: { label: "DUYỆT", style: "approve", run: (product) => decide(product, "APPROVED") },
        restore: { label: "HIỆN LẠI", style: "approve", run: (product) => decide(product, "APPROVED") },
        reject: { label: "TỪ CHỐI", style: "reject", run: reject },
        hide: { label: "ẨN", style: "hide", run: (product) => decide(product, "HIDDEN") },
        remove: { label: "XÓA", style: "reject", run: remove },
    };

    const pending = countOf("PENDING");

    return (
        <section className="marketplace-admin-section marketplace-supplier-section">
            <div className="marketplace-admin-section-header">
                <h2>Kiểm duyệt sản phẩm</h2>
                <div className="moderation-toolbar">
                    <button type="button" className="moderation-run" disabled={running || starting || pending === 0} onClick={start}>
                        <Sparkles size={14} />
                        {running ? "ĐANG DUYỆT..." : `AI DUYỆT (${Math.min(pending, BATCH)}/${pending} CHỜ)`}
                    </button>
                    <select value={status} onChange={(event) => setStatus(event.target.value)} aria-label="Lọc trạng thái sản phẩm">
                        {Object.entries(STATUS_LABELS).map(([value, label]) => (
                            <option key={value} value={value}>{label} ({countOf(value)})</option>
                        ))}
                        <option value="ALL">Tất cả ({products.length})</option>
                    </select>
                </div>
            </div>

            {job && <JobProgress job={job} onStop={stop} onShowReview={() => setStatus("NEEDS_REVIEW")} />}

            <PaginatedList items={visible} resetKey={status}>
                {(rows) => (
                    <div className="marketplace-product-table-wrap">
                        <table className="marketplace-product-table">
                            <thead>
                                <tr>
                                    <th scope="col">Sản phẩm</th>
                                    <th scope="col">Trạng thái</th>
                                    <th scope="col">Chi tiết</th>
                                    <th scope="col">Hành động</th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((product) => (
                                    <tr key={product.id}>
                                        <td>
                                            <strong>{product.name}</strong>
                                            <span className="admin-sku-code">{product.sku}</span>
                                            {product.supplier?.brand_name && (
                                                <div className="moderation-supplier">Supplier: {product.supplier.brand_name}</div>
                                            )}
                                            {product.review_notes?.length > 0 && (
                                                <ul className={`moderation-notes${product.review_severe ? " severe" : ""}`}>
                                                    {product.review_notes.map((note) => <li key={note}>{note}</li>)}
                                                </ul>
                                            )}
                                        </td>
                                        <td>
                                            <span className={`moderation-status ${String(product.status).toLowerCase()}`}>
                                                {statusText(product)}
                                            </span>
                                        </td>
                                        <td>
                                            <button
                                                type="button"
                                                className="marketplace-product-eye-btn"
                                                title="Xem chi tiết sản phẩm"
                                                aria-label={`Xem chi tiết ${product.name}`}
                                                onClick={() => onView(product)}
                                            >
                                                <Eye size={16} />
                                            </button>
                                        </td>
                                        <td>
                                            <div className="marketplace-product-actions">
                                                {(ACTIONS[product.status] || []).map((key) => (
                                                    <button
                                                        key={key}
                                                        type="button"
                                                        className={`marketplace-product-action-btn ${buttons[key].style}`}
                                                        onClick={() => buttons[key].run(product)}
                                                    >
                                                        {buttons[key].label}
                                                    </button>
                                                ))}
                                            </div>
                                        </td>
                                    </tr>
                                ))}
                                {visible.length === 0 && (
                                    <tr><td className="marketplace-product-empty" colSpan={4}>Không có sản phẩm ở trạng thái này.</td></tr>
                                )}
                            </tbody>
                        </table>
                    </div>
                )}
            </PaginatedList>
        </section>
    );
}
