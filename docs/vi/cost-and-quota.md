---
title: Chi phí và hạn mức
description: Giảm mức dùng quota bằng cách nhờ queen điều chỉnh hive.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Chi phí và hạn mức

Mỗi bee là một phiên agent đầy đủ và dùng quota từ nhà cung cấp model. Bốn bee hoạt động cùng lúc có thể nhanh chóng dùng hết quota trong ngày.

Bạn không cần tự sửa tệp. Hãy nhờ queen thay đổi cấu hình, kiểm tra và báo lại. Các lệnh nằm ở cuối trang dành cho người muốn tự chỉnh.

## “Queen, chuyển bee sang model rẻ hơn.”

Phần lớn cell nhỏ và có mô tả rõ nên model rẻ hơn thường đủ dùng. Hãy giữ model mạnh cho queen vì cô ấy lập kế hoạch và viết cell.

> **Bạn:** Queen, chuyển `dev` và `writer` sang model rẻ hơn. Giữ nguyên reviewer.
>
> **Queen:** Xong. `dev` và `writer` dùng model mới trong `hive.yaml`. `writer` đang rảnh nên tôi đã khởi động lại. `dev` đang làm #41; model đổi sau khi cell hoàn tất.

Bee đang làm cell sẽ giữ model hiện tại đến khi rảnh. Hive không ngắt việc để đổi model.

## “Queen, giao mọi cell tài liệu cho `writer`.”

Queen có thể đặt route để một loại cell luôn đến cùng một bee. Bạn chỉ cần nêu loại việc; hive chọn bee.

> **Bạn:** Queen, giao cell tài liệu cho `writer` và nghiên cứu cho `scout`.
>
> **Queen:** Đã thêm hai route.

## “Queen, giới hạn `dev` ở 20 cell mỗi ngày.”

Ngân sách giới hạn số cell hoặc số phút làm việc mỗi ngày. Queen nhận thông báo một lần khi bee dùng 80%. Khi đạt 100%, cell mới chờ đến nửa đêm theo giờ địa phương.

> **Bạn:** Queen, giới hạn `dev` ở 20 cell hoặc 4 giờ mỗi ngày.
>
> **Queen:** Đã đặt. Tôi sẽ báo khi `dev` đạt 80%.

Khi cần xử lý cell đang bị giữ, nhờ queen khởi chạy hoặc giao cell cho bee khác. Hive đếm cell và thời gian từ lúc bắt đầu đến lúc kết thúc. Hive không đọc số token, nên đây chỉ là giới hạn tương đối, không phải hóa đơn.

## “Queen, báo tôi khi CI xong. Đừng kiểm tra liên tục.”

Mỗi lần kiểm tra đều dùng quota. Nhờ queen đặt lịch. Keeper chạy lệnh nhỏ theo giờ và chỉ báo khi kết quả thay đổi. Nếu không có kết quả mới, việc kiểm tra không dùng quota agent.

> **Bạn:** Queen, báo tôi khi CI trên main hoàn tất.
>
> **Queen:** Keeper kiểm tra mỗi 10 phút và chỉ báo tôi khi kết quả thay đổi. Tôi sẽ chuyển tin cho bạn.

Có thể đặt lời nhắc theo giờ hoặc báo cáo hằng tuần tương tự.

## “Queen, tự chọn cách giữ ngữ cảnh của bee.”

Sau mỗi cell, bee vẫn giữ cuộc hội thoại cũ. Ngữ cảnh dài khiến các bước sau chậm và tốn quota hơn. Queen thường chọn giữ, rút gọn thành tóm tắt hoặc reset phiên bee sau mỗi cell.

> **Bạn:** Queen, đừng hỏi tôi mỗi lần. Hãy tự chọn sau từng cell.
>
> **Queen:** Đã bật. Tôi sẽ rút gọn ngữ cảnh khi cell kế tiếp tiếp nối việc cũ và reset khi chuyển sang việc khác.

## “Queen, thêm bee dự phòng cho `dev` ở nhà cung cấp khác.”

Khi quota hết, keeper chuyển cell đang mở sang bee dự phòng. Đặt bee này ở trạng thái ngủ để không tốn quota cho đến khi cần. Chọn harness hoặc nhà cung cấp khác để tránh cùng một giới hạn.

> **Bạn:** Queen, thêm bee dự phòng đang ngủ dùng agy cho `dev`.
>
> **Queen:** Đã thêm `dev-backup` với comb riêng, harness agy và trạng thái ngủ làm reserve của `dev`.

Bee dự phòng tiếp tục từ commit cuối của bee cũ. Thay đổi chưa commit sẽ mất và cell chạy lại từ commit đó. Khi quota chính được cấp lại, nhờ queen khôi phục `dev`.

Hive nhận diện hết quota dựa trên thông báo của agent. Mẫu `agy` dựa trên màn hình quota thực tế. Mẫu `omp` chưa được đối chiếu với màn hình thực tế. Nếu bee hết quota mà không có gì xảy ra, gửi queen nội dung thông báo để cô ấy bổ sung.

## “Queen, tuần này các bee làm được gì?”

> **Bạn:** Queen, tuần này các bee làm được gì?
>
> **Queen:** `dev`: 34 cell xong, 2 cell bị chặn; cell thường mất 9 phút. `writer`: 12 cell xong. `scout`: 5 xong, 4 bị chặn. Phần lớn bị timeout khi tìm kiếm lâu. Tôi đề xuất tăng thời gian cho việc nghiên cứu hoặc thu hẹp yêu cầu.

Báo cáo tuần liệt kê cell hoàn tất, bị chặn hoặc hủy theo bee, thời gian thường dùng và commit. Bee thường xuyên bị chặn khiến quota bị dùng cho việc chưa hoàn tất. Hãy bắt đầu bằng cách xử lý nguyên nhân đó.

## Cách tiết kiệm khác

- **Chạy ít bee hơn.** Nhiều bee chạy song song thì quota mỗi giờ tăng. Nhờ queen cho bee ít dùng chuyển sang trạng thái ngủ.
- **Chia cell nhỏ hơn.** Cell nhỏ, rõ ràng thường xong nhanh và ít phải làm lại. Nếu queen giao cell quá lớn, nhờ cô ấy chia nhỏ.
- **Để queen giao việc.** Queen tự làm sẽ dùng ngữ cảnh đắt nhất. [Theo dõi queen](queen-watch.md) nhắc cô ấy giao việc cho bee.

## Chỉnh sửa thủ công

Các yêu cầu trên tương ứng với những lệnh sau. `BEE`, `MODEL` và `ID` là giá trị thay thế.

| Việc | Lệnh |
|---|---|
| Đổi model | `hive bee set BEE model=MODEL`, rồi `hive bee sync` |
| Đặt route | `hive config set routes.docs writer` |
| Đặt ngân sách ngày | `hive bee set BEE budget.cells_per_day=20` và `hive bee set BEE budget.minutes_per_day=240` |
| Khởi chạy cell đang chờ | `hive cell resume ID` |
| Lên lịch kiểm tra | `hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"` |
| Xem hoặc xóa lịch | `hive schedule list`, `hive schedule rm ID` |
| Để hive quản lý ngữ cảnh | `hive config set guards.context_default auto` |
| Thêm bee dự phòng ngủ | `hive bee add dev-backup --harness agy --comb --dormant`, rồi `hive bee set dev reserve=dev-backup` |
| Khôi phục bee khi quota hồi phục | `hive revive BEE` |
| Báo cáo tuần | `hive report` hoặc `hive report --since 14d` |

Mỗi lệnh `hive bee set` và `hive config set` kiểm tra cấu hình theo schema. Lệnh in phần thay đổi và không ghi tệp nếu cấu hình sai. Thêm `--dry-run` để chỉ xem phần thay đổi.

Tiếp theo: [Thuật ngữ](glossary.md).