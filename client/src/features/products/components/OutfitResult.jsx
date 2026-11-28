import { useState } from "react";
import { Link } from "react-router-dom";
import { ThumbsDown, ThumbsUp } from "lucide-react";
import { sendOutfitFeedback } from "../api/outfitApi";
import { toast } from "../../../shared/utils/toast";
import { useCurrency } from "../../../shared/hooks/useCurrency";

const SLOT_LABELS = { top: "ÁO", bottom: "QUẦN", shoes: "GIÀY", socks: "TẤT", accessory: "PHỤ KIỆN" };

// Một phản hồi cho cả lượt ghép
function OutfitFeedback({ traceId }) {
    const [vote, setVote] = useState(0);

    const send = async (value) => {
        const previous = vote;
        setVote(value);
        try {
            await sendOutfitFeedback(traceId, value);
        } catch (error) {
            console.error("Không thể gửi phản hồi:", error);
            setVote(previous);
            toast.error("Không thể gửi phản hồi. Vui lòng thử lại.");
        }
    };

    return (
        <div className="outfit-vote">
            <span>{vote ? "Cảm ơn bạn đã phản hồi." : "Các gợi ý này có hợp ý bạn không?"}</span>
            <button type="button" aria-pressed={vote === 1} aria-label="Thích các gợi ý này" onClick={() => send(1)}>
                <ThumbsUp size={14} /> THÍCH
            </button>
            <button type="button" aria-pressed={vote === -1} aria-label="Không thích các gợi ý này" onClick={() => send(-1)}>
                <ThumbsDown size={14} /> KHÔNG THÍCH
            </button>
        </div>
    );
}

function OutfitCard({ outfit, number, fromAI, adding, disabled, onBuy }) {
    const { formatMoney, convertText } = useCurrency();
    const itemNotes = outfit.items.filter((item) => item.note);

    return (
        <article className="outfit-card">
            <header>
                <h3>BỘ {String(number).padStart(2, "0")}</h3>
                {outfit.labels?.map((label) => <span key={label} className="outfit-label">{convertText(label)}</span>)}
            </header>

            <div className="outfit-items">
                {outfit.items.map((item) => (
                    <Link key={item.variant_id} to={`/product/${item.product_id}`} className="outfit-item">
                        <span className="outfit-slot">{SLOT_LABELS[item.slot]}</span>
                        <img src={item.image} alt={item.name} />
                        <h4>{item.name}</h4>
                        <span>{item.brand} &bull; {item.color} &bull; {item.size}</span>
                        <span className="outfit-price">
                            {item.on_sale && <s>{formatMoney(item.price)}</s>}
                            <b className={item.on_sale ? "sale" : ""}>{formatMoney(item.sale_price)}</b>
                        </span>
                    </Link>
                ))}
            </div>

            {outfit.reason ? (
                <p className="outfit-reason"><strong>AI STYLIST:</strong> {outfit.reason}</p>
            ) : (
                fromAI && <p className="outfit-note">Bộ này được xếp theo bộ lọc.</p>
            )}
            {itemNotes.map((item) => <p key={item.variant_id} className="outfit-note">{item.name}: {item.note}</p>)}

            <footer>
                <div>
                    <span className="outfit-total">{formatMoney(outfit.total)}</span>
                    {outfit.savings > 0 && (
                        <>
                            <s>{formatMoney(outfit.list_total)}</s>
                            <span className="outfit-saving">TIẾT KIỆM {formatMoney(outfit.savings)}</span>
                        </>
                    )}
                </div>
                <button type="button" className="btn-brutal" disabled={disabled} onClick={onBuy}>
                    {adding ? "ĐANG THÊM..." : "MUA TRỌN BỘ"}
                </button>
            </footer>
        </article>
    );
}

// Các bộ đã ghép: món, nhãn đáp ứng yêu cầu, tổng tiền và lời giải thích của AI
export default function OutfitResult({ result, quotaText, adding, onBuy, onEdit, onClose }) {
    const { outfits, source, notes, trace_id: traceId } = result;
    const fromAI = source !== "rule";

    return (
        <div className="outfit-results">
            {!fromAI && <p className="outfit-reason">AI đang bận nên các bộ được xếp theo bộ lọc, chưa có lời nhận xét.</p>}
            {notes?.map((note) => <p key={note} className="outfit-note">{note}</p>)}

            {outfits.map((outfit, index) => (
                <OutfitCard
                    key={outfit.items.map((item) => item.variant_id).join("-")}
                    outfit={outfit}
                    number={index + 1}
                    fromAI={fromAI}
                    adding={adding === index}
                    disabled={adding !== null}
                    onBuy={() => onBuy(outfit, index)}
                />
            ))}

            {fromAI && traceId && <OutfitFeedback key={traceId} traceId={traceId} />}
            {quotaText && <p className="outfit-quota">{quotaText} trên máy này.</p>}

            <div className="outfit-actions">
                <button type="button" className="btn-brutal-outline" onClick={onClose}>ĐÓNG</button>
                <button type="button" className="btn-brutal-outline" onClick={onEdit}>ĐỔI LỰA CHỌN</button>
            </div>
        </div>
    );
}
