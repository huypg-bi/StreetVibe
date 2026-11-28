import { useState } from "react";
import { useAuth } from "../../auth/hooks/useAuth";
import ProductsPanel from "../components/ProductsPanel";
import CategoriesPanel from "../components/CategoriesPanel";
import UsersPanel from "../components/UsersPanel";
import MarketplaceAdminPanel from "../components/MarketplaceAdminPanel";
import InventoryPanel from "../components/InventoryPanel";
import AiPanel from "../components/ai/AiPanel";
import CurrencyPanel from "../components/CurrencyPanel";
import DashboardPanel from "../components/DashboardPanel";
import ConsoleShell from "../../../shared/components/ConsoleShell";
import ChangePasswordPanel from "../../auth/components/ChangePasswordPanel";
import {
    Users,
    Package,
    FolderTree,
    LayoutDashboard,
    Tags,
    Warehouse,
    Bot,
    CircleDollarSign,
    KeyRound,
} from "lucide-react";
import "../styles/admin.css";

const MENU = [
    { page: null, label: "DROP DASHBOARD", icon: LayoutDashboard },
    { page: "products", label: "INVENTORY MATRIX", icon: Package },
    { page: "categories", label: "DROP CATEGORIES", icon: FolderTree },
    { page: "users", label: "USERS & ROLES", icon: Users },
    { page: "attributes", label: "ATTRIBUTES", icon: Tags },
    { page: "marketplace", label: "SUPPLIER", icon: Package },
    { page: "inventory", label: "WAREHOUSE MANAGEMENT", icon: Warehouse },
    { page: "ai", label: "AI MANAGEMENT", icon: Bot },
    { page: "currency", label: "EXCHANGE RATE", icon: CircleDollarSign },
    { page: "password", label: "ĐỔI MẬT KHẨU", icon: KeyRound },
];

export default function AdminPage() {
    const { logout, user } = useAuth();
    const [activePage, setActivePage] = useState(null); // null | "products" | "categories" | "users" | "marketplace"

    const breadcrumbLabel =
        activePage === "products"
            ? "INVENTORY MATRIX // PRODUCTS"
            : activePage === "categories"
            ? "CATEGORIES // TAXONOMY"
            : activePage === "users"
            ? "USERS & ACCESS RBAC"
            : activePage === "marketplace"
            ? "SUPPLIER OPERATIONS"
            : activePage === "attributes"
            ? "MARKETPLACE // ATTRIBUTES"
            : activePage === "inventory"
            ? "WAREHOUSE // INVENTORY"
            : activePage === "ai"
            ? "AI OPS // GOVERNANCE"
            : activePage === "currency"
            ? "CURRENCY // EXCHANGE RATE"
            : activePage === "password"
            ? "ACCOUNT // PASSWORD"
            : "DROP OPERATIONS DASHBOARD";

    return (
        <ConsoleShell
            className="admin-wrapper"
            brand="ATELIER // OPS"
            items={MENU.map(({ page, ...item }) => ({
                ...item,
                key: item.label,
                active: activePage === page,
                onClick: () => setActivePage(page),
            }))}
            userName={user?.name || "ADMINISTRATOR"}
            crumbRoot="OPS_CONTROL"
            crumb={breadcrumbLabel}
            topbarExtra={<span className="admin-live">&bull; LIVE SYNC: 100%</span>}
            onLogout={() => logout("/login")}
        >
            {activePage === "products" && <ProductsPanel />}
            {activePage === "categories" && <CategoriesPanel />}
            {activePage === "users" && <UsersPanel />}
            {activePage === "marketplace" && <MarketplaceAdminPanel key="supplier" mode="supplier" />}
            {activePage === "attributes" && <MarketplaceAdminPanel key="attributes" mode="attributes" />}
            {activePage === "inventory" && <InventoryPanel />}
            {activePage === "ai" && <AiPanel />}
            {activePage === "currency" && <CurrencyPanel />}
            {activePage === "password" && <ChangePasswordPanel />}

            {activePage === null && <DashboardPanel onOpenInventory={() => setActivePage("inventory")} />}
        </ConsoleShell>
    );
}
