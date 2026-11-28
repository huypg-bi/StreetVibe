import { useCallback, useEffect, useState } from "react";
import { Eye, RefreshCw, Search } from "lucide-react";
import AdminModal from "./AdminModal";
import { getProductsPage, getProductById } from "../api/adminApi";
import Pagination from "../../../shared/components/Pagination";
import ProductDetailView from "../../../shared/components/ProductDetailView";
import { PAGE_SIZE } from "../../../shared/utils/pagination";
import { formatVnd } from "../../../shared/utils/pricing";
import "../styles/productsPanel.css";
import { toast } from "../../../shared/utils/toast";

// Admin chỉ xem: sản phẩm do Supplier đăng và sửa; kiểm duyệt nằm ở mục Supplier
export default function ProductsPanel() {
    const [products, setProducts] = useState([]);
    const [loading, setLoading] = useState(false);
    const [search, setSearch] = useState("");
    const [page, setPage] = useState(1);
    const [pageInfo, setPageInfo] = useState({ total: 0, totalPages: 1 });
    const [detail, setDetail] = useState(null); // { product, variantsMessage }

    const loadProducts = useCallback(async () => {
        setLoading(true);
        try {
            const data = await getProductsPage({ search, page, limit: PAGE_SIZE });
            // Trang hiện tại có thể trống khi sản phẩm cuối cùng của trang vừa bị ẩn hoặc xóa
            if (page > data.totalPages) {
                setPage(data.totalPages);
                return;
            }
            setProducts(data.items);
            setPageInfo({ total: data.total, totalPages: data.totalPages });
        } catch (error) {
            console.error("Lỗi khi tải danh sách sản phẩm:", error);
            toast.error("Không thể tải danh sách sản phẩm. Vui lòng thử lại.");
        } finally {
            setLoading(false);
        }
    }, [search, page]);

    useEffect(() => {
        const timeout = setTimeout(loadProducts, 300);
        return () => clearTimeout(timeout);
    }, [loadProducts]);

    const showDetail = async (product) => {
        setDetail({ product, variantsMessage: "Đang tải biến thể..." });
        let next;
        try {
            next = { product: await getProductById(product._id), variantsMessage: "" };
        } catch (error) {
            console.error("Lỗi khi tải chi tiết sản phẩm:", error);
            next = { product, variantsMessage: "Không thể tải biến thể của sản phẩm." };
        }
        // Bỏ qua nếu popup đã đóng hoặc đang mở sản phẩm khác
        setDetail((current) => (current?.product._id === product._id ? next : current));
    };

    return (
        <div className="products-container products-panel-container">
            <div className="products-panel-header">
                <div>
                    <h1>Quản lý sản phẩm</h1>
                    <p>
                        Tổng số: {pageInfo.total} sản phẩm đang hiển thị. Chỉ xem; duyệt, ẩn hoặc xóa tại SUPPLIER → [PRODUCTS].
                    </p>
                </div>
                <div className="products-header-actions">
                    <button
                        type="button"
                        className="btn-panel-refresh"
                        onClick={loadProducts}
                        title="Tải lại danh sách"
                        disabled={loading}
                    >
                        <RefreshCw size={15} className={loading ? "spin" : ""} />
                    </button>
                </div>
            </div>

            <div className="products-filters-bar">
                <div className="products-search-wrapper">
                    <Search size={15} className="search-icon" />
                    <input
                        type="search"
                        placeholder="Tìm theo tên hoặc mô tả..."
                        value={search}
                        onChange={(event) => {
                            setSearch(event.target.value);
                            setPage(1);
                        }}
                    />
                </div>
            </div>

            <div className="products-table-wrapper">
                <table className="products-table">
                    <colgroup>
                        <col className="products-name-column" />
                        <col className="products-description-column" />
                        <col className="products-price-column" />
                        <col className="products-category-column" />
                        <col className="products-brand-column" />
                        <col className="products-detail-column" />
                    </colgroup>
                    <thead>
                        <tr>
                            <th>Tên sản phẩm</th>
                            <th>Mô tả</th>
                            <th>Giá</th>
                            <th>Danh mục</th>
                            <th>Thương hiệu</th>
                            <th>Chi tiết</th>
                        </tr>
                    </thead>
                    <tbody>
                        {loading && products.length === 0 ? (
                            <tr><td colSpan={6} className="products-table-empty">Đang tải dữ liệu...</td></tr>
                        ) : products.length === 0 ? (
                            <tr><td colSpan={6} className="products-table-empty">Không tìm thấy sản phẩm phù hợp.</td></tr>
                        ) : products.map((product) => (
                            <tr key={product._id}>
                                <td className="products-table-name">
                                    {product.name}
                                    <span className="admin-sku-code">{product.sku}</span>
                                </td>
                                <td className="products-table-description" title={product.description}>
                                    {truncateWords(product.description, 10)}
                                </td>
                                <td>{formatVnd(product.price)}</td>
                                <td>{product.category?.name ?? "-"}</td>
                                <td>{product.brand || "-"}</td>
                                <td>
                                    <button
                                        type="button"
                                        className="marketplace-product-eye-btn"
                                        title="Xem chi tiết sản phẩm"
                                        aria-label={`Xem chi tiết ${product.name}`}
                                        onClick={() => showDetail(product)}
                                    >
                                        <Eye size={15} />
                                    </button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>

            <Pagination page={page} totalPages={pageInfo.totalPages} onChange={setPage} disabled={loading} />

            {detail && (
                <AdminModal
                    eyebrow="[ PRODUCT DETAIL ]"
                    titleId="product-detail-title"
                    title={detail.product.name}
                    onClose={() => setDetail(null)}
                >
                    <ProductDetailView product={detail.product} variantsMessage={detail.variantsMessage} />
                </AdminModal>
            )}

        </div>
    );
}

function truncateWords(text = "", limit) {
    const words = text.trim().split(/\s+/).filter(Boolean);
    if (words.length <= limit) return text;
    return `${words.slice(0, limit).join(" ")}...`;
}
