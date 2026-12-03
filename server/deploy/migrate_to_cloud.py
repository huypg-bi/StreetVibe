"""Chuyển dữ liệu StreetVibe từ Docker local lên Neon (database) và Cloudinary (ảnh).

Chạy từ thư mục gốc dự án:
    python server/deploy/migrate_to_cloud.py --check      # chỉ kiểm tra kết nối, không thay đổi gì
    python server/deploy/migrate_to_cloud.py              # chuyển dữ liệu
    python server/deploy/migrate_to_cloud.py --overwrite  # chuyển lại, XÓA dữ liệu đang có trên Neon
    python server/deploy/migrate_to_cloud.py --env-only   # chỉ tạo lại server/.env.render

Database và ảnh ở máy local chỉ được đọc, không bị sửa.
"""
import base64
import hashlib
import json
import os
import re
import secrets
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

SERVER = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
UPLOADS = os.path.join(SERVER, "services", "media-service", "uploads")
CONTAINER = os.environ.get("LOCAL_PG_CONTAINER", "streetvibe-postgres")
API_BASE = os.environ.get("CLOUDINARY_API_BASE", "https://api.cloudinary.com")
DATABASES = ["auth_db", "product_db", "customer_db", "payment_db", "ai_db"]
LOCAL_IMAGE = re.compile(r"http://(?:localhost|127\.0\.0\.1):8080/uploads/([A-Za-z0-9][A-Za-z0-9._-]*[A-Za-z0-9])")


def fail(message):
    print("LỖI: " + message)
    sys.exit(1)


def read_env(path):
    values = {}
    if os.path.exists(path):
        with open(path, encoding="utf-8-sig") as handle:
            for line in handle:
                match = re.match(r"\s*([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$", line.rstrip("\r\n"))
                if match:
                    values[match.group(1)] = match.group(2).strip().strip("\"'")
    return values


# ---------------------------------------------------------------- Postgres
class Neon:
    def __init__(self, url):
        parsed = urllib.parse.urlparse(url)
        if parsed.scheme not in ("postgres", "postgresql") or not parsed.hostname or not parsed.password:
            fail("NEON_DATABASE_URL phải có dạng postgresql://user:password@host/neondb?sslmode=require")
        # Kết nối thẳng (không qua pooler): các service Go dùng prepared statement
        self.host = parsed.hostname.replace("-pooler.", ".")
        self.port = parsed.port or 5432
        self.user = urllib.parse.unquote(parsed.username or "")
        self.password = urllib.parse.unquote(parsed.password)
        self.admin_db = parsed.path.lstrip("/") or "neondb"
        self.sslmode = dict(urllib.parse.parse_qsl(parsed.query)).get("sslmode", "require")

    def psql(self, database, *args, data=None):
        conninfo = f"host={self.host} port={self.port} user={self.user} dbname={database} sslmode={self.sslmode} connect_timeout=30"
        # Mật khẩu truyền qua biến môi trường, không nằm trên dòng lệnh
        command = ["docker", "exec", "-i", "-e", "PGPASSWORD", CONTAINER, "psql", conninfo, "-v", "ON_ERROR_STOP=1", "-q", *args]
        result = subprocess.run(command, input=data, capture_output=True, env=dict(os.environ, PGPASSWORD=self.password))
        if result.returncode:
            fail(f"Neon ({database}): " + result.stderr.decode("utf-8", "replace").strip()[-800:])
        return result.stdout.decode("utf-8", "replace")

    def query(self, database, sql):
        return [line for line in self.psql(database, "-At", "-c", sql).splitlines() if line]


def local(*args):
    result = subprocess.run(["docker", "exec", CONTAINER, *args], capture_output=True)
    if result.returncode:
        fail("Postgres local: " + result.stderr.decode("utf-8", "replace").strip()[-800:])
    return result.stdout


TABLES = "SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY 1"


def row_counts(run_query, database):
    tables = run_query(database, TABLES)
    if not tables:
        return {}
    sql = " UNION ALL ".join(f"SELECT '{t}=' || count(*) FROM public.\"{t}\"" for t in tables)
    return dict(line.rsplit("=", 1) for line in run_query(database, sql))


def local_query(database, sql):
    output = local("psql", "-U", "postgres", "-d", database, "-At", "-c", sql).decode("utf-8")
    return [line for line in output.splitlines() if line]


# ---------------------------------------------------------------- Cloudinary
class Cloudinary:
    def __init__(self, url, folder):
        parsed = urllib.parse.urlparse(url)
        if parsed.scheme != "cloudinary" or not parsed.username or not parsed.password or not parsed.hostname or "*" in url or "<" in url:
            fail("CLOUDINARY_URL phải có dạng cloudinary://<api_key>:<api_secret>@<cloud_name> (thay đủ ba phần)")
        self.cloud = parsed.netloc.rsplit("@", 1)[1]
        self.key, self.secret = parsed.username, parsed.password
        self.folder = folder or "streetvibe"

    def call(self, request):
        try:
            with urllib.request.urlopen(request, timeout=90) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            fail(f"Cloudinary trả mã {error.code}: " + error.read().decode("utf-8", "replace")[:300])
        except urllib.error.URLError as error:
            fail(f"Không kết nối được Cloudinary: {error.reason}")

    def ping(self):
        token = base64.b64encode(f"{self.key}:{self.secret}".encode()).decode()
        self.call(urllib.request.Request(f"{API_BASE}/v1_1/{self.cloud}/ping", headers={"Authorization": "Basic " + token}))

    def upload(self, path):
        name = os.path.basename(path)
        params = {"asset_folder": self.folder, "public_id": f"{self.folder}/{os.path.splitext(name)[0]}", "timestamp": str(int(time.time()))}
        signed = "&".join(f"{k}={params[k]}" for k in sorted(params))
        fields = dict(params, api_key=self.key, signature=hashlib.sha1((signed + self.secret).encode()).hexdigest())
        boundary = uuid.uuid4().hex
        body = b"".join(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode() for k, v in fields.items())
        with open(path, "rb") as handle:
            body += f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\nContent-Type: application/octet-stream\r\n\r\n'.encode()
            body += handle.read() + f"\r\n--{boundary}--\r\n".encode()
        request = urllib.request.Request(f"{API_BASE}/v1_1/{self.cloud}/image/upload", data=body,
                                         headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})
        return self.call(request)["secure_url"]


# ---------------------------------------------------------------- biến môi trường cho Render
def write_render_env(neon, deploy):
    path = os.path.join(SERVER, ".env.render")
    base, previous = read_env(os.path.join(SERVER, ".env")), read_env(path)
    frontend = deploy.get("FRONTEND_URL", "").rstrip("/")
    values = {
        "ENV": "production",
        "JWT_SECRET": previous.get("JWT_SECRET") or secrets.token_hex(48),
        "DB_HOST": neon.host, "DB_PORT": str(neon.port), "DB_USER": neon.user, "DB_PASSWORD": neon.password,
        "DB_SSLMODE": neon.sslmode,
        "CLOUDINARY_URL": deploy.get("CLOUDINARY_URL", ""),
        "CLOUDINARY_FOLDER": deploy.get("CLOUDINARY_FOLDER", ""),
        "GROQ_API_KEY": base.get("GROQ_API_KEY", ""), "GROQ_MODEL": base.get("GROQ_MODEL", ""),
        "PAYOS_CLIENT_ID": base.get("PAYOS_CLIENT_ID", ""), "PAYOS_API_KEY": base.get("PAYOS_API_KEY", ""),
        "PAYOS_CHECKSUM_KEY": base.get("PAYOS_CHECKSUM_KEY", ""),
        "FRONTEND_URL": frontend, "ALLOWED_ORIGINS": frontend,
    }
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("".join(f"{key}={value}\n" for key, value in values.items() if value))
    print(f"\nĐã tạo {path}")
    print("  Trên Render: Environment > Add from .env > dán nội dung file này. Không commit, không gửi vào chat.")
    if not frontend:
        print("  Chưa có FRONTEND_URL: sau khi có địa chỉ Vercel, điền vào server/.env.deploy rồi chạy lại với --env-only.")


def main():
    args = set(sys.argv[1:])
    unknown = args - {"--check", "--overwrite", "--env-only"}
    if unknown:
        fail("tham số không hỗ trợ: " + " ".join(unknown))
    deploy = read_env(os.path.join(SERVER, ".env.deploy"))
    if not deploy.get("NEON_DATABASE_URL") or not deploy.get("CLOUDINARY_URL"):
        fail("điền NEON_DATABASE_URL và CLOUDINARY_URL vào server/.env.deploy (mẫu: server/deploy/env.deploy.example)")
    neon = Neon(deploy["NEON_DATABASE_URL"])
    cloud = Cloudinary(deploy["CLOUDINARY_URL"], deploy.get("CLOUDINARY_FOLDER", ""))

    if "--env-only" in args:
        write_render_env(neon, deploy)
        return

    print("== kiểm tra kết nối ==")
    version = neon.query(neon.admin_db, "SHOW server_version")[0]
    print(f"  Neon OK (PostgreSQL {version}, {neon.host})")
    cloud.ping()
    print(f"  Cloudinary OK (cloud {cloud.cloud}, thư mục {cloud.folder})")
    existing = set(neon.query(neon.admin_db, "SELECT datname FROM pg_database"))
    filled = [db for db in DATABASES if db in existing and neon.query(db, TABLES)]
    if "--check" in args:
        print("  Database trên Neon đã có dữ liệu: " + (", ".join(filled) or "chưa có"))
        return
    if filled and "--overwrite" not in args:
        fail("Neon đã có dữ liệu ở: " + ", ".join(filled) + ". Muốn xóa và chuyển lại thì thêm --overwrite")

    print("== đọc database local ==")
    dumps = {db: local("pg_dump", "-U", "postgres", "--no-owner", "--no-privileges", db).decode("utf-8") for db in DATABASES}
    names = sorted({name for text in dumps.values() for name in LOCAL_IMAGE.findall(text)})
    print(f"  {len(names)} ảnh đang được dữ liệu sử dụng")

    print("== đẩy ảnh lên Cloudinary ==")
    urls, missing = {}, []
    for index, name in enumerate(names, 1):
        path = os.path.join(UPLOADS, name)
        if not os.path.isfile(path):
            missing.append(name)
            continue
        urls[name] = cloud.upload(path)
        print(f"  [{index}/{len(names)}] {name}")
    if missing:
        print("  CẢNH BÁO: không tìm thấy file (giữ nguyên link cũ): " + ", ".join(missing))

    print("== ghi database lên Neon ==")
    for db in DATABASES:
        text = LOCAL_IMAGE.sub(lambda match: urls.get(match.group(1), match.group(0)), dumps[db])
        if db in existing:
            neon.psql(neon.admin_db, "-c", f'DROP DATABASE "{db}" WITH (FORCE)')
        neon.psql(neon.admin_db, "-c", f'CREATE DATABASE "{db}"')
        neon.psql(db, "--single-transaction", "-f", "-", data=text.encode("utf-8"))
        before, after = row_counts(local_query, db), row_counts(neon.query, db)
        if before != after:
            fail(f"{db}: số dòng không khớp. local={before} neon={after}")
        print(f"  {db}: {len(after)} bảng, {sum(map(int, after.values()))} dòng, khớp với local")

    write_render_env(neon, deploy)
    print("\nXONG.")


if __name__ == "__main__":
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8", errors="replace")
    main()
