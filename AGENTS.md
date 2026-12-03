# 📌 AGENTS.md - Hướng Dẫn & Quy Chuẩn Dự Án StreetVibe

Tài liệu này lưu trữ toàn bộ các nguyên tắc kiến trúc, quy chuẩn code và lưu ý quan trọng để các AI Agent luôn nắm bắt ngữ cảnh chính xác và nhất quán khi phát triển dự án **StreetVibe**.

---

## 🏛️ 1. Kiến Trúc Tổng Thể Dự Án (Architecture)

Dự án StreetVibe được xây dựng theo mô hình **Microservices** (Backend Go) kết hợp **Single Page Application** (Frontend React).

* **Frontend:** Nằm trong thư mục `client/`
  * Công nghệ: **React 19**, **Vite**, **React Router DOM v7**, **Axios**, **Lucide React**.
* **Backend:** Nằm trong thư mục `server/`
  * Công nghệ: **Golang**, **Gin Framework**, **GORM**, **PostgreSQL 16**, chạy cô lập trong **Docker Compose**.

### Bản đồ Cổng & Microservices:
| Dịch vụ | Cổng Host | Database | Vai trò |
| :--- | :--- | :--- | :--- |
| **API Gateway** | `8080` | Không | Cổng tiếp nhận duy nhất từ Frontend, định tuyến Reverse Proxy, xử lý CORS, decode JWT & forward `X-User-Id`, `X-User-Role`. |
| **Auth Service** | `8081` | `auth_db` | Đăng ký, đăng nhập, cấp JWT, hồ sơ cá nhân (`/auth/me`), quản lý người dùng & phân quyền (`/auth/users`). |
| **Product Service** | `8082` | `product_db` | Quản lý danh mục (`/categories`) và sản phẩm (`/products`), lọc, phân trang. |
| **Customer Service** | `8083` | `customer_db` | Giỏ hàng (`/cart`), Wishlist (`/wishlist`), Đánh giá sản phẩm (`/products/:id/reviews`). |
| **Media Service** | `8084` | File System | Xử lý upload ảnh (`/media/upload`) và phục vụ file tĩnh (`/uploads/*`). |
| **AI Service** | `8085` | `ai_db` | Kiểm duyệt sản phẩm, ghép outfit (Groq). |
| **Payment Service** | `8086` | `payment_db` | Thanh toán payOS: tạo link + mã QR, nhận webhook, đối chiếu trạng thái, hủy link (`/payments/*`). |
| **PostgreSQL** | `5432` | 3 DB độc lập | User: `postgres`, Password: `postgrespassword`. |

---

## 🎨 2. Quy Tắc Viết CSS & Tổ Chức Styles (BẮT BUỘC TUÂN THỦ)

> **QUY TẮC CỐT LÕI TỪ NGƯỜI DÙNG:**  
> **CSS phải được viết riêng theo từng folder/module, không viết lung tung!**

1. **Vị trí đặt file CSS:**
   * Mọi CSS của một feature phải nằm bên trong thư mục `styles/` của chính feature đó.
   * Ví dụ:
     * Feature Admin: `client/src/features/admin/styles/` (gồm `admin.css`, `usersPanel.css`, v.v.).
     * Feature Auth: `client/src/features/auth/styles/`
     * Feature Products: `client/src/features/products/styles/`
   * **Tuyệt đối không** viết dồn style tính năng vào file `global.css` hay để file css rải rác ngoài thư mục gốc của feature.

2. **Cách đặt tên Class (Naming Convention):**
   * Sử dụng tiền tố theo module để tránh xung đột css (ví dụ: `.users-panel-container`, `.admin-sidebar`, `.product-card-item`).
   * Không style trực tiếp lên các thẻ HTML chung như `table`, `input`, `button` mà không có wrapper class bao quanh.

---

## 🔐 3. Xác Thực & Phân Quyền (Auth & RBAC)

* **JWT:** Cấp phát khi đăng nhập/đăng ký, lưu ở `localStorage.getItem("token")`.
* **Axios Interceptor (`apiClient.js`):** Tự động gắn `Authorization: Bearer <token>` vào mọi HTTP request gửi lên Gateway.
* **Gateway Forwarding:** API Gateway tự động giải mã token và gắn các headers cho downstream services:
  * `X-User-Id`: UUID của người dùng.
  * `X-User-Role`: `admin` hoặc `customer`.
* **Quyền Admin:**
  * Người dùng đăng ký đầu tiên tự động nhận quyền `admin`.
  * Chỉ `admin` mới được truy cập `/admin`, gọi API thêm/sửa/xóa sản phẩm, danh mục và quản lý người dùng (`/api/v1/auth/users`).
  * Admin không thể tự hạ quyền hoặc tự xóa chính tài khoản của mình nhằm chống lockout.

---

## 👥 4. Chức Năng Quản Lý Người Dùng (Admin Users Management)

Hệ thống quản lý người dùng cung cấp các API & UI chuyên biệt:
* **API Endpoints:**
  * `GET /api/v1/auth/users`: Lấy danh sách người dùng (hỗ trợ tìm kiếm `search`, lọc `role`, phân trang `page`, `limit`).
  * `POST /api/v1/auth/users`: Tạo người dùng mới trực tiếp từ Admin.
  * `PUT /api/v1/auth/users/:id/role`: Cập nhật vai trò (`customer` <-> `admin`).
  * `DELETE /api/v1/auth/users/:id`: Xóa người dùng.
* **Frontend Component:** `client/src/features/admin/components/UsersPanel.jsx`
* **Styles riêng:** `client/src/features/admin/styles/usersPanel.css`

---

## 🐳 5. Thao Tác Docker & Database

* Khởi động Docker toàn bộ services:
  ```powershell
  cd server
  docker compose up -d
  ```
* Khởi động lại khi sửa code Go trong service:
  ```powershell
  cd server
  docker compose up -d --build <tên_service>   # ví dụ: docker compose up -d --build auth-service
  ```
* Kết nối Database bằng **DBeaver**:
  * Host: `localhost`, Port: `5432`, User: `postgres`, Pass: `postgrespassword`
  * Nhớ bật checkbox **`Show all databases`** trong cấu hình DBeaver để thấy đủ cả 3 DB: `auth_db`, `product_db`, `customer_db`.

---

## 🏛️ 6. Quy Chuẩn Thiết Kế "Atelier Brutal" (Design System Specification)

Hệ sinh thái giao diện của StreetVibe tuân thủ nghiêm ngặt ngôn ngữ thiết kế **Atelier Brutal** (High-End Streetwear & Archival Minimalism):

1. **Bảng màu (Monochrome & Raw Concrete):**
   * Nền chính: `#ffffff` hoặc `#f9f9f9` (Off-white tối giản).
   * Nền phụ (Surface Dim / Container): `#f3f3f3` đến `#ebebeb`.
   * Viền & Đường kẻ: `1px solid #000000` hoặc `#e0e0e0`. Tuyệt đối không dùng bóng đổ mềm (`box-shadow: none`) và không bo góc tròn (`border-radius: 0px`).
   * Điểm nhấn kỹ thuật / Khan hiếm: Đỏ cảnh báo `#d32f2f` cho các tag `[HOT DROP]`, `[LOW STOCK]`, `[CÒN 03 CHIẾC]`.
2. **Typography & Spec Formatting:**
   * Phông chính: **Space Grotesk** (hình học, dứt khoát).
   * Phông kỹ thuật / Metadata: **JetBrains Mono** cho mã SKU, định lượng vải GSM, tọa độ, timestamp, tỉ lệ kho.
   * Quy cách hiển thị: Chữ in hoa (UPPERCASE), dấu ngoặc vuông `[TAG]`, ký hiệu phân tách kỹ thuật `//`.
3. **Các phân hệ cốt lõi đã hoàn thiện:**
   * **Homepage (`/`):** Ticker drop marquee, Hero Archival Brutalism, Grid 4 mẫu thử GSM, Manifesto kỹ thuật dệt & xưởng thủ công, Street Dispatch Feed Saigon-Tokyo.
   * **Catalog (`/best-seller`):** Tỉ lệ kho realtime, Spec Filter Matrix (GSM slider 280-520+ GSM, Form dáng, Size S-XXL), Lưới 4 cột và Countdown banner mở bán Drop tiếp theo.
   * **Product Detail (`/product/:id`):** Gallery ảnh chi tiết, chỉ số model lookbook, RFID chip passport, **Modal Fit Algorithm Matrix** (tự động tính size qua slider chiều cao / cân nặng và bảng số đo thực tế), khối Complete The Fit (-15%).
   * **Cart & Checkout (`/cart`):** All-in-one Checkout, khay giữ đồ Reservation Tray đếm ngược 15:00, mã VIP Drop Pass, bộ chọn thanh toán VietQR (tự tạo mã QR), MoMo, Stripe, COD.
   * **Admin Ops (`/admin`):** 4 thẻ KPI Drop, biểu đồ vận tốc chuyển đổi theo giờ, bảng điều hành kho Inventory Matrix, luồng đơn hàng và security log chống bot.


---

## 💳 7. Thanh Toán payOS & Chi Trả Supplier

Tài khoản payOS dùng dịch vụ **Thu – nhận tiền không qua trung gian**: tiền khách chuyển **thẳng vào tài khoản ngân hàng của sàn**. payOS không chia tiền; sàn tự chi cho supplier (thủ công qua admin). Mã QR **hiển thị trực tiếp trên web của mình** (`PaymentQrPanel.jsx`, vẽ từ chuỗi `qrCode` payOS trả về), không dùng trang thanh toán của payOS.

### Luồng đơn hàng
1. `POST /api/v1/orders/checkout` (Customer Service): tạo Order → Product Service giữ kho, tạo SubOrder (`AWAITING_PAYMENT`, supplier chưa thấy) và áp voucher → Payment Service tạo link payOS → trả `{order, payment{qr_code,...}}`.
2. Đơn được giữ **5 phút** (`PAYMENT_WINDOW_SECONDS`, mặc định 300). Mỗi khách chỉ có **1 đơn chờ thanh toán** (409 `PENDING_ORDER_EXISTS`). Sweeper trong customer-service (10 giây/lần) hủy đơn quá hạn, hoàn kho, trả lượt voucher.
3. payOS gọi `POST /api/v1/payments/webhook` (không JWT, **kiểm chữ ký HMAC bằng Checksum Key** và số tiền). Frontend cũng poll `GET /payments/order/:orderId`; khi còn `PENDING` backend tự hỏi payOS nên không phụ thuộc hoàn toàn vào webhook.
4. Payment Service báo `POST /orders/internal/:id/paid` → Order `PAID/PROCESSING`, SubOrder `AWAITING_PAYMENT → PENDING`, xóa sản phẩm đã mua khỏi giỏ. Gửi lại thông báo mỗi 30 giây nếu chưa báo được.
5. Supplier đẩy SubOrder đến `SHIPPED` (supplier **không** tự đặt `COMPLETED`). Khách bấm **"Đã nhận hàng"** (`POST /orders/:id/confirm-received`) → SubOrder `COMPLETED`, `payout_status = ELIGIBLE`.
6. Admin (`/admin` > tab Chi trả, `GET/POST /marketplace/admin/payouts`) chuyển khoản phần `net_payout` cho supplier, giữ lại phí sàn rồi bấm "Đã chuyển khoản". `payout_status`: `UNPAID → ELIGIBLE → IN_PAYOUT → PAID` (`VOID` nếu đơn hủy).

### Quy tắc tiền
* Phí sàn = `CommissionRate` của supplier (mặc định 10%) × tiền hàng của SubOrder; supplier nhận `net_payout = subtotal − commission`.
* **Voucher do sàn chịu**: giảm tiền khách trả, **không** giảm phần supplier nhận. Mức giảm bị chặn tối đa bằng tổng phí sàn của đơn để **sàn không bao giờ lỗ** (`voucherDiscount` trong `marketplace_checkout_handler.go`, có test).
* Phí ship tạm thời bằng 0. Số tiền gửi payOS luôn do server tính từ database, không tin client.
* Chỉ hỗ trợ thanh toán payOS QR (đã bỏ MoMo, Stripe, COD).

### Cấu hình (`server/.env`, KHÔNG commit)
`PAYOS_CLIENT_ID`, `PAYOS_API_KEY`, `PAYOS_CHECKSUM_KEY` (lấy ở my.payos.vn > Kênh thanh toán); tùy chọn `PAYOS_WEBHOOK_URL` (URL public trỏ vào Gateway, vd `https://xxxx.ngrok-free.app/api/v1/payments/webhook`, service tự đăng ký với payOS lúc khởi động) và `FRONTEND_URL`. Chi tiết: `server/services/payment-service/.env.example`.

### Lưu ý kỹ thuật
* Mọi đường dẫn có `/internal/` bị Gateway chặn; service gọi nhau bằng token nội bộ (`shared/internalauth` giữa payment ↔ customer, token chung giữa customer ↔ product).
* `orderCode` của payOS là số nguyên duy nhất, không dùng UUID đơn hàng.
* Đơn đã trả tiền nhưng bị đóng (hoặc sai số tiền) được đánh dấu `REFUND_REQUIRED` để admin hoàn tiền thủ công rồi ghi nhận `REFUNDED`.

---

## 🛡️ 8. Bảo Mật & Vận Hành

* **Gọi nội bộ giữa các service:** luôn dùng `shared/internalauth` (`Set` / `Valid`), không gửi `JWT_SECRET` nguyên văn.
* **`ENV=production`:** service từ chối khởi động nếu `JWT_SECRET` là khóa mặc định hoặc ngắn hơn 32 ký tự, hoặc `DB_PASSWORD` còn mặc định (`shared/secureconfig`).
* **CORS:** `ALLOWED_ORIGINS` (danh sách domain cách nhau bằng dấu phẩy), mặc định `*` khi dev.
* **Đăng nhập:** sai 5 lần / 15 phút cho một email từ một IP (30 lần cho cả IP) thì trả 429. Mật khẩu mới tối thiểu 8 ký tự; mật khẩu cũ ngắn hơn vẫn đăng nhập được.
* **Upload ảnh:** Media Service kiểm nội dung file, không chỉ đuôi file.
* **ngrok trong Docker (chỉ khi chạy local):** điền `NGROK_AUTHTOKEN`, `NGROK_DOMAIN` và `COMPOSE_PROFILES=tunnel` trong `server/.env` rồi `docker compose up -d`. Không chạy song song với ngrok ngoài PowerShell (trùng domain).
* **Sao lưu database:** `powershell -ExecutionPolicy Bypass -File server\scripts\backup-db.ps1` (lưu vào `server/backups/`, không commit).
* **Việc còn lại khi deploy:** đặt `ENV`, `JWT_SECRET`, mật khẩu DB, `PUBLIC_BASE_URL`, `FRONTEND_URL`, `ALLOWED_ORIGINS`, `PAYOS_WEBHOOK_URL`, `VITE_API_BASE_URL`; cấu hình host frontend (SPA fallback); tạo tài khoản admin ngay sau khi deploy.

---

## 🚀 9. Deploy (Vercel + Render + Neon + Cloudinary)

* **Frontend (Vercel):** Root Directory `client`, biến `VITE_API_BASE_URL=https://<backend>.onrender.com/api/v1`. `client/vercel.json` rewrite mọi đường dẫn về `index.html`.
* **Backend (Render, 1 web service):** Root Directory `server`, dùng `server/Dockerfile` (gộp 7 service, `server/deploy/start.sh`; chỉ Gateway mở ra ngoài). `docker-compose.yml` và Dockerfile từng service chỉ dùng cho local. Thêm service hoặc biến môi trường mới thì phải cập nhật cả `start.sh`.
* **Database (Neon):** 5 database trong một project, `DB_SSLMODE=require`, kết nối thẳng (không pooler).
* **Ảnh:** có `CLOUDINARY_URL` thì Media Service lưu lên Cloudinary (thư mục `streetvibe`), không có thì lưu đĩa. Product Service chỉ tải ảnh Cloudinary thuộc đúng cloud và thư mục này khi AI duyệt (`shared/cloudinary`).
* **Chuyển dữ liệu:** `python server/deploy/migrate_to_cloud.py [--check|--overwrite|--env-only]`, đọc `server/.env.deploy`, sinh `server/.env.render` (cả hai không commit).
* **Webhook payOS:** trên Render tự đăng ký theo `RENDER_EXTERNAL_URL`. Kênh payOS chỉ có một webhook, nên sau khi deploy phải bỏ `PAYOS_WEBHOOK_URL` và `COMPOSE_PROFILES` trong `server/.env` ở local, nếu không local sẽ ghi đè.

