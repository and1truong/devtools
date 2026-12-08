# Các quyết định (để chú review)

Người quyết định: agent 1 (được chú uỷ quyền toàn bộ cho app này). Mỗi mục có lý do.
Spec gốc (bản chép) ở `docs/spec/`; chỗ spec thiếu được lấp trong
`03-gap-decisions.md` và mỗi chỗ đều ghi "gap decision".

## A. Nền tảng

| # | Quyết định | Lý do |
|---|---|---|
| A1 | Tên app: **CC Viewer**. Mã nguồn app ở `ccviewer/` (Go module `ccviewer`), công cụ TSX ở `tools/tsx-artifact/`, tài liệu ở `docs/`. | Repo `devtools` có thể chứa thêm tool khác sau này; mỗi tool một thư mục. |
| A2 | Ghim **MyGo v0.11.1** (bản stable mới nhất, 2026-12-02). Không dùng v1.0.0-beta.2. | Beta.2 ra hôm nay, đổi lớn phần native UI (hơn 300 PR "fix regression"). App này dùng route webview, không dùng native UI, nên 0.11.1 đủ và ổn định hơn. Nâng lên 1.0 stable trước khi port Linux (1.0 chuyển Linux sang GTK 4 / WebKitGTK 6). |
| A3 | UI là **trang webview** (HTML/TS/React) gọi Go qua **binding** của MyGo; không dùng native UI của MyGo. | Spec mô tả một web UI chi tiết (CSS, iframe, Markdown); viết lại bằng native UI sẽ tốn gấp nhiều lần và lệch spec. Artifact HTML/TSX cũng bắt buộc phải có webview. |
| A4 | **Không có HTTP server, không mở cổng TCP nào.** Mọi `/api/*` thành method Go được bind (`mygo.Bind`). File artifact phục vụ qua custom scheme `artifact://files/...` (`mygo.Protocol.Handle`). | Yêu cầu của chú. Custom scheme cho iframe một origin riêng, thay cho cổng 4052 của spec. |
| A5 | Go 1.27 (đã có ở `/opt/homebrew/bin/go`), build với `CGO_ENABLED=0`. | MyGo không dùng cgo; giữ được cross-compile sang Windows/Linux. |
| A6 | Bun (đã có, 1.4.6) chỉ dùng **lúc build/dev** (cài npm, bundle frontend, bundle vendor TSX, chạy test TS) và để **chạy CLI `tools/tsx-artifact`**. App đã build **không cần Bun lúc chạy**, không bao giờ gọi Bun với mã nguồn artifact. | Chú cho phép require Bun trên máy, nhưng cho Bun build mã TSX không tin cậy mở ra rủi ro chạy code trên host (Bun macro, bunfig.toml/preload, tsconfig, auto-install). Biên dịch TSX trong webview (như spec) đã đủ, và chạy trong iframe bị cô lập. Không gọi Bun lúc chạy cũng bỏ được vấn đề PATH khi mở app từ Finder và trường hợp máy không có Bun. |
| A7 | CLI TSX chạy bằng `tools/tsx-artifact/make-artifact` (shell wrapper) = `bun --config=<repo>/tools/tsx-artifact/bunfig.toml --no-install <repo>/tools/tsx-artifact/make-artifact.ts`. Lệnh của spec (`bun tools/tsx-artifact/make-artifact.ts`) vẫn chạy được. CLI chỉ **đọc file nguồn như text** và biến đổi bằng sucrase; không bao giờ `import`/thực thi file nguồn. | Chặn bunfig.toml ở cwd, chặn auto-install; nguồn chỉ là dữ liệu nên macro và tsconfig của thư mục nguồn không có tác dụng. Có test chứng minh. |
| A8 | Không dùng Vite và không dùng `mygo-cli` npm: cấu hình bằng `mygo.json`, CLI MyGo chạy bằng `go tool mygo` (ghim trong `go.mod` bằng directive `tool`). Frontend bundle bằng `bun build`. | Bớt dependency; phiên bản CLI luôn khớp thư viện. |
| A9 | Frontend dùng **React 19 + TypeScript**, CSS thuần (biến CSS, light/dark theo `prefers-color-scheme`). Không dùng thư viện UI, router hay Markdown bên ngoài. | React đã phải vendor cho artifact TSX nên dùng lại; app nhiều màn hình nên cần framework; router và Markdown spec mô tả rất cụ thể, tự viết thì dễ kiểm soát (nhất là Markdown phải "strict"). |
| A10 | Lưu trữ: **SQLite** qua `modernc.org/sqlite` (Go thuần, không cgo). Một file DB. Schema version bằng `PRAGMA user_version`; DB mới hơn app thì báo lỗi và thoát; không có downgrade. | Spec yêu cầu DB cục bộ có migration. Go thuần nên cross-compile được. Phương án nhẹ hơn (file JSON) đã cân nhắc nhưng bị loại vì phải tự viết index, khoá và ghi atomic. |
| A11 | File cấu hình: `config.yaml` trong thư mục dữ liệu của app (đọc một lần khi khởi động, key lạ là lỗi khởi động). Parser `go.yaml.in/yaml/v3` với `KnownFields(true)`. Biến môi trường vẫn ghi đè được (để test và chạy dev). | Spec có file YAML cho prompt. App mở từ Finder không có biến môi trường, nên cấu hình chính phải nằm trong file. |
| A12 | Thư mục dữ liệu = `App.Path(PathUserData)` của MyGo (macOS: `~/Library/Application Support/CC Viewer/`; Windows: `%APPDATA%\CC Viewer\`; Linux: XDG). Biến `CCV_DATA_DIR` ghi đè (dùng cho test). | Đúng chuẩn từng OS, sẵn sàng cho Windows/Linux. Spec dùng `~/.config/heron/...` là đường dẫn của môi trường công ty. |
| A13 | Lỗi khởi động (DB, config, vendor/wrapper hỏng): hiện **hộp thoại lỗi native** rồi thoát, và ghi log. Mọi bước khởi động có I/O chạy **sau** `App.Run` (trong `WhenReady`); `main()` trước `Run` chỉ đăng ký binding/scheme. | App desktop không có terminal để đọc log. `mygo generate`/`mygo build` chạy `main()` của app ở chế độ sinh client; nếu khởi động nằm trước `Run` thì mỗi lần build sẽ tạo/migrate DB thật và có thể bật hộp thoại (đã kiểm trong mã MyGo 0.11.1). |
| A14 | Một instance (`RequestSingleInstanceLock`, Unix socket của MyGo, không phải TCP); mở lần hai thì focus cửa sổ cũ. Chỉ áp dụng với thư mục dữ liệu mặc định; khi có `CCV_DATA_DIR` (sandbox, e2e) thì không xin lock này. Mọi lần chạy đều giữ file lock trên thư mục dữ liệu, DB và thư mục artifacts. | Tránh hai tiến trình ghi cùng DB, và tách bản chạy thử khỏi app thật. |

## B. Ánh xạ phần HTTP của spec sang desktop

| Phần spec | Trên desktop |
|---|---|
| `PORT` 4051, app listen 127.0.0.1 | **Bỏ.** Frontend nhúng trong binary, MyGo phục vụ qua scheme `mygo://localhost` (Windows: `http://mygo.localhost`). |
| `CC_ARTIFACTS_PORT` 4052, file server | **Thay** bằng scheme `artifact://files` (Windows: `http://files.artifact.localhost`). Luôn có sẵn, nên mọi thông báo "Artifact file server is not running (port in use?)" **bị bỏ**. |
| `/healthz` | **Bỏ.** |
| Mọi endpoint `/api/...` | Thành method của các service bind: `Sessions`, `Insights`, `Projects`, `Tags`, `Artifacts`, `AppInfo`. Bảng ánh xạ chi tiết ở `02-architecture.md` §4. |
| Mã HTTP (400/403/404/409/413/500/502/503) | Method trả `error`; frontend hiện nguyên văn `err.message` (spec: "UI hiện chuỗi nguyên văn"). Giữ nguyên chuỗi thông báo của spec. Chỗ nào UI cần phân biệt loại lỗi (vd. viewer "Artifact not found") thì method trả trường trạng thái trong kết quả, không dựa vào mã lỗi. |
| Giới hạn kích thước body JSON (4 KB/16 KB/64 KB) | **Bỏ** giới hạn body; **giữ** mọi giới hạn trường (tên phiên ≤200, tag ≤40, ≤30 tag, mô tả ≤2000...). |
| Upload multipart (meta + file parts), 200 MiB | **Thay** bằng đường dẫn: người dùng chọn file/thư mục/zip qua hộp thoại native hoặc kéo thả (MyGo cho trang biết đường dẫn file thả vào); Go đọc trực tiếp từ đĩa. Giữ mọi giới hạn (200 MiB, 2000 file, luật đường dẫn, zip bomb). Thông báo lỗi multipart ("first part must be meta"...) **bị bỏ**. |
| "Client-side checks" của form tạo artifact | Thành `Artifacts.Inspect(path)` chạy trong Go, trả loại, entry, cây file, cảnh báo, ghi chú; giữ nguyên các thông báo spec. `Create` kiểm tra lại toàn bộ. |
| Chặn ghi cross-origin (Sec-Fetch-Site/Origin), không CORS, không kiểm tra Host / DNS rebinding | **Bỏ** (không có HTTP). **Thay** bằng mô hình tin cậy của MyGo cộng chính sách cô lập riêng (§D). |
| Route theo path, reload giữ màn hình, "shared link" | Giữ router theo path. Route phiên là `/s/<file bỏ đuôi .jsonl, encode thành một đoạn>` vì MyGo chỉ trả `index.html` cho path **không có đuôi file**; `/s/x.jsonl` sẽ 404 khi reload hay mở cửa sổ mới. Reload (Cmd+R) giữ màn hình. Không có "link chia sẻ" ra ngoài app; "Copy link" của trang message **bị bỏ**. |
| Cmd/Ctrl+click "mở tab mới" | Mở **cửa sổ app mới** ở route đó. |
| "Open in new tab" của artifact | Mở **cửa sổ artifact riêng** (`PageOptions.Untrusted: true`). |
| `window.confirm`/`prompt` của trình duyệt | Thay bằng hộp thoại trong app (cùng chữ, cùng hành vi), vì WKWebView không đảm bảo có hộp thoại JS. |
| Giờ "theo locale trình duyệt" | Locale của webview (= locale hệ thống). |
| Move to Trash phiên (`CC_TRASH_DIR`, mặc định `~/.Trash`, đặt tên "a 2.jsonl") | Mặc định dùng **Thùng rác của OS** (`mygo.Shell.TrashItem`, có "Put Back", chạy được trên Windows/Linux). Nếu đặt `trash_dir` (config) hoặc `CC_TRASH_DIR` thì dùng cách chuyển file vào thư mục đúng như spec (đặt tên " 2", copy khi khác volume). Test luôn dùng thư mục tạm. |
| Thư mục home không xác định thì DB chạy trong RAM | **Bỏ**: thư mục dữ liệu không dùng được thì báo lỗi và thoát. |
| Credential GenAI Hub (`ANTHROPIC_AUTH_TOKEN`, `~/bin/claude-base`), Jira (`profiles.toml`) | **Bỏ hết.** App không đọc file credential nào (xem C1). |

## C. AI và phạm vi

| # | Quyết định | Lý do |
|---|---|---|
| C1 | Thay GenAI Hub bằng **Claude Code CLI trên máy** (`claude -p`), chạy như tiến trình con: prompt đưa qua stdin; cờ `--output-format json --no-session-persistence --safe-mode --tools "" --strict-mcp-config --system-prompt <insight system prompt> --model <model>`; thư mục làm việc là một thư mục tạm rỗng; timeout 5 phút; Cancel thì kill tiến trình. | Claude Code đã cài (2.1.334) và đã đăng nhập theo cách của chú, nên app **không đụng tới token** nào (không đọc env token, không đọc file credential). Footer của spec cũng viết "through Claude Code". `--no-session-persistence` để lần gọi không sinh transcript mới (nếu không nó sẽ hiện trong danh sách phiên). Không dùng `--bare` vì `--bare` chỉ nhận `ANTHROPIC_API_KEY`. `--safe-mode` (Claude Code 2.1.334) tắt CLAUDE.md, skill, plugin, hook, MCP, output style nhưng giữ đăng nhập: nếu không, quy tắc toàn cục của chú (cách xưng hô, "xác nhận trước khi làm") sẽ lọt vào và làm hỏng định dạng TL;DR. `--system-prompt` thay prompt hệ thống của agent lập trình bằng một câu ngắn "bạn tóm tắt transcript, chỉ xuất đúng định dạng". *(Sửa sau S6.)* |
| C2 | Tìm `claude`: key `claude_path` trong config, rồi `CCV_CLAUDE_PATH`, rồi các vị trí thường gặp (`~/.local/bin`, `~/.claude/local`, `/opt/homebrew/bin`, `/usr/local/bin`), rồi `$SHELL -lc 'command -v claude'` (timeout 5 s, lưu cache). PATH của tiến trình con lấy từ login shell, có fallback. Không tìm thấy thì báo "Claude Code CLI not found. Set claude_path in config.yaml." | App mở từ Finder không có PATH của shell. |
| C3 | Model insight mặc định `haiku` (alias của Claude Code). Đổi bằng `insight_model` / `CC_INSIGHT_MODEL`. | Spec mặc định là Haiku. |
| C4 | Lỗi từ tiến trình con được **lọc token** (mẫu `sk-ant-…`, `Bearer …`, chuỗi giống khoá ≥32 ký tự thay bằng `***`) và cắt còn 500 ký tự, trước khi hiện hay ghi log. | Spec §4.3: token không bao giờ xuất hiện. |
| C5 | **Không làm**: Budget, Prompt library, Tracker, Jira (gồm nav item, route, field liên quan như nút "Save as prompt", màn hình `/budget`, `/library`, `/tracker`, `/jira`, key `cc.jx.*`). Nav rail còn 2 mục: Sessions, Artifacts. Command palette còn 2 mục. | Chú quyết định. |
| C6 | Huỷ tạo insight: nút Cancel huỷ (kill tiến trình, không lưu). Chuyển màn hình trong app **không** huỷ; kết quả vẫn được lưu. Đóng cửa sổ hoặc thoát app thì huỷ. | Câu hỏi mở của spec (03 §8.2); UX tốt hơn. |
| C7 | Phiên bị chuyển vào Trash: tên, project, tag, insight giữ lại (bản ghi mồ côi, như spec). Không có màn hình dọn dẹp ở v1. | Theo spec; module 11 bị thiếu. |
| C8 | `Apply` gợi ý chạy **atomic** trong một transaction SQLite (name, project, tags, state); không có gợi ý đã lưu thì báo lỗi trước khi áp dụng gì. Spec mô tả bản cũ không atomic. | Spec coi đó là hành vi hiện tại và để module 11 (bị thiếu) bàn. Atomic an toàn hơn và UI không phải đổi gì. |

## D. Cô lập artifact (yêu cầu bắt buộc)

Chi tiết và bằng chứng từ mã nguồn MyGo ở `04-security.md`. Tóm tắt:

1. Mọi dữ liệu của app **chỉ** đi qua binding. Scheme `artifact` chỉ phục vụ file artifact (đọc, GET/HEAD) và bundle vendor. Không có scheme nào khác chứa dữ liệu, vì MyGo cấp CORS cho **mọi** origin custom-scheme (kể cả `artifact://`).
2. Artifact chỉ chạy trong **iframe khác origin** (`artifact://files` ≠ `mygo://localhost`). MyGo chỉ chèn bridge (có secret ngẫu nhiên mỗi cửa sổ) vào main frame, và trên macOS bỏ mọi message không đến từ main frame, nên iframe không gọi được Go.
3. Cửa sổ chính: `OnWillNavigate` chặn mọi điều hướng main frame ra khỏi origin frontend; `SetWindowOpenHandler` chỉ mở `http(s)`/`mailto` bằng trình duyệt hệ thống, còn lại từ chối. Lý do: MyGo **tin** mọi trang top-level của custom scheme, `file:` và `about:`; nếu artifact chiếm được main frame thì nó gọi được Go.
4. Iframe viewer: `sandbox` theo spec nhưng **không có** `allow-top-navigation*`. Thumbnail HTML: `sandbox="allow-same-origin"` (không chạy script). Preview `srcdoc` trong form tạo: `sandbox=""` (không script, origin mờ), vì `srcdoc` thừa hưởng origin tin cậy của trang cha.
5. Cửa sổ "Open in new window" của artifact: `PageOptions.Untrusted: true` cộng chặn điều hướng ra ngoài thư mục artifact đó.
6. Frontend có CSP chặt; không có `dangerouslySetInnerHTML`/`innerHTML` và không nghe `message` event (có test tự động kiểm tra).
7. Handler scheme dùng `os.Root` giới hạn trong `items/<id>/`; không đọc file nào khác.
8. Có **test e2e** chạy WKWebView thật với artifact độc hại (HTML và TSX) thử 14 đường tấn công; test chứng minh không có lời gọi Go nào, không điều hướng, không mở cửa sổ, không đọc được file ngoài, và tiến trình không có cổng TCP LISTEN.
9. Chứng minh **sớm**: ngay sau khung giao diện (S7), slice S7b chạy một test WKWebView thật nhỏ (handler `artifact://` tối giản, một trang độc hại, có kiểm chứng dương). Test đỏ thì dừng pipeline và sửa thiết kế trước khi làm tiếp. S19 vẫn là test đầy đủ.

## F. Review giữa chừng

Ngoài review cuối, có hai review của Opus (high): **Review 1** sau S6 (nền backend) và **Review 2** sau S15 (UI, backend artifact, runtime TSX, scheme). Mỗi lỗi tìm được do một agent Sonnet (high) sửa, một commit mỗi lỗi, xong hết mới làm slice tiếp theo. Phạm vi từng review ghi ở `06-slices.md` mục "Reviews".

## E. Lưu ý cho chú (rủi ro và chỗ spec có thể sai)

- Spec tự mâu thuẫn ở vài chỗ (giới hạn title gợi ý 100 hay 200; cost Overview "giống list" nhưng README nói sub-agent cộng vào overview). Đã chọn và ghi rõ trong `03-gap-decisions.md`.
- *(Sửa sau S7b.)* Mỗi artifact có **origin riêng** (host = `h` + 16 ký tự hex của SHA-256(id), vừa giới hạn nhãn DNS trên Windows), nên artifact này không đọc được file hay localStorage của artifact khác.
- *(Sau S7b, sửa ở S7c.)* Artifact **vẫn ra mạng được** (fetch, ảnh, iframe con của nó và form gửi vào đó), như một trang web; chặn thì làm hỏng artifact (spec cấm CSP kiểu đó). Riêng khung của chính artifact **không tự chuyển sang trang web** được: CSP `frame-src` của trang app chặn (có test). Thứ nó gửi được chỉ là file và storage của chính nó; không đọc được dữ liệu app, transcript hay file máy, và không `fetch` đọc được artifact khác. *(Sửa sau S7c.)* Nó vẫn **nhúng** được file của artifact khác nếu biết id và tên file (`<script src>`, CSS, ảnh). Từ S15, mọi file artifact trừ ảnh có header `Cross-Origin-Resource-Policy: same-origin` nên script/CSS của artifact khác bị chặn; ảnh vẫn nhúng được (không đọc được điểm ảnh) vì trang app cần hiện ảnh của Markdown.
- *(Sau S7b.)* Artifact muốn mở link ra trình duyệt (`window.open`, `target=_blank`): app **hỏi xác nhận** và hiện URL; không tự mở. Lý do: MyGo không cho biết yêu cầu đến từ frame nào, và cờ "người dùng bấm" dựa vào API riêng của WebKit. Link ngoài trong giao diện app đi qua binding `AppInfo.OpenExternal`.
- *(Sau S7b.)* Tải file từ artifact: luôn hiện hộp thoại **Save**; không lưu thẳng vào Downloads như mặc định của MyGo.
- *(Sau S7c.)* Link thường (không `target`) trong artifact: trước đây bấm không có gì xảy ra. Từ S18 app hiện một thanh "This artifact tried to open …" với nút Open in browser; chỉ mở khi chú bấm. Trong cửa sổ artifact riêng thì hiện hộp thoại xác nhận như `window.open`.
- *(Sau S13.)* Nhập artifact **bỏ qua file ẩn và file nhạy cảm** (`.env`, `.git`, mọi thứ bắt đầu bằng dấu chấm, `node_modules`, khoá `*.pem`/`id_rsa`…), khác spec (spec giữ dotfile), vì script của artifact đọc được file của nó và gửi ra mạng; form báo rõ đã bỏ qua gì. Symlink trong thư mục bị bỏ qua thay vì làm hỏng cả lần nhập. Tag (của phiên và artifact) **giữ dấu tiếng Việt** và chuẩn hoá NFC; id tự sinh bỏ dấu đúng cách ("Báo cáo" → `bao-cao`); tìm kiếm không phân biệt dấu. Đề xuất dùng trực tiếp `golang.org/x/text` (đã có sẵn trong go.sum qua MyGo, không tải thêm) — **chờ chú đồng ý**; nếu không, dùng phương án dự phòng (bảng bỏ dấu tự viết), kết quả cho người dùng như nhau. Trang app chỉ được nhập đường dẫn do hộp chọn file hoặc thao tác kéo thả đưa ra.
- *(Sau S11.)* Trong mục "In this session" của panel, bấm thường thì **cuộn tới tin nhắn** trong hội thoại (spec 02b nói mở trang tin nhắn); Cmd+click mở trang tin nhắn ở cửa sổ mới. Xoá summary/learnings phải **xác nhận** vì tạo lại tốn một lần gọi model. Dữ liệu tin nhắn gửi sang trang được cắt bớt phía Go (như trang hội thoại), có nút "Show full".
- *(Sau S9.)* **Tuần tính theo giờ máy** (ISO, bắt đầu thứ Hai), không theo UTC như spec 01 §7.8: máy chú ở UTC+10 nên làm việc sáng thứ Hai trước 10 giờ bị xếp vào tuần trước. Ô tìm kiếm **tìm trong mọi tuần** (bỏ qua bộ lọc tuần khi đang gõ, giữ lọc project/tag). Lỗi kiểm tra dữ liệu do app tự tạo (vd. tag quá dài) không bị che bởi bộ lọc token nữa; lỗi từ nguồn ngoài vẫn bị che.
- *(Sau S8.)* Ảnh từ web (`http(s)`) trong Markdown (transcript và artifact) **không tải** trong trang app (tránh pixel theo dõi, trang app không ra mạng), khác spec 09 line 91; hiện thành chip "remote image not loaded" kèm link. Link ngoài luôn hiện đích (thanh trạng thái góc trái dưới và tooltip); bấm là mở, chỉ hỏi lại khi chữ của link trông như một tên miền khác với đích thật. URL trần trong transcript được biến thành link (spec không nói; tiện và an toàn như link thường). Link tương đối trong artifact Markdown: `#` cuộn tại chỗ; trỏ tới file khác của cùng artifact thì mở trong cửa sổ artifact riêng (untrusted).
- *(Sau S7c.)* Trang app không bao giờ đặt `blob:`/`data:` vào khung; có test tĩnh (S8) vì CSP buộc phải cho phép hai loại này cho khung artifact.
- *(S7c.)* **Hạn chế:** link `<a download>` trỏ thẳng vào file của chính artifact **không chạy** (bấm không có gì xảy ra; WebKit không tải được scheme riêng). Artifact phải `fetch` file đó rồi tạo link `blob:`. Để tải `blob:`/`data:` chạy được, CSP của app phải cho khung artifact nạp `blob:` và `data:`; đã test trang `blob:`/`data:` trong khung đó không gọi được Go và không đọc được trang app.
- Spec chỉ test TSX trên Chrome; app chạy WKWebView (engine Safari). Test e2e TSX chạy ngay trong WKWebView.
- Spec yêu cầu "browser tests with Chrome": thay bằng test trong webview của app (đúng môi trường chạy thật).
