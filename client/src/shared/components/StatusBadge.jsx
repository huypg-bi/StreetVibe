import "../styles/statusBadge.css";
import { labelOf } from "../utils/orderLabels";

// Huy hiệu trạng thái dạng [NHÃN]; map lấy từ shared/utils/orderLabels.js
export default function StatusBadge({ map, value }) {
    const { label, tone } = labelOf(map, value);
    return <span className={`status-badge status-badge--${tone}`}>[{label.toUpperCase()}]</span>;
}
