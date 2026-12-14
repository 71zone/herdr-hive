---
title: Bắt đầu
description: Chuẩn bị, cài hive và bắt đầu làm việc với queen.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Bắt đầu

Trang này giúp bạn khởi động hive với queen và hai bee, rồi giao mục tiêu đầu tiên. Hãy dành khoảng mười lăm phút. Phần lớn thời gian là trả lời câu hỏi của queen.

## Bạn cần gì

- **macOS hoặc Linux**, dùng arm64 hoặc amd64.
- **[Herdr](https://herdr.dev)**, ứng dụng terminal chạy mỗi agent trong một tab riêng. Hive cần Herdr để khởi chạy, đọc và nhắc agent. Queen cũng phải chạy trong Herdr.
- **git** và một dự án git có ít nhất một commit. Bee làm việc trong git worktree, nên cần commit làm điểm bắt đầu.
- **Harness agent, nên dùng `omp`**. Harness là chương trình chạy phiên agent. Hive hỗ trợ `omp` và `agy` (Antigravity CLI), nhưng hoạt động tốt nhất với `omp`. Một số tính năng bị giới hạn với `agy`:
  - Queen watch chỉ theo dõi queen chạy `omp`.
  - Hive chỉ đọc được model thực tế của bee từ phiên `omp`. Với `agy`, hive dùng model đã khởi chạy và không nhận ra bee tự đổi model.
  - Chỉ `omp` hỗ trợ xem câu trả lời cuối của bee bằng `hive read BEE --last-message` và đặt mức suy nghĩ bằng `--thinking`.
- **Quota từ nhà cung cấp model**. Mỗi bee là một phiên agent đầy đủ và dùng quota trong gói của bạn. Xem [Chi phí và hạn mức](cost-and-quota.md) để giảm mức dùng.

Một cấu hình thường gặp là queen và các bee dùng `omp`, cùng một bee `agy` dự phòng ở trạng thái ngủ.

## Cài hive

Chạy lệnh này một lần trong terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
```

Lệnh cài `hive` vào `~/.local/bin` và cài skill hive cho `omp`. Skill hướng dẫn phiên agent làm queen. Bạn không cần học lệnh `hive`; queen chạy chúng.

## Nâng phiên thành queen

1. Mở Herdr và khởi chạy phiên `omp` trong thư mục dự án. Chọn model mạnh vì queen lập kế hoạch và giữ nguyên model đã khởi chạy.
2. Nói với agent: **“hãy biến phiên này thành queen”**.

Queen kiểm tra Herdr và tìm `hive`, rồi thiết lập dự án. Cô ấy tạo `hive.yaml` mô tả hive và thư mục `.hive/` để queen và bee dùng chung cho đặc tả, báo cáo và ghi chú. Cô ấy thêm `.hive/` vào `.gitignore`; bạn sẽ thấy thay đổi nhỏ đó trong git.

## Chọn bee

Queen sẽ hỏi vài câu, thường trong một hoặc hai biểu mẫu có sẵn gợi ý:

> **Queen:** Dự án này cần những bee nào?
>
> **Bạn:** Một bee viết mã, một bee viết tài liệu. Cả hai dùng omp. Thêm một bee agy dự phòng cho bee lập trình nếu omp hết quota.
>
> **Queen:** Kế hoạch:
> - `dev`: omp, comb riêng, dự phòng là `dev-backup`.
> - `writer`: omp, comb riêng.
> - `dev-backup`: agy, comb riêng, ngủ cho đến khi `dev` hết quota.
>
> Bạn muốn bật forage, chế độ tự quyết các việc nhỏ có thể hoàn tác, không?
>
> **Bạn:** Chưa bật.

Queen ghi cấu hình vào `hive.yaml`, kiểm tra rồi khởi động hive. Herdr mở tab cho từng bee không ngủ. Queen hiển thị trạng thái và nhánh của từng bee.

Hãy cân nhắc các lựa chọn:

- **Có comb hay không.** Cấp comb cho mọi bee viết mã. Bee không có comb làm việc trong checkout của bạn. Mỗi lần chỉ chạy được một cell ở đó.
- **Dự phòng dùng harness khác.** Khi nhà cung cấp báo hết quota, keeper chuyển cell đang mở cho bee dự phòng, tiếp tục từ commit gần nhất. Nếu hai bee cùng dùng một nhà cung cấp, cả hai có thể cùng hết quota.
- **Ngủ.** Bee ngủ không chạy cho đến khi cần, nên không tốn quota.

## Mục tiêu đầu tiên

Hãy nói điều bạn muốn bằng lời của mình:

> **Bạn:** Trang hóa đơn đang hiện ngày như 12/14/26. Hãy đổi thành 2026-12-14 và thêm kiểm thử.
>
> **Queen:** Tôi giao một cell cho `dev`: đổi định dạng ngày trên trang hóa đơn và thêm kiểm thử. Mã #1.

Bạn có thể mở tab `dev` để xem bee đọc tệp, chạy kiểm thử và tạo commit. Bạn không cần theo dõi. Khi xong, keeper báo queen rồi cô ấy báo bạn:

> **Queen:** #1 đã xong. `dev` tạo một commit `fix: show invoice dates as YYYY-MM-DD` trên nhánh `hive/dev-20261214-101500`. Kiểm thử đã đạt. Bạn muốn xem kết quả hay giao việc tiếp theo?

Queen xem xét và tích hợp commit vào main. Bạn có thể kiểm tra kết quả và chọn mục tiêu tiếp theo. Chưa có gì được push.

## Nếu hive không khởi động

Hỏi queen: “Có gì đó không ổn. Bạn kiểm tra giúp tôi nhé?” Cô ấy chạy `hive doctor`, xem lỗi và áp dụng cách sửa an toàn. Xem thêm [Khi có sự cố](when-things-go-wrong.md).

## Chỉnh sửa thủ công

Nếu muốn tự quản lý cấu hình, `hive.yaml` lưu queen, bee và các tùy chọn:

```yaml
repo: .
bees:
  dev:
    harness: omp
    comb: true
  writer:
    harness: omp
    comb: true
```

Queen có thể tạo và kiểm tra tệp này giúp bạn. Xem [Ngày thường](day-to-day.md) tiếp theo.