---
title: hive
description: Hướng dẫn sử dụng hive và tài liệu kỹ thuật.
layout: home
hero:
  name: hive
  text: Trò chuyện với một queen. Cả nhóm cùng làm.
  tagline: Bạn trao đổi với một queen (agent điều phối). Cô ấy chia mục tiêu thành các cell (đơn vị công việc) và giao cho các bee (agent làm việc), mỗi bee có một comb (bản làm việc riêng). Mỗi cell hoàn tất bằng đúng một commit.
  actions:
    - theme: brand
      text: Bắt đầu
      link: /vi/get-started
    - theme: alt
      text: Hive là gì
      link: /vi/what-is-hive
features:
  - title: Chỉ cần trao đổi với queen
    details: Bạn nêu mục tiêu và trả lời câu hỏi trong một cuộc trò chuyện, bằng ngôn ngữ của mình. Queen lập kế hoạch, chọn bee và báo tiến độ.
  - title: Mỗi cell kết thúc bằng một commit
    details: Một cell chỉ hoàn tất khi bee tạo đúng một commit và working tree sạch. Queen xem xét và tích hợp phần được chấp nhận. Bạn có thể kiểm tra kết quả.
  - title: Các bee làm việc riêng biệt
    details: Mỗi bee lập trình trong comb riêng, tức git worktree trên nhánh riêng. Bee không ghi đè tệp của bee khác. Lệnh git push bị chặn trong tab của bee.
  - title: Keeper theo dõi tiến độ
    details: Một keeper (tiến trình nền) nhắc bee khi bị khựng, chặn cell không tiến triển và chuyển việc cho bee dự phòng khi hết quota.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

## Ý tưởng trong một phút

Một agent lập trình hiệu quả nhất khi nhận việc nhỏ và rõ ràng. Mục tiêu mơ hồ hoặc quá nhiều việc cùng lúc dễ khiến agent đi chệch hướng.

Hive biến cách làm đó thành quy trình. Bạn trò chuyện với một phiên agent, queen. Cô ấy chia mục tiêu thành các cell rồi giao cho bee chạy trong tab [Herdr](https://herdr.dev) riêng. Keeper khởi chạy từng cell, kiểm tra commit và báo kết quả cho queen.

Một ngày làm việc có thể diễn ra như sau:

> **Bạn:** Trang hóa đơn đang hiện ngày là 14/12/26. Hãy đổi thành 2026-12-14 ở mọi nơi và thêm bài kiểm thử.
>
> **Queen:** Có hai cell: #14 cho `dev` đổi định dạng ngày và thêm kiểm thử; #15 cho `writer` cập nhật ảnh hướng dẫn sau khi #14 xong.

Sau đó queen báo cả hai cell đã hoàn tất và cho bạn biết các commit.

## Đọc tiếp

1. [Hive là gì](what-is-hive.md): queen, bee và keeper phối hợp ra sao.
2. [Bắt đầu](get-started.md): những gì cần chuẩn bị và giờ đầu tiên với queen.
3. [Công việc hằng ngày](day-to-day.md): một ngày làm việc bình thường.
4. [Chi phí và hạn mức](cost-and-quota.md): cách giảm chi phí khi trao đổi với queen.

Khi có điều lạ, xem [Thông báo](messages.md) và [Khi có sự cố](when-things-go-wrong.md). Tra cứu thuật ngữ trong [bảng thuật ngữ](glossary.md).

[Tài liệu kỹ thuật](../tech/index.md) hiện chỉ có bằng tiếng Anh. Dùng trang này khi muốn thay đổi hoặc mở rộng hive.