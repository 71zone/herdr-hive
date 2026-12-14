---
title: Hive là gì
description: Cách queen, bee, comb và keeper phối hợp.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Hive là gì

Hive giúp bạn điều phối nhiều agent lập trình trong một dự án mà chỉ cần trò chuyện với một agent. Đây là chương trình dòng lệnh nhỏ, tên `hive`, điều khiển các agent trong những tab [Herdr](https://herdr.dev).

## Cách hoạt động

Bạn mở một phiên agent bình thường trong dự án rồi nâng phiên đó thành **queen** (agent điều phối). Từ đó, queen lập kế hoạch, giao việc và báo kết quả. Cô ấy không tự viết mã.

Mỗi việc bạn giao trở thành một **cell** (đơn vị công việc): một thay đổi nhỏ, rõ ràng, có tiêu đề và mô tả ngắn. Các agent làm cell là **bee** (agent làm việc). Mỗi bee là một phiên riêng trong tab Herdr riêng. Queen quyết định bee nào nhận cell nào.

Bee viết mã trong **comb** (bản làm việc riêng): một git worktree của dự án trên nhánh riêng. Hai bee có thể sửa cùng tệp mà không thấy thay đổi dở dang của nhau. Chúng cũng không đụng đến checkout bạn đang dùng.

**Keeper** (tiến trình nền) do `hive` khởi chạy. Keeper giao cell cho bee, kiểm tra kết quả và báo queen khi cell hoàn tất hoặc bị kẹt. Keeper cũng nhắc bee bị dừng giữa chừng, chặn cell không tiến triển và phát hiện khi model hết quota. Keeper còn nhắc queen giao việc thay vì tự làm. Nhờ vậy queen tập trung điều phối, còn bạn quyết định cần xây dựng gì.

Mỗi cell hoàn tất phải có **đúng một commit**. Keeper kiểm tra số commit. Không có commit hoặc có ba commit thì cell chưa xong, bee phải sửa lại. Mỗi thay đổi vì thế nằm gọn trong một phần riêng để bạn đọc, kiểm thử hoặc hoàn tác.

```mermaid
flowchart TD
  you([Bạn]) -->|trò chuyện bằng ngôn ngữ của bạn| queen[Queen]
  keeper[Keeper] -.->|nhắc nhở và báo cáo| queen
  queen -->|cell| beeA[Bee A trong comb A]
  queen -->|cell| beeB[Bee B trong comb B]
  keeper -.->|theo dõi| beeA
  keeper -.->|theo dõi| beeB
  beeA -->|một commit| integration([Queen tích hợp vào main])
  beeB -->|một commit| integration
```

## Từ mục tiêu đến kết quả

Giả sử hive có hai bee: `dev` viết mã, còn `writer` soạn tài liệu. Mỗi bee có comb riêng.

> **Bạn:** Khách hàng muốn tải hóa đơn dưới dạng CSV. Thêm nút tải xuống vào danh sách hóa đơn và viết tài liệu.
>
> **Queen:** Tôi sẽ chia thành ba cell:
> - #21 cho `dev`: thêm endpoint xuất CSV cùng bài kiểm thử.
> - #22 cho `dev`, sau #21: thêm nút tải xuống vào danh sách hóa đơn.
> - #23 cho `writer`, sau #22: thêm mục “Xuất CSV” vào hướng dẫn.
>
> Bắt đầu nhé.

Queen tạo từng cell bằng `hive cell add`. Keeper giao #21 cho `dev` ngay. #22 và #23 chờ các cell phụ thuộc hoàn tất.

Khi `dev` xong #21, keeper kiểm tra comb có đúng một commit mới và không còn thay đổi chưa commit. Sau đó keeper báo queen:

```text
[hive] cell #21 done (dev): 4f1c2ab feat: add csv export endpoint
```

Queen báo lại cho bạn bằng lời dễ hiểu rồi cell tiếp theo bắt đầu. Nếu `dev` vướng câu hỏi như “CSV dùng dấu phẩy hay dấu chấm phẩy?”, keeper phát hiện bee đang chờ và báo queen. Queen trả lời dựa trên dự án hoặc hỏi bạn.

Cuối cùng, bạn có ba commit trên hai nhánh, mỗi cell một commit. Queen xem xét và tích hợp phần được chấp nhận vào main. Bạn quyết định cần xây dựng gì và có thể kiểm tra từng kết quả. Hive không tự push thay bee.

## Hive bắt buộc điều gì và chỉ yêu cầu điều gì

Một số quy tắc được chương trình thực thi:

- Cell chỉ hoàn tất khi có đúng một commit mới và working tree sạch. Cell được đánh dấu “no commit”, như kiểm tra chỉ tạo báo cáo, là ngoại lệ.
- Tab của mọi bee đều bị chặn lệnh `git push`.
- Khi bee đình trệ, keeper nhắc hai lần rồi chặn cell và báo queen.

Các quy tắc khác chỉ là chỉ dẫn trong yêu cầu của bee: ở trong comb, không đụng đến bí mật và không triển khai. Agent mặc định không hiện lời nhắc quyền, vì vậy chỉ dùng hive trong dự án bạn tin cậy.

Bee không có comb sẽ làm việc trong checkout thật của bạn. Hive chỉ chạy một cell mỗi lần ở đó và cảnh báo queen. Hãy cấp comb cho mọi bee viết mã.

## Tiếp theo

- [Bắt đầu](get-started.md) để thiết lập hive.
- [Công việc hằng ngày](day-to-day.md) để xem một ngày làm việc diễn ra thế nào.
- Tra cứu [Thuật ngữ](glossary.md) khi cần.