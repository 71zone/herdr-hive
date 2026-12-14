---
title: Công việc hằng ngày
description: Làm việc với hive mỗi ngày bằng cách trò chuyện với queen.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Công việc hằng ngày

Mỗi ngày, bạn chỉ cần trò chuyện với queen bằng ngôn ngữ của mình. Queen chia mục tiêu thành cell rồi giao cho bee. Bee cần trợ giúp sẽ báo queen. Queen là phiên làm việc chính của bạn, nên bạn không cần tự điều phối nhiều. Queen xem xét và tích hợp phần hoàn tất; bạn chọn việc cần làm và có thể kiểm tra kết quả.

## Giao việc

Hãy nói với queen như nói với đồng nghiệp hiểu dự án:

> **Bạn:** Trước khi phát hành: biểu mẫu đăng ký chấp nhận tên trống, nhật ký thay đổi thiếu các bản sửa tuần trước và tôi muốn có thêm người xem lại mã thanh toán.
>
> **Queen:** Ba cell:
> - #31 cho `dev`: từ chối tên trống và thêm kiểm thử.
> - #32 cho `writer`: bổ sung các bản sửa tuần trước vào nhật ký.
> - #33 cho `reviewer`: xem mã thanh toán và viết báo cáo, không cần commit.
>
> Mỗi bee có comb riêng nên cả ba bắt đầu ngay. Tôi sẽ báo khi chúng xong.

Queen viết yêu cầu đủ rõ vì bee không thấy cuộc trò chuyện của bạn. Nếu mục tiêu chưa rõ, cô ấy hỏi trước.

## Khi bee cần trợ giúp

Bee không hỏi trực tiếp bạn. Khi bee dừng để hỏi, keeper báo queen. Queen tự trả lời nếu thông tin có trong dự án. Nếu cần bạn quyết định, queen nêu lựa chọn, ý nghĩa và đề xuất:

> **Queen:** `dev` hỏi cần xử lý tên chỉ có dấu cách thế nào. Có thể từ chối như tên trống, hoặc xóa dấu cách rồi chấp nhận. Tôi đề xuất từ chối vì giống cách trường email hoạt động. Có thể đổi sau.
>
> **Bạn:** Chọn cách từ chối.
>
> **Queen:** Được, `dev` tiếp tục.

Bee cũng có thể tự gửi ghi chú cho queen, chẳng hạn “kiểm thử đã lỗi trên main trước khi tôi sửa”. Queen đọc và quyết định.

Nếu bạn rời bàn, hive có thể hiện thông báo trên máy khi cell bị chặn hoặc đang chờ quyết định.

## Theo dõi bee

Mỗi bee có tab Herdr riêng. Bạn có thể mở tab để xem bee đọc tệp, chạy kiểm thử và commit. Hoặc hỏi queen:

> **Bạn:** `dev` đang làm gì?
>
> **Queen:** Bee đang làm #31. Nó đã sửa bước kiểm tra biểu mẫu và đang chạy kiểm thử đăng ký.

Bạn cũng có thể nhắn trực tiếp trong tab bee. Cell vẫn phải kết thúc bằng đúng một commit, nên giữ yêu cầu bổ sung nhỏ. Nếu cần trao đổi lâu hơn, nhờ queen nói chuyện với bee rồi chuyển lời đáp lại. Quyết định sẽ nằm trong ngữ cảnh của queen.

## Khi có kết quả

Keeper kiểm tra cell trước khi đánh dấu xong: có một commit mới, không còn thay đổi chưa commit và không có lệnh push. Sau đó queen báo:

> **Queen:** #31 đã xong với một commit trên nhánh của `dev`. #32 cũng xong. #33 vẫn đang chạy.

Queen xem xét và tích hợp từng thay đổi được chấp nhận vào main. Bạn có thể kiểm tra kết quả và chọn việc tiếp theo. Việc push vẫn do bạn quyết định; bee không thể push và queen không push nếu bạn chưa yêu cầu.

Khi cell bị kẹt, keeper nhắc bee hai lần rồi chặn cell. Queen giải thích nguyên nhân và đề xuất tiếp tục, sửa yêu cầu hoặc bỏ cell.

## Tạm rời máy

Trước khi nghỉ lâu, bạn có thể nói: “Queen, bật forage.” Khi forage bật, queen tự quyết các câu hỏi dễ hoàn tác và ghi lại cách hoàn tác. Câu hỏi không thể hoàn tác, như xóa dữ liệu hay đổi công nghệ, vẫn chờ bạn.

Khi quay lại, hãy hỏi:

> **Bạn:** Tôi đã quay lại. Có gì mới?
>
> **Queen:** Một việc cần bạn quyết định: `dev` muốn đổi tên cột `user_name`; tôi chưa tự quyết. Trong lúc bạn vắng mặt, tôi chọn phương án b cho câu hỏi về lịch ngày. Có thể hoàn tác bằng commit đó. Các cell #34 đến #37 đã xong; #38 bị chặn do kiểm thử trên main lỗi.

## Bắt đầu ngày mới

Queen, bee và keeper tiếp tục chạy khi Herdr và máy tính còn hoạt động. Sau khi khởi động lại, mở phiên `omp` trong dự án và nói “hãy biến phiên này thành queen”. Queen tiếp quản `hive.yaml`, khởi chạy keeper và bee, rồi dùng lại comb. Cell đang chạy khi bee dừng có thể bị chặn; nhờ queen tiếp tục.

Nếu queen tự làm quá nhiều thay vì giao việc, keeper sẽ nhắc. Xem [Theo dõi queen](queen-watch.md).

## Lệnh queen chạy giúp bạn

| Lệnh | Ý nghĩa |
|---|---|
| `hive status` | Xem các bee và cell gần đây. |
| `hive read BEE --plain` | Đọc hội thoại gần đây của một bee. |
| `hive tell BEE "TEXT"` | Gửi tin nhắn cho bee. |
| `hive answer ID CHOICE` | Trả lời quyết định đang chờ. |
| `hive forage on` / `off` | Bật hoặc tắt chế độ tự quyết. |
| `hive harvest` | Xem những gì xảy ra khi bạn vắng mặt. |
| `hive doctor` | Liệt kê lỗi và cách sửa. |

`hive help` liệt kê mọi lệnh.

Tiếp theo: [Thông báo](messages.md) và [Khi có sự cố](when-things-go-wrong.md).