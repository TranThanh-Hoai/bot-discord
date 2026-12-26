# Hướng Dẫn Chơi & Tổng Hợp Tính Năng — Discord RPG Bot

Tài liệu này hướng dẫn chi tiết **cách chơi từ tân thủ đến endgame**, liệt kê **toàn bộ chức năng & lệnh** hiện có của bot, cùng các **ghi chú, công thức và quy tắc quan trọng**.

> **Ghi chú nhanh:** Toàn bộ gameplay RPG chạy qua **Slash Commands** (`/start`, `/hunt`, ...) kết hợp **Buttons / Select Menus / Modals** trực tiếp trên Embed. Các lệnh cũ liên quan đến thông báo việc làm (`/scan`, `/jobs`, `/stats`) thuộc module riêng không nằm trong game RPG.

---

## 1. Bắt Đầu Nhanh (Vòng Lặp Cốt Lõi)

1. **`/start`** — Chọn 1 trong 4 **Class** qua menu và đặt tên nhân vật (2–24 ký tự) qua hộp thoại.
   - Quà khởi đầu: **50 Vàng**, **2x 🧪 Bình Máu Nhỏ**, **1x 💧 Bình Mana Nhỏ**, **100/100 Stamina**.
2. **`/daily`** — Điểm danh mỗi ngày (theo **00:00 UTC**) để nhận Vàng & Stamina, giữ streak tăng thưởng.
3. **`/profile`** — Kiểm tra thanh HP/MP/EXP/Stamina, chỉ số thực tế (đã cộng trang bị, Subclass, Pet, Guild), danh hiệu và đồ đang mặc.
4. **`/hunt [zone]`** — Săn quái theo lượt (tốn **10 Stamina**). Bấm nút để **Đánh**, chọn **Kỹ năng**, **Hồi máu** hoặc **Chạy**.
5. **`/shop` & `/inventory`** — Mua bình hồi phục/đá cường hóa/trang bị (`x1`, `x5`, `x10`), mặc đồ, dùng đồ, **bán đồ thừa** hoặc **phân giải trang bị** thành nguyên liệu.
6. **`/quest`** — Nhận thưởng nhiệm vụ **Ngày / Tuần** tự động cập nhật khi bạn săn quái, mua sắm, cường hóa, leo tháp.
7. **Tăng sức mạnh & Endgame:**
   - **`/upgrade`** cường hóa đồ `+1` → `+10`.
   - **`/dungeon`** leo Tháp Cổ Đại (nhận buff Roguelike → đánh Boss tầng) kiếm đồ hiếm & **Tinh Hoa Cổ Đại**.
   - **`/craft`** & **`/reforge`** chế tạo trang bị hiếm và reroll dòng chỉ số phụ (substats).
   - **`/advance`** chuyển chức khi đạt **Lv.10+** (mở kỹ năng độc quyền).
   - **`/pet`** & **`/achievement`** sưu tầm Pet đồng hành (tự lên cấp tăng chỉ số) và đeo Danh hiệu.
8. **Cộng đồng & Kinh tế:** `/duel`, `/boss status`, `/trade`, `/market`, `/leaderboard`, `/guild`.

---

## 2. Danh Sách Toàn Bộ Lệnh

### 🎮 Cơ bản
| Lệnh | Chức năng |
|---|---|
| `/help` | Xem hướng dẫn nhanh và tổng hợp lệnh RPG |
| `/start` | Tạo nhân vật mới (1 nhân vật / tài khoản Discord) |
| `/profile [@user]` | Xem hồ sơ, chỉ số, thanh trạng thái, trang bị, danh hiệu & Pet |
| `/daily` | Điểm danh hàng ngày theo UTC + thưởng streak |
| `/hunt [zone]` | Săn quái theo lượt (tùy chọn khu vực hoặc tự chọn theo cấp) |
| `/inventory` | Túi đồ phân trang với 3 chế độ: **Dùng/Mặc**, **Bán (Gold)**, **Phân giải** |
| `/shop` | Cửa hàng phân trang, hỗ trợ chọn số lượng mua **x1 / x5 / x10** |

### ⚔️ Tiến trình & Endgame
| Lệnh | Chức năng |
|---|---|
| `/upgrade` | Cường hóa trang bị (`+1` → `+10`) bằng Vàng, Đá CH & Bùa Bảo Vệ |
| `/craft` | Chế tạo trang bị hiếm & Bùa Bảo Vệ từ nguyên liệu |
| `/reforge` | Tái rèn (reroll) dòng chỉ số phụ cho trang bị **Uncommon+** |
| `/advance` | Chuyển chức nâng cao ở **Lv.10+** (2 nhánh / Class — chọn vĩnh viễn) |
| `/dungeon` | Leo Tháp Cổ Đại: Quái gác cửa → chọn 1/3 Buff Roguelike → Boss tầng |
| `/quest` | Xem tiến độ & nhận thưởng nhiệm vụ Ngày / Tuần |
| `/achievement` | Theo dõi thành tựu, nhận thưởng tự động & chọn **Danh hiệu** hiển thị |
| `/pet` | Mua, quản lý và dẫn theo 1 **Pet đồng hành** tự lên cấp |

### 🌐 Cộng đồng & Kinh tế
| Lệnh | Chức năng |
|---|---|
| `/duel @user` | Thách đấu PvP theo lượt (hỗ trợ đầy đủ bộ kỹ năng & Subclass) |
| `/boss status` | Xem tình trạng World Boss, đánh góp sát thương hoặc xem đếm ngược lịch xuất hiện |
| `/trade @user` | Giao dịch vàng/vật phẩm trực tiếp 2 chiều (xác nhận kép chống lừa đảo) |
| `/market browse [page] [rarity] [search] [sort]` | Duyệt sàn giao dịch, lọc độ hiếm, tìm tên/mã, sắp xếp giá & **mua nhanh** |
| `/market list <price> [quantity]` | Treo bán vật phẩm chưa mặc (hỗ trợ bán lẻ số lượng với đồ xếp chồng) |
| `/market buy <listing_id>` | Mua đơn hàng theo mã `#ID` |
| `/market mine` | Xem các đơn hàng của bạn đang treo bán |
| `/market cancel <listing_id>` | Hủy đơn hàng của bạn và nhận lại vật phẩm |
| `/leaderboard [category]` | Bảng xếp hạng Top 10 theo **Level**, **Power**, **Gold**, **Tower** (kèm Danh hiệu) |
| `/guild <subcommand>` | `create`, `info`, `list`, `join`, `leave`, `donate`, `raid`, `kick`, `transfer`, `upgrade` |

---

## 3. Hệ Thống Class & Chuyển Chức (`/advance`)

### 4 Class khởi đầu
| Class | Loại sát thương | Chỉ số gốc (HP/MP/ATK/DEF/CRIT) | Kỹ năng khởi đầu (Lv.1) |
|---|---|---|---|
| 🛡️ **Warrior** | Vật lý | `130 / 30 / 16 / 10 / 8%` | **Chém Xoáy** (12 MP, 155% dmg, bỏ qua 20% DEF) |
| 🔮 **Mage** | Phép *(xuyên 35% DEF)* | `90 / 80 / 21 / 5 / 10%` | **Cầu Lửa** (20 MP, 185% dmg phép) |
| 🗡️ **Assassin** | Vật lý | `100 / 45 / 19 / 6 / 22%` | **Ám Sát** (15 MP, 160% dmg, +25% CRIT) |
| 🏹 **Archer** | Vật lý | `105 / 50 / 18 / 7 / 16%` | **Mưa Tên** (15 MP, 165% dmg, +10% CRIT) |

Mỗi Class mở khóa tổng cộng **4 kỹ năng cơ bản** theo mốc cấp: **Lv.1 → Lv.3 → Lv.5 → Lv.8** kèm các hiệu ứng trạng thái:
- 💫 **Choáng (Stun):** Làm mục tiêu mất lượt.
- ☠️ **Độc (Poison) / 🔥 Thiêu đốt (Burn):** Gây sát thương theo lượt (DoT).
- 🛡️ **Khiên (Shield):** Hấp thụ sát thương phản công.
- 🩸 **Hút máu (Lifesteal):** Hồi HP theo % sát thương gây ra.

### 8 Nhánh chuyển chức (mở ở **Lv.10+**)
| Class gốc | Nhánh 1 | Nhánh 2 |
|---|---|---|
| 🛡️ Warrior | ✝️ **Paladin** (`HP+65, DEF+8` — *Thánh Quang Hộ Thể*) | 🪓 **Berserker** (`HP+25, ATK+12, CRIT+4%` — *Cuồng Huyết Trảm*) |
| 🔮 Mage | 🌋 **Pyromancer** (`ATK+13, MP+25` — *Đại Hỏa Ngục*) | 🌌 **Archmage** (`MP+60, ATK+8, CRIT+7%` — *Tinh Tú Bùng Nổ*) |
| 🗡️ Assassin | 🌑 **Shadowblade** (`ATK+10, CRIT+9%` — *Nhật Thực Trảm*) | 🐍 **Venomancer** (`ATK+11, HP+25, CRIT+4%` — *Nanh Độc Tuyệt Mệnh*) |
| 🏹 Archer | 🦅 **Ranger** (`ATK+9, HP+30, CRIT+7%` — *Mũi Tên Bão Táp*) | 🌠 **Arcane Archer** (`ATK+10, MP+35, CRIT+5%` — *Mưa Sao Băng*) |

---

## 4. Khu Vực Săn Quái, Tháp Cổ Đại & Trang Bị

### 4 Khu vực `/hunt`
1. **Khu Rừng Khởi Đầu** (Lv.1–4): Slime Xanh, Sói Hoang, Goblin Trộm Vặt.
2. **Hang Động Bóng Tối** (Lv.3–7): Dơi Hút Máu, Bộ Xương Chiến Binh, Nhện Độc Khổng Lồ.
3. **Tàn Tích Cổ Đại** (Lv.6–12): Orc Cuồng Nộ, Pháp Sư Hắc Ám, Hiệp Sĩ Ma.
4. **Đỉnh Núi Rồng** (Lv.10+): Rồng Con Lửa, Thủ Vệ Đá Cổ Đại.

*(Nếu bỏ trống `zone`, bot tự chọn quái phù hợp với cấp độ. Nếu chọn khu vực cấp thấp hơn, quái vẫn tự scale nhẹ theo cấp bạn.)*

### Tháp Cổ Đại (`/dungeon`)
- Tốn **15 Stamina / lần**, bắt đầu từ **tầng kỷ lục hiện tại + 1**.
- Cấu trúc mỗi tầng: **Quái gác cửa** → chọn **1 trong 3 Buff Roguelike** (`Cuồng Nộ +20% ATK`, `Da Sắt +25% DEF`, `Mắt Đại Bàng +15% CRIT`, `Lưỡi Hút Máu 20%`, `Suối Thánh hồi 50% HP & 60% MP`) → **Boss tầng** (luân phiên *Minotaur Thủ Tháp*, *Lich Chúa Tể*, *Hắc Long Tối Thượng*).
- Nguồn chính rơi **✨ Tinh Hoa Cổ Đại**, **💎 Đá Cường Hóa**, **📜 Bùa Bảo Vệ** và trang bị hiếm (*Hỏa Kiếm*, *Áo Choàng Bóng Tối*, *Quyền Trượng Cổ Đại*, *Nhẫn Phượng Hoàng*, *Giáp Vảy Rồng*).

### Độ hiếm & Chỉ số phụ (Substats)
| Độ hiếm | Hệ số chỉ số gốc | Số dòng phụ (Substats) | Nguyên liệu khi phân giải |
|---|---|---|---|
| ⚪ Common | `1.00x` | 0 | 1 Đá CH |
| 🟢 Uncommon | `1.15x` | 1 | 2 Đá CH |
| 🔵 Rare | `1.35x` | 2 | 3 Đá CH (+35% cơ hội 1 Tinh Hoa) |
| 🟣 Epic | `1.60x` | 3 | 5 Đá CH + 1 Tinh Hoa |
| 🟠 Legendary | `2.00x` | 4 | 8 Đá CH + 2 Tinh Hoa |

*(Trang bị đã cường hóa từ `+2` trở lên khi phân giải sẽ nhận thêm `+level/2` Đá Cường Hóa.)*

### Cường hóa (`/upgrade`), Chế tạo (`/craft`) & Tái rèn (`/reforge`)
- **`/upgrade`:** Tối đa **`+10`**, mỗi cấp tăng **`+12%`** chỉ số gốc của trang bị.
  - Từ **`+0` → `+2`** (lên `+3`): thất bại **không rớt cấp**.
  - Từ **`+3` trở lên**: thất bại sẽ **giảm 1 cấp**, trừ khi chọn nút **Cường hóa + Bảo Vệ** (tốn 1 **📜 Bùa Bảo Vệ**).
- **`/craft`:** Chế tạo *Bùa Bảo Vệ*, *Hỏa Kiếm*, *Áo Choàng Bóng Tối*, *Quyền Trượng Cổ Đại*, *Nhẫn Phượng Hoàng*, *Giáp Vảy Rồng*.
- **`/reforge`:** Tốn **100 Vàng + 2 Đá Cường Hóa**, giữ nguyên độ hiếm & cấp `+N`, chỉ roll lại toàn bộ dòng phụ cho trang bị **Uncommon+**.

---

## 5. Nhiệm Vụ, Thành Tựu & Pet Đồng Hành

- **Nhiệm vụ (`/quest`):** Reset lúc **00:00 UTC** (Ngày) và **Thứ 2 UTC** (Tuần). Hoàn thành rồi mở `/quest` chọn nhận thưởng.
- **Thành tựu (`/achievement`):** Tự động ghi nhận & phát thưởng khi đạt mốc (Săn quái, Lv.10, Tầng 5 Tháp, thắng 5 Duel, Chế tạo 3 lần, Chuyển chức, sở hữu 2.000 Vàng, Last Hit Boss...). Mỗi thành tựu mở khóa 1 **Danh hiệu** để đeo trên `/profile` và `/leaderboard`.
- **Pet đồng hành (`/pet`):** Mua 1 lần, tối đa **Lv.10**, tự nhận EXP khi thắng `/hunt`, `/dungeon`, **World Boss** & **Guild Raid**:
  - 🐺 **Sói Con Trung Thành** (300g): `HP + ATK`
  - 🔥 **Tinh Linh Lửa** (450g): `ATK + MP`
  - 🪨 **Tiểu Golem Đá** (450g): `HP + DEF`
  - 🐈‍⬛ **Mèo Bóng Đêm** (550g): `ATK + CRIT`

---

## 6. Tính Năng Cộng Đồng, Kinh Tế & Guild

- **PvP (`/duel @user`):** Chọn được đủ 4 kỹ năng Class + kỹ năng Subclass. Thắng nhận **+40 Vàng** & điểm thắng PvP.
- **World Boss (`/boss status`):** Tự động xuất hiện theo lịch cấu hình của server (`RPG_BOSS_CHANNEL_ID`, `RPG_BOSS_INTERVAL_MINUTES`). Cả server cùng bấm đánh góp sát thương; thưởng chia theo % damage + **+200 Vàng** & **Tinh Hoa Cổ Đại** cho người **Last Hit** và top sát thương.
- **Giao dịch trực tiếp (`/trade @user`):** Đặt vàng / thêm-bỏ vật phẩm chưa mặc trên **cùng 1 bảng giao dịch**. Mọi chỉnh sửa đều tự động **hủy xác nhận của cả 2 bên** để chống lừa đảo; đồ xếp chồng tự gộp stack khi sang túi người nhận.
- **Sàn giao dịch (`/market`):** Mua/bán kể cả khi offline, giữ nguyên cấp `+N`, độ hiếm và substats.
  - **Thuế sàn: 5%** (trừ từ tiền người bán nhận).
  - **Thời hạn treo: 7 ngày** — hết hạn bot tự động hoàn trả vật phẩm về túi người bán.
- **Guild (`/guild`):**
  - Phí lập hội: **200 Vàng**. Guild tối đa **Lv.10**.
  - **Buff chung toàn hội:** `+2% ATK`, `+2% DEF`, `+3% EXP` mỗi cấp Guild (tối đa `+20% ATK/DEF`, `+30% EXP` ở Lv.10).
  - **Guild Raid (`/guild raid`):** Phụ bản tổ đội riêng cho thành viên hội; hạ Boss cộng quỹ & EXP cho cả hội.
  - **Quản trị (Chủ hội):** `kick` (đuổi thành viên), `transfer` (chuyển quyền chủ hội), `upgrade` (tiêu quỹ hội đổi EXP — 10 vàng = 5 EXP).

---

## 7. Ghi Chú & Quy Tắc Quan Trọng (Cần Biết)

### ⏱️ Cooldown & Tài nguyên
- **Stamina:** Tối đa `100`, tự hồi **+1 Stamina mỗi 5 phút** (kể cả khi offline). `/hunt` tốn `10`, `/dungeon` tốn `15`.
- **Điểm danh `/daily`:** Tính theo ngày **UTC (00:00)**, thưởng tối đa khi đạt streak 7 ngày (`280 Vàng + 60 Stamina`).
- **Cooldown thao tác:**
  - `/hunt`: **5 giây** | `/dungeon`: **8 giây** | Đánh Boss / Guild Raid: **6 giây**
  - `/shop`, `/upgrade`, `/craft`, `/reforge`: **1 giây** | `/daily`: **3 giây**
  - **`/guild raid`:** **60 phút / Guild** (lưu SQLite, không reset khi khởi động lại bot)
  - **Thưởng `/duel`:** **10 phút / cặp người chơi** (vẫn có thể đấu giao hữu bình thường)

### 🛡️ Chống gian lận & Giới hạn hệ thống
- **1 phiên hoạt động/người chơi:** Không thể mở `/hunt` và `/dungeon` cùng lúc; không thể dùng/bán/phân giải/cường hóa trong túi đồ khi đang giữa trận.
- **Thất bại & Rút lui:**
  - Thua `/hunt`: hồi sức về **30% HP/MP** và mất `min(50 Vàng, 10% Vàng hiện có)`.
  - Thua `/dungeon`: hồi sức về **30% HP/MP** (không mất vàng). Rút lui sẽ lưu lại đúng HP/MP thực tế đang có.
- **Chống farm `/duel`:** Đầu hàng sớm trước **lượt 3** sẽ không tính thưởng vàng, không cộng `duel_wins`, không tính quest hay thành tựu PvP.
- **`/boss spawn` đang tạm khóa:** World Boss chỉ xuất hiện tự động theo lịch của server để tránh farm.
- **Trạng thái `/trade`:** Nếu cả hai bên cùng xác nhận gần như đồng thời hoặc giao dịch gặp lỗi DB, hệ thống khóa chống nhân đôi (dupe) và tự reset xác nhận để hai bên kiểm tra lại.
- **Trang bị đang mặc:** Không thể bán, phân giải, giao dịch hay treo bán lên `/market` khi chưa tháo ra.
- **Chuyển chức `/advance`:** Lựa chọn nhánh Subclass là **vĩnh viễn**, hãy cân nhắc kỹ trước khi bấm xác nhận.
- **Giới hạn hiển thị Discord:** Túi đồ và cửa hàng hiển thị phân trang 5 mục/trang; `/market browse` hiển thị 6 đơn/trang; `/reforge` hiển thị tóm tắt 20 trang bị đầu (chọn tối đa 25 mục trong menu).
- **Trần chỉ số Chí mạng (CRIT):** Tỉ lệ chí mạng gốc tối đa `75%`; tổng tối đa sau cộng trang bị/buff/kỹ năng là **`85%`**.

### 💡 Mẹo chơi hiệu quả
- Đầu game ưu tiên làm **3 nhiệm vụ ngày** (`/quest`) và điểm danh `/daily` để gom vàng + Đá Cường Hóa nhanh nhất.
- Đừng bán trang bị **Uncommon/Rare+** cho shop — hãy **phân giải** trong `/inventory` để lấy **Đá Cường Hóa** và **Tinh Hoa Cổ Đại** phục vụ `/craft` & `/upgrade`.
- Sớm gia nhập hoặc lập **Guild** để nhận buff `%ATK / %DEF / %EXP` áp dụng trực tiếp khi đi săn, leo tháp và đánh Boss.
- Lên **Lv.10** hãy vào `/advance` ngay vì mỗi nhánh Subclass cộng chỉ số lớn và thêm 1 kỹ năng chủ động rất mạnh.
- Mua sớm 1 **Pet đồng hành** (`/pet`) vì Pet tự lên cấp theo các trận `/hunt`, `/dungeon` và Boss của bạn — càng nuôi sớm càng lời.
