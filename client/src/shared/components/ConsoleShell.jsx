import { Link } from "react-router-dom";
import { ExternalLink, LogOut } from "lucide-react";
import "../styles/consoleShell.css";

function NavItem({ label, icon: Icon, active, to, onClick }) {
    const className = `console-nav-item${active ? " active" : ""}`;
    const content = (
        <>
            <Icon size={15} />
            <span>{label}</span>
        </>
    );

    if (to) {
        return <Link to={to} className={className} aria-current={active ? "page" : undefined}>{content}</Link>;
    }
    return <button type="button" className={className} aria-current={active ? "page" : undefined} onClick={onClick}>{content}</button>;
}

// Khung làm việc dùng chung cho Admin và Supplier: thanh menu bên trái và thanh trên cùng
export default function ConsoleShell({
    className = "", contentClassName = "", brand, items, userName, crumbRoot, crumb, topbarExtra, hideTopbarName = false,
    onLogout, children,
}) {
    return (
        <div className={`console-shell ${className}`.trim()}>
            <aside className="console-sidebar">
                <div>
                    <div className="console-logo">
                        <span className="console-logo-mark">SV</span>
                        <span className="console-logo-text">{brand}</span>
                    </div>

                    <nav className="console-nav">
                        <p className="console-nav-title">[COMMAND MATRIX]</p>
                        {items.map(({ key, ...item }) => <NavItem key={key} {...item} />)}

                        <p className="console-nav-title">[SYSTEM EXIT]</p>
                        <NavItem to="/" label="VIEW STOREFRONT" icon={ExternalLink} />
                    </nav>
                </div>

                <div className="console-account">
                    <div className="console-account-name">SYS_USER: {userName}</div>
                    <button type="button" className="console-nav-item console-exit" onClick={onLogout}>
                        <LogOut size={15} />
                        <span>ĐĂNG XUẤT HỆ THỐNG</span>
                    </button>
                </div>
            </aside>

            <main className="console-main">
                <header className="console-topbar">
                    <div className="console-breadcrumb">
                        <span>{crumbRoot}</span>
                        <span>//</span>
                        <strong>{crumb}</strong>
                    </div>

                    <div className="console-topbar-user">
                        {topbarExtra}
                        {!hideTopbarName && <b>{userName}</b>}
                        <button type="button" className="console-logout-btn" title="Đăng xuất" aria-label="Đăng xuất" onClick={onLogout}>
                            <LogOut size={15} />
                        </button>
                    </div>
                </header>

                <div className={`console-content ${contentClassName}`.trim()}>{children}</div>
            </main>
        </div>
    );
}
