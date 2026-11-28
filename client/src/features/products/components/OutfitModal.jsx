import { useEffect, useRef } from "react";
import { X } from "lucide-react";

// Khung popup tạo outfit: dùng chung cho phần lựa chọn và phần kết quả
export default function OutfitModal({ title, onClose, children }) {
    const dialog = useRef(null);

    useEffect(() => {
        const previousOverflow = document.body.style.overflow;
        document.body.style.overflow = "hidden";
        const handleKeyDown = (event) => {
            if (event.key === "Escape") onClose();
        };
        window.addEventListener("keydown", handleKeyDown);
        return () => {
            document.body.style.overflow = previousOverflow;
            window.removeEventListener("keydown", handleKeyDown);
        };
    }, [onClose]);

    // Chuyển giữa lựa chọn và kết quả thì cuộn về đầu popup
    useEffect(() => {
        dialog.current?.scrollTo(0, 0);
    }, [title]);

    return (
        <div className="outfit-backdrop" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
            <div ref={dialog} className="outfit-modal" role="dialog" aria-modal="true" aria-labelledby="outfit-modal-title">
                <header className="outfit-modal-header">
                    <div>
                        <span>[AI STYLIST // OUTFIT BUILDER]</span>
                        <h2 id="outfit-modal-title">{title}</h2>
                    </div>
                    <button type="button" aria-label="Đóng" onClick={onClose}><X size={18} /></button>
                </header>
                {children}
            </div>
        </div>
    );
}
