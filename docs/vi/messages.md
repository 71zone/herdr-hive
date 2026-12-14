---
title: Thông báo
description: Ý nghĩa của từng thông báo từ hive và cách xử lý.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Thông báo

Keeper gửi thông báo đến tab của queen. Mỗi thông báo bắt đầu bằng `[hive]`. Queen thường tự xử lý. Bạn đọc để biết tiến độ. Một số thông báo cũng xuất hiện trên màn hình với tiền tố `hive:`.

Trong danh sách này, `#N` là số cell và `BEE` là tên bee.

- **`[hive] cell #N done (BEE): ...`**: bee hoàn tất cell và keeper chấp nhận commit. Queen xem xét rồi tích hợp phần được chấp nhận.
- **`[hive] cell #N blocked (BEE): ...`**: cell dừng. Nội dung cho biết lý do. Hỏi queen cách xử lý.
- **`[hive] cell #N comb_behind (BEE): ...`**: comb chưa có commit mới nhất của main và hive không thể cập nhật. Queen xử lý công việc cũ của bee.
- **`[hive] digest: N notices (...)`**: keeper gộp nhiều thông báo gần nhau thành một. Mỗi dòng vẫn là một thông báo riêng.
- **`[hive] cell #N (BEE) has run ...`**: cell chạy lâu hơn bình thường. Nhờ queen xem bee.
- **`[hive] bee BEE stalled on cell #N ...`**: màn hình bee không đổi trong 10 phút. Queen kiểm tra bee và nhắn bee.
- **`[hive] queen watch (warm): ...`**: queen đã gọi công cụ 6 lần liên tiếp mà chưa giao cell. Queen cần giao việc cho bee.
- **`[hive] queen watch (burnt): ...`**: queen gọi công cụ 21 lần mà chưa giao cell. Keeper ngắt queen và nhắc cô ấy giao phần việc còn lại. Xem [Theo dõi queen](queen-watch.md).
- **`[hive] schedule #N: ...`**: lịch do bạn hoặc queen đặt đã gửi thông báo. Làm theo nội dung đó.
- **`[hive] bee BEE asks (cell #N): ...`**: bee đang chờ trả lời. Queen trả lời hoặc hỏi bạn.
- **`[hive] bee BEE used 80% of its daily budget ...`**: bee gần đạt ngân sách ngày. Chưa cần hành động.
- **`[hive] cell #N (BEE) held: ...`**: bee đã dùng hết ngân sách ngày. Cell mới chờ đến nửa đêm. Hỏi queen nếu cần xử lý sớm.
- **`[hive] bee BEE finished cell #N. Decide before its next cell: ...`**: queen cần chọn giữ, rút gọn hoặc xóa ngữ cảnh bee.
- **`[hive] swarm: ...`**: bee hết quota và cell được chuyển sang bee dự phòng. Thường không cần xử lý.
- **`[hive] signal: ...`**: bee hoặc queen đã gửi ghi chú. Đọc ghi chú.

## Thông báo trên máy

- `hive: cell #N blocked`: giống thông báo cell bị chặn.
- `hive: bee BEE is waiting for an answer`: bee đang chờ câu trả lời.
- `hive: decision waiting`: queen cần bạn quyết định. Trả lời queen trong cuộc trò chuyện.

Tiếp theo: [Khi có sự cố](when-things-go-wrong.md).