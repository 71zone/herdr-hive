---
title: Khi có sự cố
description: Tám vấn đề thường gặp và cách xử lý.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Khi có sự cố

Trước tiên, hãy nhờ queen chạy `hive doctor`. Lệnh này liệt kê từng vấn đề và cách sửa. `hive doctor --fix` chỉ áp dụng các cách sửa an toàn.

## Bee rảnh quá lâu

- **Dấu hiệu**: `hive status` báo bee rảnh nhưng cell vẫn đang chạy.
- **Ý nghĩa**: bee dừng trước khi tạo commit. Keeper nhắc hai lần rồi chặn cell. Nếu cell đã chạy quá 30 phút, keeper chặn ngay.
- **Cách xử lý**: nhờ queen đọc bee bằng `hive read BEE --plain`, rồi nhắn bee bằng `hive tell`.

## Cell bị chặn

- **Dấu hiệu**: có thông báo `blocked` hoặc trạng thái `blocked` trong `hive cell list`.
- **Ý nghĩa**: keeper dừng cell. `hive cell show ID` nêu lý do.
- **Cách xử lý**: nhờ queen sửa nguyên nhân rồi chạy `hive cell resume ID`. Để đóng cell, dùng `hive cell done ID` hoặc `hive cell cancel ID`.

## Comb bị tụt lại

- **Dấu hiệu**: có thông báo `comb_behind`.
- **Ý nghĩa**: main có commit mới nhưng hive không thể cập nhật comb vì comb chứa thay đổi chưa có trên main.
- **Cách xử lý**: nhờ queen nhập hoặc bỏ phần việc cũ của bee rồi chạy `hive comb sync BEE`.

## Queen bị ngắt

- **Dấu hiệu**: queen dừng và có thông báo `queen watch (burnt)`.
- **Ý nghĩa**: queen gọi công cụ 21 lần liên tiếp mà chưa tạo cell. Không mất việc.
- **Cách xử lý**: để queen giao việc cho bee. Xem [Theo dõi queen](queen-watch.md) để nới giới hạn.

## Bee chạy sai model

- **Dấu hiệu**: `hive bee list`, `hive status` hoặc `hive doctor` báo model của bee khác với model trong `hive.yaml`.
- **Ý nghĩa**: phiên bee dùng model không khớp cấu hình. Sau khi reset, keeper áp dụng model trong `hive.yaml`.
- **Cách xử lý**: nhờ queen chạy `hive bee sync BEE`. Lệnh này khởi động lại bee rảnh với model đúng. Bee đang làm việc sẽ không bị dừng.

## Cần cập nhật hive

- **Dấu hiệu**: `hive status` hoặc `hive up` báo có phiên bản mới.
- **Ý nghĩa**: bản keeper đang chạy vẫn là bản cũ sau khi cập nhật tệp thực thi.
- **Cách xử lý**: nhờ queen cập nhật `hive`, chờ cell hoàn tất rồi chạy `hive down`. Sau đó queen chạy `hive adopt` và `hive up` để khởi động lại keeper và bee. Cuối cùng, queen chạy `hive doctor` để kiểm tra skill.

## Keeper không chạy

- **Dấu hiệu**: cell nằm ở trạng thái `todo` và không có thông báo. `hive status`, `hive cell add`, `hive cell list` và `hive doctor` báo keeper không chạy. Queen `omp` có extension của hive cũng có thể nhận `[hive] the keeper stopped`.
- **Ý nghĩa**: tiến trình nền đã dừng.
- **Cách xử lý**: queen chạy `hive doctor --fix` hoặc `hive up --keeper-only`. Cả hai chỉ khởi động keeper. `hive up` còn khởi động mọi bee không dormant.

## Máy chậm vì nhiều việc nặng

- **Dấu hiệu**: máy chậm khi bee đang build hoặc chạy kiểm thử.
- **Ý nghĩa**: nhiều bee cùng build và kiểm thử.
- **Cách xử lý**:
  - Yêu cầu bee chỉ chạy kiểm thử liên quan đến mã chúng thay đổi. Ghi quy tắc này trong `.hive/specs/_common.md`; hive thêm tệp vào mỗi cell.
  - Dùng ít bee hơn. Queen có thể đặt `hive bee set BEE dormant=true` để bee không tự khởi động lần tới.

Tiếp theo: [Thông báo](messages.md).