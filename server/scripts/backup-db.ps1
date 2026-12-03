# Sao luu toan bo database cua StreetVibe ra server/backups/<ngay-gio>/ (khong commit len git).
# Chay: powershell -ExecutionPolicy Bypass -File server\scripts\backup-db.ps1
# Khoi phuc mot DB: docker cp <file>.dump streetvibe-postgres:/tmp/r.dump
#                   docker exec streetvibe-postgres pg_restore -U postgres -d <ten_db> --clean --if-exists /tmp/r.dump
$ErrorActionPreference = "Stop"
$container = "streetvibe-postgres"
$target = Join-Path (Split-Path $PSScriptRoot -Parent) ("backups\" + (Get-Date -Format "yyyyMMdd-HHmmss"))
New-Item -ItemType Directory -Force $target | Out-Null

foreach ($db in "auth_db", "product_db", "customer_db", "payment_db", "ai_db") {
    # Dump trong container roi copy ra, de PowerShell khong doi ma hoa du lieu nhi phan
    docker exec $container pg_dump -U postgres -Fc -f "/tmp/$db.dump" $db
    if ($LASTEXITCODE -ne 0) { throw "Sao luu $db that bai" }
    docker cp "${container}:/tmp/$db.dump" (Join-Path $target "$db.dump") | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Khong copy duoc ban sao luu $db" }
    docker exec $container rm "/tmp/$db.dump"
}
Write-Host "Da sao luu vao $target"
