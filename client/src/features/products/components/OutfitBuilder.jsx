import { useCallback, useEffect, useState } from "react";
import { Sparkles } from "lucide-react";
import { useAuth } from "../../auth/hooks/useAuth";
import { addToCart } from "../api/productsApi";
import { getOutfitQuota, suggestOutfit } from "../api/outfitApi";
import OutfitModal from "./OutfitModal";
import OutfitForm from "./OutfitForm";
import OutfitResult from "./OutfitResult";
import {
    SHOE_SIZE_KEY, applyCatalogFilters, budgetInVnd, initialForm, readSavedOutfit, resolveSizes, writeSavedOutfit,
} from "../utils/outfitForm";
import { useCurrency } from "../../../shared/hooks/useCurrency";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import "../styles/outfit.css";

function quotaText(quota) {
    if (!quota) return "";
    const today = quota.window === "total" ? "" : " hôm nay";
    return quota.remaining === 0
        ? `Đã hết ${quota.limit ?? ""} lượt${today}`
        : `Còn ${quota.remaining}/${quota.limit} lượt${today}`;
}

// Khối "Tạo outfit" ở đầu trang catalog. Lựa chọn và kết quả giữ tại đây nên đóng popup không mất.
export default function OutfitBuilder({ brand, sportId }) {
    const { user } = useAuth();
    const { rate } = useCurrency();
    const owner = user?.id || "";
    const [saved, setSaved] = useState(readSavedOutfit); // { owner, filters, form, result }
    const [open, setOpen] = useState(false);
    const [showResult, setShowResult] = useState(false);
    const [feedback, setFeedback] = useState(null); // kết quả chưa ghép được
    const [submitting, setSubmitting] = useState(false);
    const [adding, setAdding] = useState(null); // vị trí bộ đang thêm vào giỏ
    const [quota, setQuota] = useState(null); // lượt còn lại của máy này
    const close = useCallback(() => setOpen(false), []);

    // Đổi tài khoản trong cùng tab thì không dùng lại lựa chọn của người trước
    const mine = saved?.owner === owner ? saved : null;

    useEffect(() => {
        let active = true;
        getOutfitQuota()
            .then((data) => { if (active) setQuota(data); })
            // Không đọc được thì vẫn cho bấm, server sẽ kiểm tra lại
            .catch((error) => console.error("Không thể đọc lượt ghép outfit:", error));
        return () => { active = false; };
    }, []);

    const persist = (next) => {
        writeSavedOutfit(next);
        setSaved(next);
    };

    const openBuilder = () => {
        const filters = { brand, sportId };
        const form = applyCatalogFilters(mine?.form || initialForm(user), mine?.filters || { brand: "", sportId: "" }, filters);
        persist({ owner, filters, form, result: mine?.result || null });
        setShowResult(Boolean(mine?.result));
        setFeedback(null);
        setOpen(true);
    };

    const updateForm = (changes) => {
        persist({ ...mine, form: { ...mine.form, ...changes } });
        setFeedback(null);
    };

    const submit = async (allowOtherBrands) => {
        const { form } = mine;
        const { gender, topSize, bottomSize } = resolveSizes(form, user);
        if (!gender || !topSize || !bottomSize || !form.shoeSize) {
            toast.error("Vui lòng chọn đủ giới tính, size áo, size quần và size giày.");
            return;
        }
        const budget = budgetInVnd(form, rate);
        if (form.priceMode === "budget" && !(budget > 0)) {
            toast.error("Vui lòng nhập ngân sách.");
            return;
        }
        setSubmitting(true);
        setFeedback(null);
        try {
            const result = await suggestOutfit({
                brands: form.brands,
                allow_other_brands: allowOtherBrands,
                price_mode: form.priceMode,
                budget: form.priceMode === "budget" ? budget : 0,
                color_tone: form.colorTone,
                sport_id: form.sportId,
                gender,
                top_size: topSize,
                bottom_size: bottomSize,
                shoe_size: form.shoeSize,
                include_socks: form.includeSocks,
                include_accessory: form.includeAccessory,
            });
            localStorage.setItem(SHOE_SIZE_KEY, form.shoeSize);
            if (result?.quota) setQuota(result.quota);
            if (result?.status === "ok") {
                persist({ ...mine, result });
                setShowResult(true);
            } else {
                setFeedback(result);
            }
        } catch (error) {
            console.error("Không thể ghép outfit:", error);
            if (error.response?.data?.error?.code === "OUTFIT_LIMIT") {
                setQuota((current) => ({ ...current, remaining: 0 }));
            }
            toast.error(getErrorMessage(error, "Không thể ghép outfit. Vui lòng thử lại."));
        } finally {
            setSubmitting(false);
        }
    };

    const buyOutfit = async (outfit, index) => {
        if (!user) {
            toast.error("Vui lòng đăng nhập để thêm bộ đồ vào giỏ hàng.");
            return;
        }
        setAdding(index);
        const failed = [];
        // Thêm lần lượt để giỏ hàng cập nhật đúng thứ tự; món lỗi không chặn các món còn lại
        for (const item of outfit.items) {
            try {
                await addToCart(item.product_id, item.variant_id, 1);
            } catch (error) {
                console.error("Không thể thêm món vào giỏ:", error);
                failed.push(`${item.name} (${getErrorMessage(error, "lỗi không xác định")})`);
            }
        }
        setAdding(null);
        if (failed.length === 0) toast.success("Đã thêm cả bộ vào giỏ hàng.");
        else toast.error(`Chưa thêm được: ${failed.join(", ")}`);
    };

    const viewingResult = showResult && mine?.result;

    // Popup nằm ngoài khối đầu trang để không bị dính kiểu chữ của khối đó
    return (
        <>
            <div className="outfit-entry">
                <div>
                    <span className="outfit-kicker">[AI STYLIST // OUTFIT BUILDER]</span>
                    <p>Chọn gu của bạn, AI ghép trọn bộ</p>
                    <small className={quota?.remaining === 0 ? "empty" : ""}>{quotaText(quota)}</small>
                </div>
                <button type="button" className="btn-brutal" onClick={openBuilder}>
                    <Sparkles size={15} /> TẠO OUTFIT
                </button>
            </div>

            {open && mine && (
                <OutfitModal
                    title={viewingResult ? `${mine.result.outfits.length} bộ dành cho bạn` : "Tạo outfit theo gu của bạn"}
                    onClose={close}
                >
                    {viewingResult ? (
                        <OutfitResult
                            result={mine.result}
                            quotaText={quotaText(quota)}
                            adding={adding}
                            onBuy={buyOutfit}
                            onEdit={() => setShowResult(false)}
                            onClose={close}
                        />
                    ) : (
                        <OutfitForm
                            user={user}
                            form={mine.form}
                            quota={quota}
                            quotaText={quotaText(quota)}
                            feedback={feedback}
                            submitting={submitting}
                            onChange={updateForm}
                            onSubmit={submit}
                            onShowResult={mine.result ? () => setShowResult(true) : null}
                            onClose={close}
                        />
                    )}
                </OutfitModal>
            )}
        </>
    );
}
