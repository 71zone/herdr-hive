---
title: Theo dõi queen
description: Vì sao keeper nhắc queen khi cô ấy tự làm quá nhiều.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Theo dõi queen

Queen cần lập kế hoạch và giao việc cho bee, không tự làm phần việc đó. Queen watch là cơ chế keeper giúp queen tuân theo nguyên tắc này.

## Cách hoạt động

Keeper đếm số lần gọi công cụ liên tiếp của queen mà chưa tạo cell. Một lần gọi công cụ là một hành động của agent, như đọc tệp hoặc chạy lệnh.

- **Warm**: sau 6 lần gọi liên tiếp, keeper nhắc queen giao việc cho bee.
- **Burnt**: sau 21 lần gọi, keeper nhấn Escape để ngắt queen và yêu cầu giao phần việc còn lại cho bee.

Mỗi thông báo nêu tên bee đang rảnh. Mỗi mức chỉ báo một lần trong mỗi chuỗi gọi và cách nhau ít nhất 5 phút.

## Vì sao cần cơ chế này

Việc queen tự làm dùng ngữ cảnh và quota của cô ấy. Ngữ cảnh dài khiến các bước sau chậm hơn và kém chính xác. Bee làm việc trong comb riêng và tạo một commit để keeper kiểm tra.

## Queen làm gì

Queen tạo cell bằng `hive cell add` rồi chờ thông báo hoàn tất. Bạn không cần chạy lệnh này.

## Điều gì đặt lại bộ đếm

- Lệnh của quy trình cell, như `hive cell`, `hive tell`, `hive answer`, `hive keep`, `hive compact`, `hive reset`, `hive signal` hoặc `hive schedule`.
- Tin nhắn bạn gửi queen.

Thông báo từ keeper không đặt lại bộ đếm. Các thao tác `wait`, `todo`, `retain`, `recall` và `reflect` không được tính.

## Nới mức giới hạn

Yêu cầu queen thay đổi `guards.queen_watch` trong `hive.yaml`:

```yaml
guards:
  queen_watch:
    warm_after: 10
    burnt_after: 40
    burnt_action: notify
```

`mode: log` chỉ ghi sự kiện, không gửi thông báo. `mode: off` tắt theo dõi queen.

Queen có thể chạy `hive config check` để kiểm tra thay đổi. `hive doctor` hiển thị cấu hình và bộ đếm hiện tại.

## Câu hỏi thường gặp

- **Keeper ngắt queen thì có mất việc không?** Không. Phiên, tệp và cell vẫn còn nguyên.
- **Theo dõi cả bee không?** Không. Chỉ theo dõi queen.
- **Có hoạt động với mọi harness không?** Không. Chỉ hoạt động với queen chạy `omp`.
- **Thông báo có thể xuất hiện lại không?** Có, khi chuỗi gọi mới bắt đầu và đã cách lần trước ít nhất 5 phút.
- **Keeper có gửi nội dung queen viết không?** Không. Thông báo chỉ có số đếm và tên bee.

Tiếp theo: [Khi có sự cố](when-things-go-wrong.md).