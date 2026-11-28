import { Link } from "react-router-dom";
import nikeBanner from "../../../assets/img/nike_banner.png";
import pumaBanner from "../../../assets/img/puma_banner.png";
import adidasBanner from "../../../assets/img/adidas_banner.png";
import skechersBanner from "../../../assets/img/skechers_banner.png";
import "../styles/trustedBrands.css";

// Chỉ nêu những gì sàn đang thực sự làm
const COMMITMENTS = [
    { area: "GIAN HÀNG", rule: "Nhà bán được Admin phê duyệt trước khi mở gian", scope: "Mọi gian hàng" },
    { area: "SẢN PHẨM", rule: "Kiểm duyệt tên, mô tả, hình ảnh trước khi lên kệ", scope: "Từng sản phẩm" },
    { area: "TỒN KHO", rule: "Giá và số lượng do chính gian hàng cập nhật", scope: "Từng màu, size" },
    { area: "CHỌN SIZE", rule: "Gợi ý size theo giới tính, chiều cao, cân nặng", scope: "Áo và quần" },
];

const BRANDS = [
    { name: "NIKE", image: nikeBanner, text: "Giày và trang phục cho bóng rổ, tập luyện và phong cách đường phố." },
    { name: "PUMA", image: pumaBanner, text: "Thể thao hiệu năng kết hợp tinh thần thời trang đường phố." },
    { name: "ADIDAS", image: adidasBanner, raised: true, text: "Trang phục và giày thể thao mang dấu ấn ba sọc quen thuộc." },
    { name: "SKECHERS", image: skechersBanner, text: "Giày nhẹ, êm cho vận động và di chuyển mỗi ngày." },
];

// Giới thiệu độ tin cậy của sàn và các thương hiệu đang có gian hàng
export default function TrustedBrandsSection() {
    return (
        <section className="brand-section">
            <div className="brand-trust-box">
                <div>
                    <span className="brand-trust-kicker">[STREETVIBE MARKETPLACE // TRUSTED FLOOR]</span>
                    <h3>Sàn uy tín &bull; Hội tụ những thương hiệu lớn</h3>
                    <p>
                        StreetVibe đưa các thương hiệu uy tín về cùng một sàn thời trang đường phố. Mỗi thương hiệu
                        tự vận hành gian hàng của mình, còn sàn kiểm duyệt sản phẩm trước khi hiển thị, để bạn chọn đồ
                        với sự yên tâm.
                    </p>

                    <table className="brand-trust-table">
                        <thead>
                            <tr>
                                <th>HẠNG MỤC</th>
                                <th>CÁCH SÀN VẬN HÀNH</th>
                                <th>ÁP DỤNG</th>
                            </tr>
                        </thead>
                        <tbody>
                            {COMMITMENTS.map((item) => (
                                <tr key={item.area}>
                                    <td>{item.area}</td>
                                    <td>{item.rule}</td>
                                    <td>{item.scope}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>

                <Link to="/best-seller" className="btn-brutal-outline">
                    [KHÁM PHÁ SẢN PHẨM CÁC THƯƠNG HIỆU]
                </Link>
            </div>

            <div className="brand-grid">
                {BRANDS.map((brand, index) => (
                    <article key={brand.name} className="brand-card">
                        <img
                            src={brand.image}
                            alt={`Cửa hàng ${brand.name}`}
                            className={brand.raised ? "raised" : undefined}
                            loading="lazy"
                        />
                        <div className="brand-card-info">
                            <span>[BRAND_{String(index + 1).padStart(2, "0")}]</span>
                            <h4>{brand.name}</h4>
                            <p>{brand.text}</p>
                        </div>
                    </article>
                ))}
            </div>
        </section>
    );
}
