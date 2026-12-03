import { useState } from "react";
import { updateMyPassword } from "../api/authApi";
import { getErrorMessage, toast } from "../../../shared/utils/toast";
import "../styles/changePassword.css";

const MIN_LENGTH = 8; // khớp với kiểm tra ở Auth Service
const EMPTY = { current: "", next: "", confirm: "" };

const FIELDS = [
    { key: "current", label: "MẬT KHẨU HIỆN TẠI", autoComplete: "current-password" },
    { key: "next", label: "MẬT KHẨU MỚI", autoComplete: "new-password" },
    { key: "confirm", label: "NHẬP LẠI MẬT KHẨU MỚI", autoComplete: "new-password" },
];

// Đổi mật khẩu cho tài khoản đang đăng nhập, dùng ở khu quản lý của Admin và Supplier
export default function ChangePasswordPanel() {
    const [form, setForm] = useState(EMPTY);
    const [saving, setSaving] = useState(false);

    const submit = async (event) => {
        event.preventDefault();
        if (form.next.length < MIN_LENGTH) {
            toast.error(`Mật khẩu mới cần ít nhất ${MIN_LENGTH} ký tự.`);
            return;
        }
        if (form.next !== form.confirm) {
            toast.error("Hai lần nhập mật khẩu mới chưa giống nhau.");
            return;
        }
        setSaving(true);
        try {
            await updateMyPassword(form.current, form.next);
            setForm(EMPTY);
            toast.success("Đã đổi mật khẩu.");
        } catch (error) {
            console.error("Không thể đổi mật khẩu:", error);
            toast.error(getErrorMessage(error, "Không thể đổi mật khẩu. Vui lòng thử lại."));
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="password-panel">
            <header>
                <h1>Đổi mật khẩu</h1>
                <p>Mật khẩu mới có ít nhất {MIN_LENGTH} ký tự. Lần đăng nhập sau sẽ dùng mật khẩu mới.</p>
            </header>

            <form onSubmit={submit} noValidate>
                {FIELDS.map((field) => (
                    <label key={field.key}>
                        {field.label}
                        <input
                            type="password"
                            autoComplete={field.autoComplete}
                            value={form[field.key]}
                            onChange={(event) => setForm((current) => ({ ...current, [field.key]: event.target.value }))}
                        />
                    </label>
                ))}
                <button type="submit" disabled={saving || !form.current || !form.next || !form.confirm}>
                    {saving ? "ĐANG LƯU..." : "CẬP NHẬT MẬT KHẨU"}
                </button>
            </form>
        </div>
    );
}
