import { DataTable, StatTile } from "./AiWidgets";
import { formatNumber, formatRate, formatTime } from "../../utils/aiFormat";

export default function AiQualityTab({ data, onOpenTrace }) {
    const quality = data.overview.quality;
    const votes = quality.likes + quality.dislikes;
    const isOutfit = data.feature === "outfit";

    return (
        <>
            <div className="ai-tiles">
                <StatTile label="Đúng định dạng JSON" value={formatRate(quality.format_rate, quality.responses)} hint={`${quality.valid_responses}/${quality.responses} phản hồi của model`} />
                {isOutfit ? (
                    <>
                        <StatTile label="Nghi ngờ bịa thông tin" value={formatRate(quality.hallucination_rate, quality.checked)} hint={`${quality.flagged}/${quality.checked} lời giải thích`} />
                        <StatTile label="Mức hài lòng" value={formatRate(quality.satisfaction_rate, votes)} hint={`${formatNumber(quality.likes)} thích · ${formatNumber(quality.dislikes)} không thích`} />
                        <StatTile label="Phải ghép lại" value={formatRate(quality.follow_up_rate, quality.successful)} hint="Cùng người ghép lại trong 30 phút" />
                    </>
                ) : (
                    <>
                        <StatTile label="Chuyển rà soát" value={formatRate(quality.hallucination_rate, quality.checked)} hint={`${quality.flagged}/${quality.checked} sản phẩm đã kiểm tra`} />
                        <StatTile label="Admin đồng ý với AI" value={formatRate(quality.satisfaction_rate, votes)} hint={`${formatNumber(quality.likes)} đồng ý · ${formatNumber(quality.dislikes)} không đồng ý`} />
                        <StatTile label="AI duyệt nhầm" value={formatNumber(quality.false_approvals)} hint="AI tự duyệt nhưng Admin từ chối hoặc ẩn" />
                    </>
                )}
            </div>
            <p className="ai-note">
                {isOutfit
                    ? "“Nghi ngờ bịa” được kiểm tra tự động theo quy tắc: lời giải thích nhắc màu, môn thể thao, nhãn hàng không có trong bộ, hoặc nhắc giá. Cách này không bắt được mọi câu sai, nên vẫn cần đọc các mẫu bên dưới."
                    : "“Admin đồng ý” chỉ tính trên những sản phẩm Admin đã quyết định lại sau khi AI kiểm tra."}
            </p>
            <div className="ai-card">
                <h3>{isOutfit ? "Lời giải thích bị gắn cờ (mới nhất)" : "Sản phẩm bị chuyển rà soát (mới nhất)"}</h3>
                <DataTable
                    empty={isOutfit ? "Chưa có lời giải thích nào bị gắn cờ." : "Chưa có sản phẩm nào bị chuyển rà soát."}
                    rows={quality.samples}
                    onRowClick={(row) => onOpenTrace(row.id)}
                    columns={[
                        { label: "Thời gian", render: (row) => formatTime(row.created_at) },
                        { label: isOutfit ? "Lời giải thích" : "Kết quả", render: (row) => row.reason || "(trống)" },
                        { label: "Lý do", render: (row) => row.flags.join("; ") },
                        { label: "Prompt", numeric: true, render: (row) => `v${row.prompt_version}` },
                    ]}
                />
            </div>
        </>
    );
}
