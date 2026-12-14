---
title: Thuật ngữ
description: Tra cứu các từ hive theo thứ tự bảng chữ cái.
---

> Bản dịch này do AI dịch từ trang tiếng Anh. Bản tiếng Anh là nguồn chính.

# Thuật ngữ

Các từ hive theo thứ tự chữ cái. [Hive là gì](what-is-hive.md) giải thích cách chúng phối hợp.

- **Bee (agent làm việc)**: agent trong tab Herdr riêng, nhận mỗi lần một cell từ queen.
- **Cell (đơn vị công việc)**: phần việc nhỏ kết thúc bằng đúng một commit. Trạng thái gồm `todo`, `running`, `done`, `blocked` hoặc `cancelled`.
- **Comb (bản làm việc riêng)**: bản sao dự án dưới dạng git worktree trên nhánh riêng `hive/<bee>-<time>`.
- **Digest**: một thông báo keeper gộp nhiều tin nhắn đến gần nhau.
- **Dormant (ngủ)**: bee không tự khởi chạy cùng hive. Bee chỉ chạy khi cần, chẳng hạn làm dự phòng.
- **Forage**: chế độ tự quyết. Khi bật, queen tự quyết việc dễ hoàn tác và ghi lại quyết định.
- **Harness**: chương trình agent của một phiên: `omp` hoặc `agy`.
- **Harvest**: bản tóm tắt việc xảy ra khi bạn vắng mặt: quyết định đang chờ, quyết định forage và cell đã xong hoặc bị kẹt.
- **Herdr**: ứng dụng terminal chạy mỗi agent trong một tab riêng. Hive cần Herdr.
- **Hive**: toàn bộ cấu hình của một dự án: queen, bee, cell và tệp `hive.yaml`.
- **hive.yaml**: tệp liệt kê queen, bee và cấu hình hive. Queen chỉnh tệp giúp bạn.
- **Keeper (tiến trình nền)**: tiến trình giao cell cho bee, kiểm tra commit, nhắc bee bị kẹt và báo queen.
- **Queen (agent điều phối)**: phiên agent bạn trò chuyện. Queen lập kế hoạch, viết cell và giao cho bee. Queen không viết mã.
- **Queen watch**: cơ chế keeper nhắc queen khi cô ấy làm quá lâu mà không giao cell. Xem [Theo dõi queen](queen-watch.md).
- **Reserve**: bee dự phòng nhận cell khi bee khác hết quota.
- **Schedule**: lịch do keeper chạy để gửi tin hoặc thêm cell. Agent không cần liên tục kiểm tra.
- **Swarm**: chuyển cell từ bee hết quota sang bee dự phòng.

Quay lại [trang đầu](index.md).