# Checklist thử tay trên bản release

Bản release không có automation, nên các mục dưới đây phải bấm bằng chuột thật. Làm **một
lần**, sau commit sửa cuối cùng của final review và sau `make test-all`, trên bản build từ
đúng cây code đó (`docs/plan/06-slices.md`, S21 và "Final review").

**Trạng thái: chưa làm.** Mọi mục đang là `pending`. Chỉ ghi `pass`/`fail` theo đúng những gì
người bấm báo lại, kèm ngày.

## Chuẩn bị

1. Thoát mọi cửa sổ CC Viewer thử tay còn mở từ lần trước.
2. Chạy trong Terminal:

   ```sh
   cd /Users/htruong/dirs/devtools && make release && ccviewer/testdata/manual/start.sh
   ```

   Script tạo một thư mục tạm, chỉ chép session bịa `ccviewer/smoke/testdata/invented.jsonl`
   vào đó, rồi mở app bằng `open -n --env ...` với môi trường giống mở từ Finder. App không
   đụng tới session, database, artifact hay Trash thật. (Riêng M14, chạy bằng script khác,
   đưa một file session bịa vào Thùng rác thật.)
3. Giữ lại các đường dẫn script in ra. Dưới đây `<tmp>` là dòng `temporary directory:`.
4. Mở thư mục fixture trong Finder: `open ccviewer/testdata/manual`

Lưu ý khi thử link và download: sau khi bấm `Cancel` ở một hộp thoại, **chờ hơn 3 giây** rồi
mới thử tiếp trong cửa sổ đó (app cố ý bỏ qua yêu cầu đến trong 3 giây).

## Các mục

Làm theo thứ tự dưới đây. Số mục (M1-M14) trùng số trong `06-slices.md`, nên không tăng dần.

### M1. Tạo summary (một lần gọi model Haiku, trên session bịa)

1. Vào `Sessions`. Ở thanh lọc bấm `All weeks` (session bịa có ngày 2026-03-02, còn mặc định
   chỉ hiện tuần này).
2. Mở session duy nhất (project `toy-calculator`).
3. Ở khối summary (`No summary yet`) bấm `Generate`.

Mong đợi: nút thành `Running…`, sau đó summary hiện ra, dòng nguồn có tên model haiku. Nếu nút
bị mờ, rê chuột để đọc lý do và ghi lại nguyên văn.

Kết quả: `pending` · Ngày: —

### M10. Kéo thư mục từ Finder vào New artifact (chưa test nào kiểm)

1. Trong app vào `Artifacts`, bấm `Upload an artifact`.
2. Kéo thư mục `links-downloads` từ Finder thả vào trang `New artifact`.

Mong đợi: đang giữ trên cửa sổ thì hiện `Release to upload`; thả ra thì hiện tên
`links-downloads`, nhãn `HTML`, `Detected: HTML document`, một dòng bắt đầu bằng
`Folder · 2 files` và ô `Title` tự điền `Manual check: links and downloads`. Nếu Finder đã tạo
`.DS_Store` trong thư mục thì app bỏ nó **không báo gì**: vẫn là `2 files`, không có dòng
`Skipped …`.

3. Bấm `Create artifact`. Mong đợi: toast `Artifact created`, mở trang xem artifact.

Kết quả: `pending` · Ngày: —

### M11. `Choose file` / `Choose folder` bằng hộp chọn của macOS (chưa test nào kiểm)

1. Quay lại `Artifacts`, bấm `+ New artifact`.
2. Bấm `Choose file`, rồi `Cancel` trong hộp chọn. Mong đợi: form không đổi.
3. Bấm `Choose file`, chọn `links-downloads/index.html` (trong hộp chọn có thể bấm
   `Cmd+Shift+G` và dán đường dẫn `fixtures to import:`). Mong đợi: `Detected: HTML document`.
4. Bấm `×` (Remove). Bấm `Choose folder`, chọn thư mục `markdown-image`. Mong đợi:
   `Detected: Markdown document`, `Title` tự điền `Manual check: Markdown image`.
5. Bấm `Create artifact`.

Kết quả: `pending` · Ngày: —

### M9. Ảnh trong artifact Markdown

Ở trang xem vừa mở (artifact `Manual check: Markdown image`).

Mong đợi: thấy hình (thẻ màu tối có chấm tròn cam và hai vạch) nằm giữa hai đoạn chữ.

Kết quả: `pending` · Ngày: —

### M2. Link `window.open` và `target=_blank`

Mở artifact `Manual check: links and downloads` trong `Artifacts`.

1. Bấm `window.open link`. Mong đợi: hộp thoại `Open this link in your browser?`, bên dưới là
   `example.com` rồi `https://example.com/?ccv=window-open`.
2. Bấm `Cancel`. Mong đợi: trình duyệt không mở gì. Chờ hơn 3 giây.
3. Bấm `target=_blank link`. Mong đợi: cùng hộp thoại, URL kết thúc `?ccv=target-blank`.
4. Bấm `Open`. Mong đợi: trình duyệt mở đúng URL đó.

Kết quả: `pending` · Ngày: —

### M3. Link thường trong trang xem

1. Bấm `plain link`. Mong đợi: dưới thanh công cụ hiện thanh
   `This artifact tried to open example.com — https://example.com/`, bên dưới là dòng gợi ý
   `For the exact link, use "Open in new window" and click it there.`; nút `Open site in browser`
   mờ khoảng 1 giây rồi mới bấm được, `Dismiss` bấm được ngay; không có gì tự mở.
2. Bấm `Dismiss`. Mong đợi: thanh biến mất, không mở gì.
3. Mở lại artifact bằng menu `…` > `Reload`, bấm `plain link`, rồi bấm
   `Open site in browser` ngay khi nút còn mờ. Mong đợi: không có gì xảy ra, thanh vẫn còn.
4. Chờ nút sáng lên rồi bấm `Open site in browser` một lần. Mong đợi: trình duyệt mở
   `https://example.com/`, thanh biến mất.

Thanh này và trình duyệt chỉ có địa chỉ gốc của site, không có `/ccv-plain-link?ccv=plain`:
đây là giới hạn đã biết, không phải lỗi. Nếu khung artifact bị trắng sau khi bấm, ghi lại;
mở lại bằng menu `…` > `Reload`.

Kết quả: `pending` · Ngày: —

### M5. Download `blob:`

1. Bấm `blob: download`. Mong đợi: hộp thoại Save của macOS, tên gợi ý `ccv-blob.txt`.
2. **Đừng lưu vào Downloads:** bấm `Cmd+Shift+G`, dán đường dẫn `save downloads in:`, bấm
   `Save`.
3. Kiểm tra: `cat "<tmp>/saves/ccv-blob.txt"` phải in `CCV blob download: OK`.
4. Xoá file đó: `rm "<tmp>/saves/ccv-blob.txt"`.
5. Bấm `blob: download` lại rồi `Cancel`; **bấm ngay lần nữa (trong 3 giây)**. Mong đợi: lần
   thứ hai không có gì xảy ra, và `ls "<tmp>/saves"` trống.

Kết quả: `pending` · Ngày: —

### M6. Download `data:`

Chờ hơn 3 giây, rồi làm đúng các bước của M5 với `data: download`. Tên gợi ý `ccv-data.txt`,
nội dung `CCV data download: OK`.

Kết quả: `pending` · Ngày: —

### M7. Link download trỏ vào file của chính artifact

Chờ hơn 3 giây, bấm `own file download`.

Mong đợi: **không có gì xảy ra** (không hộp thoại, không thông báo), chỉ dòng `Last clicked:`
trên trang đổi thành `own file download (...)` cho biết cú bấm đã tới. Đây là giới hạn đã biết
(`04-security.md` R11).

Kết quả: `pending` · Ngày: —

### M4. Link thường trong cửa sổ riêng

1. Trên thanh công cụ của trang xem bấm `Open in new window`. Cửa sổ mới có tiêu đề
   `Manual check: links and downloads — Artifact`.
2. Trong cửa sổ đó bấm `plain link`. Mong đợi: hộp thoại `Open this link in your browser?` với
   URL đầy đủ `https://example.com/ccv-plain-link?ccv=plain`.
3. Bấm `Cancel`. Mong đợi: không mở gì, cửa sổ vẫn ở trang artifact.

Kết quả: `pending` · Ngày: —

### M8. Các hộp thoại trong cửa sổ artifact

Vẫn trong cửa sổ riêng đó, mỗi lần `Cancel` thì chờ hơn 3 giây:

1. `window.open link`: hộp thoại `Open this link in your browser?`.
2. `target=_blank link`: cùng hộp thoại.
3. `blob: download`: hộp thoại Save.
4. `data: download`: hộp thoại Save.

Bấm `Cancel` ở cả bốn. Mong đợi: không mở gì, `<tmp>/saves` vẫn trống. Đóng cửa sổ riêng.

Kết quả: `pending` · Ngày: —

### M12. Đưa session vào Trash

Chỉ session bịa trong thư mục tạm. Vì script đặt `CC_TRASH_DIR`, file được **chuyển vào
`<tmp>/t`, không vào Trash của macOS**; do đó mục này không kiểm đường Trash của macOS (M14
kiểm đường đó).

1. Vào `Sessions`, bấm `All weeks`, mở session bịa.
2. Bấm nút thùng rác (`Move to Trash`). Mong đợi: hỏi `Move this session to the Trash?`.
3. Bấm `Move to Trash`. Mong đợi: toast `Moved to Trash`, quay về danh sách, session biến mất.
4. Kiểm tra: `ls "<tmp>/t"` có `invented.jsonl`;
   `ls "<tmp>/s/-Users-demo-work-toy-calculator"` không còn file đó.

Kết quả: `pending` · Ngày: —

### M13. Không có `Inspect Element`

Trên trang app của bản release, bấm chuột phải lần lượt vào: chỗ trống, một đoạn chữ, và ô
tìm kiếm.

Mong đợi: menu hiện ra (nếu có) **không có** mục `Inspect Element`.

Kết quả: `pending` · Ngày: —

### M14. Thùng rác thật của macOS (chưa test nào kiểm)

Đây là **ngoại lệ đã được duyệt** (2026-12-08, `06-slices.md` S21) của luật chỉ dùng thư mục
tạm: một file session bịa, dùng một lần, sẽ vào Thùng rác thật của macOS. Database, session và
artifact vẫn nằm trong thư mục tạm mới.

1. Thoát **mọi** CC Viewer đang mở (`Cmd+Q`), kể cả app ở các mục trên và bản đang dùng thật,
   để không bấm nhầm cửa sổ.
2. Chạy trong Terminal:

   ```sh
   cd /Users/htruong/dirs/devtools && ccviewer/testdata/manual/start-real-trash.sh
   ```

   (Thêm `--dry-run` nếu chỉ muốn xem script sẽ làm gì, không mở app.) Giữ lại ba dòng script
   in ra: `temporary directory:` (dưới đây là `<tmp2>`), `session file:` và
   `name in the Trash:`.
3. Trong app vào `Sessions`. Mong đợi: **đúng một** session, tên
   `Throwaway session for the macOS Trash check <6 ký tự cuối của <tmp2>>`.
4. Mở session đó. **Trước khi bấm thùng rác, kiểm tra:** dòng ngay dưới tên bắt đầu bằng
   `<tmp2>/real-trash-check`, đúng `<tmp2>` script vừa in. App không hiện đường dẫn của file
   session; thư mục này do script ghi vào session bịa nên chỉ nó mới có. Nếu khác, hoặc danh
   sách có nhiều hơn một session: **dừng**, không bấm gì thêm, thoát app và ghi lại.
5. Bấm nút thùng rác (`Move to Trash`), rồi `Move to Trash` trong hộp hỏi. Mong đợi: toast
   `Moved to Trash`, quay về danh sách, không còn session nào.
6. Mở Thùng rác (biểu tượng Trash trên Dock). Mong đợi: có file `name in the Trash:`.
7. Chuột phải vào **đúng file đó**, chọn `Put Back`. Mong đợi: file rời Thùng rác;
   `ls "<tmp2>/s/real-trash-check"` thấy lại nó; chuyển sang app thì session hiện lại trong
   danh sách. Nếu không có mục `Put Back` hoặc file không về đúng chỗ, ghi lại (đây là
   `fail`).
8. Nếu file đã về: mở session, kiểm tra lại như bước 4, rồi đưa vào Trash lần nữa.
9. Trong Thùng rác, chuột phải vào **chỉ file đó**, chọn `Delete Immediately…` rồi xác nhận.
   **Đừng** `Empty Trash` (sẽ xoá cả những thứ khác của chú).
10. Thoát app (`Cmd+Q`) và xoá thư mục tạm `<tmp2>`.

Kết quả: `pending` · Ngày: —

## Xong

1. Thoát app (`Cmd+Q`).
2. Xoá thư mục tạm `<tmp>` (đường dẫn script đã in) và `<tmp2>` của M14 nếu còn.
3. Báo lại từng mục `pass` hay `fail`; mục `fail` thì kèm điều đã thấy. Log của app ở
   `<tmp>/app.log` và `<tmp>/d/logs/` (sao chép ra trước khi xoá nếu có mục `fail`).
