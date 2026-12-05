package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	serviceVersion = "0.7.4"
	versioningSpec = "SemVer 2.0.0 (MAJOR.MINOR.PATCH)"
)

type LocalizedRelease struct {
	Summary string   `json:"summary"`
	Changes []string `json:"changes"`
}

type ReleaseEntry struct {
	Version string           `json:"version"`
	TypeID  string           `json:"type_id"`
	TypeEN  string           `json:"type_en"`
	ID      LocalizedRelease `json:"id"`
	EN      LocalizedRelease `json:"en"`
}

type VersionInfoResponse struct {
	Service        string         `json:"service"`
	Version        string         `json:"version"`
	VersioningSpec string         `json:"versioning_spec"`
	LatestRelease  ReleaseEntry   `json:"latest_release"`
	Releases       []ReleaseEntry `json:"releases"`
}

type TransferRequest struct {
	IdempotencyKey string  `json:"idempotency_key"`
	AccountID      string  `json:"account_id"`
	Amount         float64 `json:"amount"`
}

type TopUpRequest struct {
	AccountID string  `json:"account_id"`
	Amount    float64 `json:"amount"`
}

type SettleClearingRequest struct {
	Amount float64 `json:"amount"`
}

type RiskEvalResponse struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func buildReleaseHistory() []ReleaseEntry {
	return []ReleaseEntry{
		{
			Version: "v0.7.4",
			TypeID:  "PATCH — Popup Bukti Walkthrough, Highlight 3s, Auto-Scroll Aksi & Batas Risiko Dinamis",
			TypeEN:  "PATCH — Walkthrough Proof Popups, 3s Highlight Fade, Action Scroll & Custom Risk Cap",
			ID: LocalizedRelease{
				Summary: "Menambahkan langkah tutorial preset risiko, popup bukti saat transisi langkah walkthrough, highlight yang memudar otomatis setelah 3 detik, auto-scroll semua tombol aksi ke info terkait, serta batas nominal risiko dinamis sesuai input pengguna.",
				Changes: []string{
					"Menambahkan langkah tutorial khusus Uji Preset Risiko dan menyempurnakan tutorial sekali jalan agar memunculkan popup lalu otomatis scroll ke bukti dengan popup penjelasan sebelum lanjut ke langkah berikutnya.",
					"Membuat efek highlight memudar otomatis setelah 3 detik (termasuk pada tabel Neraca setelah Settle Clearing).",
					"Menghubungkan tombol aksi (Cek Saldo, Kirim Transfer, Top-Up, Settle Clearing) ke auto-scroll bagian info/tabel yang sesuai.",
					"Mengubah preset risiko menjadi batas nominal dinamis yang bisa diatur bebas oleh pengguna sehingga Kirim Transfer langsung terblokir jika melebihi batas yang diinput.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Adds a risk preset tutorial step, proof popups between walkthrough steps, 3-second highlight fade-out, auto-scroll for action buttons to their relevant view, and a user-configurable risk threshold.",
				Changes: []string{
					"Added a Risk Preset test step and updated walkthrough flow to show a popup, auto-scroll to proof with an explanation popup, and advance to the next step.",
					"Made highlight rings fade out automatically after 3 seconds (including on Trial Balance after Settle Clearing).",
					"Added auto-scroll from action buttons (Check Balance, Send Transfer, Top-Up, Settle Clearing) to their corresponding output or table section.",
					"Turned risk preset into a custom numeric threshold so Send Transfer triggers a risk block whenever transfer amount exceeds the configured risk limit.",
				},
			},
		},
		{
			Version: "v0.7.3",
			TypeID:  "PATCH — Tutorial Arah Klik, Konfirmasi & Scroll Settle, Sort/Filter Audit & Konteks Risiko",
			TypeEN:  "PATCH — Action-Guided Walkthrough, Settle Confirm & Scroll, Audit Sort/Filters & Risk Context",
			ID: LocalizedRelease{
				Summary: "Mengubah tutorial sekali jalan menjadi panduan klik tombol/aksi langsung, menambahkan konfirmasi + auto-scroll ke Neraca pada Settle Clearing, menyempurnakan filter & sort klik kolom di Buku Besar Audit, serta memperbaiki konteks nominal < 1.000.000 pada preset risiko.",
				Changes: []string{
					"Tutorial sekali jalan mengarahkan pengguna menekan tombol/aksi terkait dengan highlight target dan panel panduan interaktif.",
					"Menambahkan dialog konfirmasi pada Settle Clearing (1000 → 1010) dan otomatis scroll ke tabel Neraca Saldo setelah selesai.",
					"Mengganti ID Baris menjadi No. di Buku Besar Audit, menambah urutan Terbaru/Terlama, filter Nama Akun, serta sort ASC/DESC/Default saat header kolom diklik.",
					"Menyesuaikan pesan konfirmasi preset risiko bila nominal diatur di bawah 1.000.000.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Turns auto walkthrough into action-guided prompts, adds confirmation + auto-scroll to Trial Balance on Settle Clearing, adds column-click ASC/DESC/reset sorting & account/order filters in Ledger Audit, and fixes < 1,000,000 risk preset wording.",
				Changes: []string{
					"Walkthrough guides users to click target buttons/controls with highlight focus.",
					"Added confirmation modal for Settle Clearing (1000 → 1010) and automatic scroll to the Trial Balance table upon completion.",
					"Replaced Line ID with No. in Ledger Audit, added Newest/Oldest order and Account Name filters, and enabled 3-state column header sorting.",
					"Adjusted risk preset modal wording when amount is below 1,000,000.",
				},
			},
		},
		{
			Version: "v0.7.2",
			TypeID:  "PATCH — Highlight Walkthrough, Format WIB, Scroll JSON & Paginasi Audit (10 Row)",
			TypeEN:  "PATCH — Walkthrough Highlight, WIB Date Format, Scrollable JSON & 10-Row Audit Pagination",
			ID: LocalizedRelease{
				Summary: "Menambahkan highlight target saat walkthrough otomatis, format tanggal/waktu WIB (contoh: Sabtu, 5 Desember 2026), kotak JSON dengan scroll internal, serta paginasi Buku Besar Audit maksimal 10 baris per halaman.",
				Changes: []string{
					"Memperbaiki scroll dan menambahkan highlight visual pada elemen target di setiap langkah Jalankan Sekali Jalan (Otomatis).",
					"Memformat tanggal & waktu menjadi zona waktu WIB (contoh: Sabtu, 5 Desember 2026) pada Buku Besar Audit.",
					"Membatasi tinggi kotak JSON response dengan scroll internal agar halaman tetap ringkas.",
					"Membatasi tampilan Buku Besar Audit maksimal 10 baris per halaman dengan tombol Sebelumnya (Previous) dan Berikutnya (Next).",
				},
			},
			EN: LocalizedRelease{
				Summary: "Adds target element highlighting during auto walkthrough, WIB locale date formatting (e.g. Saturday, December 5, 2026), internally scrollable JSON box, and 10-row pagination in Ledger Audit.",
				Changes: []string{
					"Improved scrolling and added visual highlight focus on target elements during Run Full Walkthrough (Auto).",
					"Formatted timestamps into WIB locale dates (e.g. Saturday, December 5, 2026) in the Ledger Audit table.",
					"Capped JSON response box height with internal scrolling so the page stays compact.",
					"Paginated Ledger Audit to at most 10 rows per page with Previous and Next navigation controls.",
				},
			},
		},
		{
			Version: "v0.7.1",
			TypeID:  "PATCH — Perbaikan Migrasi Akun Ekuitas, Refresh Summary Nyata & Validasi Ketat",
			TypeEN:  "PATCH — Equity Account Migration Fix, Live Summary Refresh & Strict Validation",
			ID: LocalizedRelease{
				Summary: "Memperbaiki tipe akun 3000 (EQUITY_TOPUP) pada database lama, membuat tombol Generate Ulang Summary menarik data terbaru dari server lengkap dengan stempel waktu, serta memperketat validasi input.",
				Changes: []string{
					"Memperbaiki migrasi skema agar akun 3000 (EQUITY_TOPUP) selalu bertipe EQUITY (normal CREDIT) dan akun 1000/1010 bertipe ASSET (normal DEBIT).",
					"Memperbaiki tombol Generate Ulang Summary agar melakukan sinkronisasi data terbaru dan menampilkan waktu pembaruan ringkasan.",
					"Menambahkan validasi ketat pada payload settlement, nominal positif berhingga (finite), serta urutan tanggal sebelum request dikirim.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Fixes equity account (3000) type migration on existing databases, makes Regenerate Summary fetch fresh server data with a timestamp, and tightens input validation.",
				Changes: []string{
					"Fixed schema migration so account 3000 (EQUITY_TOPUP) is always EQUITY (normal CREDIT) and accounts 1000/1010 are ASSET (normal DEBIT).",
					"Fixed Regenerate Summary to fetch fresh ledger & trial balance data and display a live refresh timestamp.",
					"Added strict validation on settlement payloads, finite positive amounts, and date bounds before requests are sent.",
				},
			},
		},
		{
			Version: "v0.7.0",
			TypeID:  "MINOR — Standar Akuntansi Ganda Global, Settlement Kliring & Rekonsiliasi",
			TypeEN:  "MINOR — Global Double-Entry Standards, Clearing Settlement & Reconciliation",
			ID: LocalizedRelease{
				Summary: "Menambahkan kategori akun (ASSET/EQUITY), penyelesaian pos kliring 1000 ke rekening penyelesaian 1010, kolom Saldo Debit & Saldo Kredit terpisah di Neraca Saldo, serta pemeriksa rekonsiliasi saldo tersimpan vs buku besar.",
				Changes: []string{
					"Menambahkan akun penyelesaian 1010 (SETTLEMENT_BANK) dan endpoint POST /v1/clearing/settle untuk menyelesaikan saldo pos kliring 1000 secara seimbang.",
					"Menambahkan klasifikasi tipe akun (ASSET/EQUITY) dan pemisahan mutasi (Total DEBIT/CREDIT) vs posisi saldo (Saldo DEBIT/CREDIT) di Neraca Saldo.",
					"Menambahkan endpoint GET /v1/reconciliation dan kartu status rekonsiliasi untuk memverifikasi kecocokan saldo tersimpan dengan jurnal.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Adds account types (ASSET/EQUITY), clearing settlement from 1000 to 1010, split Debit Balance & Credit Balance columns in Trial Balance, and stored-vs-ledger balance reconciliation.",
				Changes: []string{
					"Added settlement account 1010 (SETTLEMENT_BANK) and POST /v1/clearing/settle to settle clearing account 1000 with a balanced journal.",
					"Added account type classification (ASSET/EQUITY) and separated cumulative turnover (Total DEBIT/CREDIT) from ending balances (Debit/Credit Balance) in Trial Balance.",
					"Added GET /v1/reconciliation and reconciliation status checks verifying stored account balances match journal lines.",
				},
			},
		},
		{
			Version: "v0.6.0",
			TypeID:  "MINOR — Filter DEBIT/CREDIT, Validasi Ketat, Spasi Tombol & AI Summary Interaktif",
			TypeEN:  "MINOR — DEBIT/CREDIT Filter, Strict Validation, Button Spacing & Interactive AI Summary",
			ID: LocalizedRelease{
				Summary: "Menampilkan baris jurnal ganda asli (DEBIT & CREDIT) dengan filter khusus DEBIT/CREDIT/Keduanya, validasi tanggal mulai <= tanggal akhir, jarak tombol yang rapi, dan generator ringkasan cerdas (Cashflow, Dampak & Opini).",
				Changes: []string{
					"Menambahkan filter sisi jurnal di Buku Besar Audit: Semua (DEBIT & CREDIT), Khusus DEBIT, atau Khusus CREDIT berdasarkan baris jurnal aktual.",
					"Menambahkan validasi ketat pada rentang tanggal (tanggal mulai tidak boleh lebih dari tanggal akhir) serta nominal dan kunci transaksi.",
					"Merapikan spasi dan tata letak tombol Top-Up serta Preset Risiko Tinggi agar tidak menempel.",
					"Menambahkan panel Summary Interaktif dengan generator otomatis untuk ringkasan Neraca Saldo, Buku Besar, Cashflow, analisis dampak, dan opini.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Displays actual double-entry journal legs with DEBIT/CREDIT/All filter, strict start <= end date validation, cleaner button spacing, and an interactive smart summary engine (Cashflow, Impact & Opinion).",
				Changes: []string{
					"Added journal-side filter in Audit Ledger: All (DEBIT & CREDIT), DEBIT Only, or CREDIT Only backed by actual journal lines.",
					"Added strict validation ensuring start date is not later than end date, alongside amount and key checks.",
					"Improved spacing and layout between Top-Up and High-Risk Preset buttons so controls have clear breathing room.",
					"Added Interactive Summary card with automated summary generation covering Trial Balance, Audit Ledger, Cashflow, impact analysis, and opinion.",
				},
			},
		},
		{
			Version: "v0.5.0",
			TypeID:  "MINOR — Double-Entry Akuntansi Balance & Neraca Saldo",
			TypeEN:  "MINOR — Balanced Double-Entry Bookkeeping & Trial Balance",
			ID: LocalizedRelease{
				Summary: "Pencatatan jurnal ganda seimbang (DEBIT = CREDIT) dengan akun kliring (1000) dan ekuitas top-up (3000), validasi sebelum commit, serta endpoint & panel Neraca Saldo (Trial Balance).",
				Changes: []string{
					"Menambahkan jurnal ganda (journal_entries & journal_lines) pada TOPUP dan TRANSFER dengan validasi wajib balance sebelum commit.",
					"Menambahkan akun sistem 1000 (CASH_CLEARING) dan 3000 (EQUITY_TOPUP) agar setiap transaksi memiliki pasangan debit dan kredit yang seimbang.",
					"Menambahkan endpoint GET /v1/trial-balance dan panel Neraca Saldo di UI untuk memverifikasi total DEBIT = total CREDIT.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Balanced double-entry journals (DEBIT = CREDIT) with clearing (1000) and top-up equity (3000) accounts, pre-commit balance checks, and Trial Balance endpoint & UI.",
				Changes: []string{
					"Added double-entry journals (journal_entries & journal_lines) on TOPUP and TRANSFER with pre-commit balance validation.",
					"Added system accounts 1000 (CASH_CLEARING) and 3000 (EQUITY_TOPUP) so every transaction has balanced debit and credit legs.",
					"Added GET /v1/trial-balance endpoint and Trial Balance card in UI to verify total DEBIT equals total CREDIT.",
				},
			},
		},
		{
			Version: "v0.4.0",
			TypeID:  "MINOR — Audit Debit/Kredit, Popup Konfirmasi & Fokus Tutorial",
			TypeEN:  "MINOR — Debit/Credit Audit, Confirm Modals & Focused Walkthrough",
			ID: LocalizedRelease{
				Summary: "Pencatatan top-up dan transfer di riwayat audit, filter rentang tanggal/seluruh waktu, popup konfirmasi, nominal kustom, fixed header, dan perbaikan double-click langkah 2.",
				Changes: []string{
					"Top-up dan transfer tercatat di riwayat ledger lengkap dengan ringkasan saldo masuk/keluar.",
					"Menambahkan filter rentang tanggal (dari – sampai) serta mode seluruh waktu (dari awal sampai saat ini).",
					"Menambahkan popup konfirmasi yakin/tidak untuk top-up (dengan nominal bebas) dan preset risiko tinggi (dengan nominal kustom).",
					"Menjadikan bar bahasa (ID/EN) dan versi berposisi fixed agar tidak bergeser saat ganti bahasa.",
					"Memperbaiki langkah 2 tutorial agar tahan double-click dan konsisten menghasilkan COMMITTED.",
					"Menambahkan mode sekali jalan otomatis yang melakukan auto-scroll dan memunculkan dialog fokus untuk orang awam.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Top-up and transfer audit history, date-range or all-time filters, confirmation modals, custom amounts, fixed top bar, and step-2 double-click guard.",
				Changes: []string{
					"Recorded top-up and transfer entries in ledger history with inflow/outflow totals.",
					"Added date-range filtering (from – to) as well as all-time view from inception to now.",
					"Added confirmation modals for custom-amount top-up and custom-amount high-risk presets.",
					"Fixed the language switcher (ID/EN) and version badge position so switching languages never shifts layout.",
					"Hardened tutorial step 2 against double-clicks so it consistently produces COMMITTED.",
					"Added auto-scroll plus focused tutorial dialog popups for non-technical users during full walkthrough.",
				},
			},
		},
		{
			Version: "v0.3.0",
			TypeID:  "MINOR — Fitur Baru & Panduan Interaktif",
			TypeEN:  "MINOR — Backward-Compatible Feature & Guided UX",
			ID: LocalizedRelease{
				Summary: "Pelacakan saldo akun, top-up demo, peralihan bahasa seragam (ID/EN), dan tutorial interaktif sekali jalan.",
				Changes: []string{
					"Menambahkan pelacakan saldo akun otomatis (saldo awal 1.000.000) dan fitur top-up.",
					"Menambahkan tutorial 4 langkah interaktif dengan mode eksekusi otomatis sekali jalan untuk pengguna awam.",
					"Menambahkan tombol ganti bahasa (ID / EN) yang menyelaraskan seluruh teks UI, panduan, dan catatan rilis.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Account balance tracking, demo top-up, unified language switcher (ID/EN), and one-click auto walkthrough.",
				Changes: []string{
					"Added account balance tracking with automatic initial balance (1,000,000) and top-up action.",
					"Added interactive 4-step walkthrough with one-click full auto-run for non-technical users.",
					"Added language switcher (ID / EN) that updates UI labels, guides, walkthroughs, and release notes together.",
				},
			},
		},
		{
			Version: "v0.2.0",
			TypeID:  "MINOR — Playground Web, Audit & Hardening",
			TypeEN:  "MINOR — Web Playground, Audit & Hardening",
			ID: LocalizedRelease{
				Summary: "Antarmuka Web Playground, endpoint pembacaan riwayat transaksi, graceful shutdown, dan integration test.",
				Changes: []string{
					"Menambahkan Web Playground interaktif di GET / untuk pengujian langsung dari browser.",
					"Menambahkan endpoint GET /v1/entries dan GET /v1/entries/{idempotency_key} untuk audit transaksi.",
					"Menambahkan graceful shutdown menggunakan signal.NotifyContext dan http.Server.Shutdown.",
					"Menambahkan pengujian integrasi otomatis di integration_test.go dengan database SQLite sementara.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Interactive Web Playground, ledger query endpoints, graceful shutdown, and integration tests.",
				Changes: []string{
					"Added browser-based Web Playground at GET / for instant hands-on testing.",
					"Added GET /v1/entries and GET /v1/entries/{idempotency_key} endpoints for ledger inspection.",
					"Implemented graceful shutdown via signal.NotifyContext and http.Server.Shutdown.",
					"Added automated integration tests in integration_test.go backed by temporary SQLite databases.",
				},
			},
		},
		{
			Version: "v0.1.0",
			TypeID:  "INITIAL RELEASE — Pondasi Microservices Inti",
			TypeEN:  "INITIAL RELEASE — Core Microservices Foundation",
			ID: LocalizedRelease{
				Summary: "Arsitektur tiga layanan Go dengan idempotency key anti-duplikasi dan evaluasi batas risiko otomatis.",
				Changes: []string{
					"Membangun api-gateway (:8080) dengan header X-Request-ID dan batas timeout 2 detik.",
					"Membangun risk-service (:8081) untuk mengevaluasi nominal transfer terhadap batas risiko aman.",
					"Membangun ledger-service (:8082) berbasis SQLite dengan deduplikasi idempotency_key.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Three-service Go architecture with idempotency key deduplication and automated risk threshold checks.",
				Changes: []string{
					"Built api-gateway (:8080) with X-Request-ID correlation header and 2s downstream timeout.",
					"Built risk-service (:8081) to evaluate transfer amounts against safe risk thresholds.",
					"Built ledger-service (:8082) backed by SQLite with idempotency_key deduplication.",
				},
			},
		},
	}
}

const demoUIHTML = `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>PulseLedger</title>
  <style>
    :root {
      --bg: #11161c;
      --panel: #19212a;
      --panel-soft: #141b22;
      --border: #2c3846;
      --text: #e4ebf1;
      --muted: #98a6b5;
      --accent: #3b82f6;
      --accent-hover: #2563eb;
      --ok: #22c55e;
      --warn: #eab308;
      --err: #ef4444;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      padding-top: 68px;
      font-family: ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.55;
    }
    .fixed-topbar {
      position: fixed;
      top: 0;
      left: 0;
      right: 0;
      height: 56px;
      z-index: 900;
      background: rgba(17, 22, 28, 0.96);
      border-bottom: 1px solid var(--border);
      backdrop-filter: blur(8px);
    }
    .fixed-topbar-inner {
      max-width: 1060px;
      height: 100%;
      margin: 0 auto;
      padding: 0 20px;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 12px;
    }
    .brand-mini { font-weight: 700; font-size: 0.95rem; white-space: nowrap; }
    .fixed-right { display: flex; align-items: center; gap: 10px; flex-shrink: 0; }
    .version-pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      background: var(--panel);
      border: 1px solid var(--border);
      padding: 5px 10px;
      border-radius: 999px;
      font-size: 0.8rem;
      white-space: nowrap;
    }
    .version-tag {
      background: rgba(34, 197, 94, 0.16);
      color: #86efac;
      font-weight: 700;
      padding: 1px 7px;
      border-radius: 999px;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    }
    .lang-switch {
      display: inline-flex;
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 8px;
      overflow: hidden;
      flex-shrink: 0;
    }
    .lang-btn {
      border: none;
      background: transparent;
      color: var(--muted);
      padding: 6px 11px;
      font-size: 0.8rem;
      font-weight: 700;
      cursor: pointer;
      min-width: 38px;
    }
    .lang-btn.active { background: var(--accent); color: #fff; }
    .container { max-width: 1060px; margin: 18px auto 64px; padding: 0 20px; }
    h1 { margin: 0; font-size: 1.5rem; letter-spacing: -0.01em; }
    .subtitle { color: var(--muted); font-size: 0.92rem; margin-top: 4px; }
    .card {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 20px;
      margin-bottom: 18px;
      scroll-margin-top: 76px;
      transition: border-color 0.6s ease, box-shadow 0.6s ease, outline-color 0.6s ease;
    }
    .tour-highlight {
      border-color: #60a5fa !important;
      box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.35) !important;
      outline: 2px solid #93c5fd !important;
      scroll-margin-top: 84px;
      transition: border-color 0.6s ease, box-shadow 0.6s ease, outline-color 0.6s ease;
    }
    .card-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 12px;
      margin-bottom: 12px;
    }
    .card-title { margin: 0; font-size: 1.08rem; }
    .badge {
      display: inline-block;
      font-size: 0.76rem;
      padding: 4px 10px;
      border-radius: 999px;
      background: rgba(59, 130, 246, 0.16);
      color: #93c5fd;
    }
    .badge.ok {
      background: rgba(34, 197, 94, 0.16);
      color: #86efac;
    }
    .badge.warn {
      background: rgba(234, 179, 8, 0.16);
      color: #fde047;
    }
    .tutorial-box {
      background: var(--panel-soft);
      border: 1px solid #35495e;
      border-radius: 10px;
      padding: 16px;
      margin-top: 12px;
    }
    .step-indicator { font-size: 0.8rem; color: #93c5fd; font-weight: 700; margin-bottom: 4px; }
    .step-title { font-size: 1.03rem; font-weight: 700; margin: 0 0 6px; }
    .step-desc, .step-why { margin: 0 0 8px; font-size: 0.9rem; }
    .step-why { color: var(--muted); }
    .step-log {
      margin-top: 12px;
      padding: 10px 12px;
      border-radius: 8px;
      background: #10161d;
      border: 1px solid var(--border);
      font-size: 0.84rem;
      color: var(--muted);
    }
    .grid-form {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(185px, 1fr));
      gap: 14px;
      margin-bottom: 14px;
    }
    .sub-panel {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 16px;
      margin-top: 16px;
    }
    .risk-active-chip {
      display: inline-block;
      margin-top: 6px;
      font-size: 0.8rem;
      color: #fde047;
    }
    label { display: block; font-size: 0.82rem; color: var(--muted); margin-bottom: 6px; }
    input, select {
      width: 100%;
      padding: 9px 11px;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: #10161c;
      color: var(--text);
      font-size: 0.9rem;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 12px;
      margin-top: 6px;
    }
    button.action-btn {
      border: none;
      border-radius: 8px;
      padding: 9px 15px;
      font-size: 0.86rem;
      font-weight: 600;
      cursor: pointer;
      color: #fff;
      background: var(--accent);
    }
    button.action-btn:hover:not(:disabled) { background: var(--accent-hover); }
    button.action-btn:disabled { opacity: 0.55; cursor: not-allowed; }
    button.action-btn.secondary {
      background: #25313f;
      color: var(--text);
      border: 1px solid var(--border);
    }
    button.action-btn.secondary:hover:not(:disabled) { background: #303f50; }
    .validation-msg {
      margin-top: 10px;
      padding: 9px 12px;
      border-radius: 8px;
      font-size: 0.85rem;
      background: rgba(239, 68, 68, 0.14);
      border: 1px solid rgba(239, 68, 68, 0.45);
      color: #fca5a5;
      display: none;
    }
    .validation-msg.show { display: block; }
    .friendly-summary {
      padding: 10px 12px;
      border-radius: 8px;
      background: var(--panel-soft);
      border: 1px solid var(--border);
      margin-bottom: 10px;
      font-size: 0.88rem;
    }
    .meta-bar {
      display: flex;
      flex-wrap: wrap;
      gap: 16px;
      font-size: 0.84rem;
      color: var(--muted);
      margin-bottom: 10px;
    }
    pre {
      margin: 0;
      padding: 14px;
      border-radius: 8px;
      background: #0c1015;
      border: 1px solid var(--border);
      max-height: 270px;
      overflow: auto;
      font-size: 0.82rem;
    }
    .audit-summary { display: flex; flex-wrap: wrap; gap: 12px; margin: 14px 0; font-size: 0.86rem; }
    .audit-pill {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      padding: 7px 12px;
      border-radius: 8px;
    }
    .audit-table-wrap { overflow-x: auto; margin-top: 10px; }
    table { width: 100%; border-collapse: collapse; font-size: 0.84rem; }
    th, td {
      padding: 9px 10px;
      border-bottom: 1px solid var(--border);
      text-align: left;
      white-space: nowrap;
    }
    th { color: var(--muted); font-weight: 600; background: var(--panel-soft); }
    th.sortable {
      cursor: pointer;
      user-select: none;
    }
    th.sortable:hover { color: var(--text); background: #1a2430; }
    .sort-ind {
      margin-left: 4px;
      font-size: 0.74rem;
      color: #93c5fd;
    }
    .pagination-bar {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 12px;
      margin-top: 14px;
    }
    .page-info { font-size: 0.84rem; color: var(--muted); }
    .dir-credit { color: var(--ok); font-weight: 700; }
    .dir-debit { color: #93c5fd; font-weight: 700; }
    .status-ok { color: var(--ok); font-weight: 700; }
    .status-warn { color: var(--warn); font-weight: 700; }
    .status-err { color: var(--err); font-weight: 700; }
    .summary-meta {
      margin-top: 8px;
      font-size: 0.8rem;
      color: var(--muted);
    }
    .summary-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(270px, 1fr));
      gap: 14px;
      margin-top: 12px;
    }
    .summary-box {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 14px;
    }
    .summary-box.refreshed {
      border-color: rgba(34, 197, 94, 0.55);
    }
    .summary-box-title {
      font-size: 0.92rem;
      font-weight: 700;
      margin: 0 0 8px;
      color: #93c5fd;
    }
    .summary-box p {
      margin: 0 0 8px;
      font-size: 0.88rem;
      color: var(--text);
    }
    .summary-box p:last-child { margin-bottom: 0; }
    .release-item {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 14px;
      margin-top: 12px;
    }
    .release-top {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 8px;
      margin-bottom: 6px;
    }
    .release-ver {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-weight: 700;
      font-size: 0.95rem;
      color: #93c5fd;
    }
    .change-list { margin: 8px 0 0; padding-left: 18px; font-size: 0.88rem; }
    .change-list li { margin-bottom: 5px; }
    .modal-backdrop {
      position: fixed;
      inset: 0;
      z-index: 1200;
      background: rgba(5, 8, 12, 0.72);
      display: none;
      align-items: center;
      justify-content: center;
      padding: 20px;
    }
    .modal-backdrop.open { display: flex; }
    .modal-card {
      width: 100%;
      max-width: 520px;
      background: var(--panel);
      border: 1px solid #3c4f63;
      border-radius: 12px;
      padding: 20px;
      box-shadow: 0 20px 50px rgba(0, 0, 0, 0.55);
    }
    .modal-title { margin: 0 0 8px; font-size: 1.08rem; }
    .modal-body { margin: 0 0 14px; font-size: 0.9rem; color: var(--text); }
    .modal-note { margin: 0 0 16px; font-size: 0.84rem; color: var(--muted); }
  </style>
</head>
<body>
  <div class="fixed-topbar">
    <div class="fixed-topbar-inner">
      <div class="brand-mini">PulseLedger</div>
      <div class="fixed-right">
        <div class="lang-switch" role="group" aria-label="Language Switcher">
          <button type="button" class="lang-btn active" id="btnLangID" onclick="setLanguage('id')">ID</button>
          <button type="button" class="lang-btn" id="btnLangEN" onclick="setLanguage('en')">EN</button>
        </div>
        <div class="version-pill">
          <span id="versionLabel"></span>
          <span class="version-tag" id="headerVersion">v0.7.4</span>
          <span style="color: var(--muted);">SemVer</span>
        </div>
      </div>
    </div>
  </div>

  <div class="container">
    <div style="margin-bottom: 18px;">
      <h1 id="appTitle">PulseLedger</h1>
      <div class="subtitle" id="appSubtitle"></div>
    </div>

    <div class="card" id="sectionTutorial">
      <div class="card-header">
        <h2 class="card-title" id="tutorialSectionTitle"></h2>
        <span class="badge" id="tutorialBadge"></span>
      </div>
      <div style="color: var(--muted); font-size: 0.88rem;" id="tutorialIntro"></div>

      <div class="tutorial-box">
        <div class="step-indicator" id="stepCounter"></div>
        <h3 class="step-title" id="stepTitle"></h3>
        <p class="step-desc" id="stepDesc"></p>
        <p class="step-why" id="stepWhy"></p>
        <div class="actions">
          <button type="button" class="action-btn" id="btnRunStep" onclick="runCurrentTutorialStep()"></button>
          <button type="button" class="action-btn secondary" id="btnAutoWalkthrough" onclick="runAutoWalkthrough()"></button>
          <button type="button" class="action-btn secondary" id="btnPrevStep" onclick="prevTutorialStep()"></button>
          <button type="button" class="action-btn secondary" id="btnNextStep" onclick="nextTutorialStep()"></button>
        </div>
        <div class="step-log" id="walkthroughStatus"></div>
      </div>
    </div>

    <div class="card" id="sectionTester">
      <h2 class="card-title" style="margin-bottom: 14px;" id="testerTitle"></h2>
      <div class="grid-form">
        <div>
          <label for="idemKey" id="labelIdemKey"></label>
          <input id="idemKey" type="text" value="tx-tutorial-001" />
        </div>
        <div>
          <label for="accountId" id="labelAccountId"></label>
          <input id="accountId" type="text" value="acc-101" />
        </div>
        <div>
          <label for="amount" id="labelAmount"></label>
          <input id="amount" type="number" value="250000" min="1" />
        </div>
      </div>

      <div class="actions">
        <button type="button" class="action-btn" id="btnSendTransfer" onclick="sendTransfer(true)"></button>
        <button type="button" class="action-btn secondary" id="btnCheckBalance" onclick="checkBalance(true)"></button>
        <button type="button" class="action-btn secondary" id="btnSettleClearing" onclick="requestSettleConfirm()"></button>
      </div>

      <div class="sub-panel" id="riskTopupPanel">
        <div class="grid-form" style="margin-bottom: 12px;">
          <div>
            <label for="topupAmount" id="labelTopupAmount"></label>
            <input id="topupAmount" type="number" value="500000" min="1" />
          </div>
          <div>
            <label for="riskLimitAmount" id="labelRiskLimitAmount"></label>
            <input id="riskLimitAmount" type="number" value="1000000" min="1" />
            <div class="risk-active-chip" id="activeRiskCapLabel"></div>
          </div>
        </div>
        <div class="actions">
          <button type="button" class="action-btn secondary" id="btnTopUp" onclick="requestTopUpConfirm()"></button>
          <button type="button" class="action-btn secondary" id="btnSaveRiskCap" onclick="requestSaveRiskCapConfirm()"></button>
        </div>
      </div>

      <div class="validation-msg" id="testerValidation"></div>
    </div>

    <div class="card" id="sectionResponse">
      <div class="friendly-summary" id="plainResultSummary"></div>
      <div class="meta-bar">
        <div><span id="labelHttpStatus"></span> <span id="httpStatus">-</span></div>
        <div><span id="labelReqId"></span> <span id="reqId">-</span></div>
      </div>
      <pre id="responseBox"></pre>
    </div>

    <div class="card" id="sectionSmartSummary">
      <div class="card-header">
        <h2 class="card-title" id="smartSummaryTitle"></h2>
        <div class="actions" style="margin-top: 0;">
          <span class="badge ok" id="smartSummaryBadge"></span>
          <button type="button" class="action-btn" id="btnGenerateSummary" onclick="regenerateSummaryLive()"></button>
        </div>
      </div>
      <div style="color: var(--muted); font-size: 0.86rem;" id="smartSummaryDesc"></div>
      <div class="summary-meta" id="summaryRefreshMeta"></div>
      <div class="summary-grid" id="smartSummaryCards"></div>
    </div>

    <div class="card" id="sectionTrialBalance">
      <div class="card-header">
        <h2 class="card-title" id="tbTitle"></h2>
        <div class="actions" style="margin-top: 0;">
          <span class="badge ok" id="tbBadge"></span>
          <button type="button" class="action-btn secondary" id="btnRefreshTB" onclick="refreshAccountingViews(true)"></button>
        </div>
      </div>
      <div style="color: var(--muted); font-size: 0.86rem;" id="tbDesc"></div>
      <div class="audit-summary" id="tbTotals"></div>
      <div class="audit-table-wrap">
        <table>
          <thead>
            <tr>
              <th id="thTbAcc"></th>
              <th id="thTbName"></th>
              <th id="thTbType"></th>
              <th id="thTbNormal"></th>
              <th id="thTbDebit"></th>
              <th id="thTbCredit"></th>
              <th id="thTbDebitBal"></th>
              <th id="thTbCreditBal"></th>
              <th id="thTbRecon"></th>
            </tr>
          </thead>
          <tbody id="tbTableBody"></tbody>
        </table>
      </div>
    </div>

    <div class="card" id="sectionAudit">
      <div class="card-header">
        <h2 class="card-title" id="auditTitle"></h2>
      </div>
      <div style="color: var(--muted); font-size: 0.86rem; margin-bottom: 12px;" id="auditDesc"></div>

      <div class="grid-form">
        <div>
          <label for="orderFilter" id="labelOrderFilter"></label>
          <select id="orderFilter" onchange="onAuditFilterChange()">
            <option value="NEWEST" id="optOrderNewest"></option>
            <option value="OLDEST" id="optOrderOldest"></option>
          </select>
        </div>
        <div>
          <label for="accountFilter" id="labelAccountFilter"></label>
          <select id="accountFilter" onchange="onAuditFilterChange()">
            <option value="ALL" id="optAccAll"></option>
          </select>
        </div>
        <div>
          <label for="sideFilter" id="labelSideFilter"></label>
          <select id="sideFilter" onchange="onSideFilterChange()">
            <option value="ALL" id="optSideAll"></option>
            <option value="DEBIT" id="optSideDebit"></option>
            <option value="CREDIT" id="optSideCredit"></option>
          </select>
        </div>
      </div>

      <div class="grid-form">
        <div>
          <label for="fromDate" id="labelFromDate"></label>
          <input id="fromDate" type="date" onchange="validateDateInputs()" />
        </div>
        <div>
          <label for="toDate" id="labelToDate"></label>
          <input id="toDate" type="date" onchange="validateDateInputs()" />
        </div>
      </div>

      <div class="actions">
        <button type="button" class="action-btn" id="btnFilterRange" onclick="loadLedgerEntries(false, true)"></button>
        <button type="button" class="action-btn secondary" id="btnAllTime" onclick="loadLedgerEntries(true, true)"></button>
        <button type="button" class="action-btn secondary" id="btnResetSort" onclick="resetAuditSort()"></button>
      </div>

      <div class="validation-msg" id="auditValidation"></div>
      <div class="audit-summary" id="auditTotals"></div>

      <div class="audit-table-wrap">
        <table>
          <thead>
            <tr>
              <th class="sortable" data-sort="no" onclick="toggleColumnSort('no')" id="thNo"></th>
              <th class="sortable" data-sort="entry_type" onclick="toggleColumnSort('entry_type')" id="thType"></th>
              <th class="sortable" data-sort="side" onclick="toggleColumnSort('side')" id="thSide"></th>
              <th class="sortable" data-sort="account_id" onclick="toggleColumnSort('account_id')" id="thAccount"></th>
              <th class="sortable" data-sort="account_name" onclick="toggleColumnSort('account_name')" id="thAccountName"></th>
              <th class="sortable" data-sort="amount" onclick="toggleColumnSort('amount')" id="thAmount"></th>
              <th class="sortable" data-sort="status" onclick="toggleColumnSort('status')" id="thStatus"></th>
              <th class="sortable" data-sort="idempotency_key" onclick="toggleColumnSort('idempotency_key')" id="thKey"></th>
              <th class="sortable" data-sort="created_at" onclick="toggleColumnSort('created_at')" id="thTime"></th>
            </tr>
          </thead>
          <tbody id="ledgerTableBody"></tbody>
        </table>
      </div>

      <div class="pagination-bar">
        <div class="page-info" id="auditPageInfo"></div>
        <div class="actions" style="margin-top: 0;">
          <button type="button" class="action-btn secondary" id="btnPrevPage" onclick="prevAuditPage()"></button>
          <button type="button" class="action-btn secondary" id="btnNextPage" onclick="nextAuditPage()"></button>
        </div>
      </div>
    </div>

    <div class="card" id="sectionReleases">
      <div class="card-header">
        <h2 class="card-title" id="releaseHistoryTitle"></h2>
        <button type="button" class="action-btn secondary" id="btnInspectVersion" onclick="loadVersionInfo(true)"></button>
      </div>
      <div style="color: var(--muted); font-size: 0.85rem;" id="semverExplanation"></div>
      <div id="releaseList"></div>
    </div>
  </div>

  <div class="modal-backdrop" id="modalBackdrop" role="dialog" aria-modal="true">
    <div class="modal-card">
      <h3 class="modal-title" id="modalTitle"></h3>
      <p class="modal-body" id="modalBody"></p>
      <p class="modal-note" id="modalNote"></p>
      <div class="actions" id="modalActions"></div>
    </div>
  </div>

  <script>
    const PAGE_SIZE = 10;
    const HIGHLIGHT_DURATION_MS = 3000;

    const i18n = {
      id: {
        appTitle: "PulseLedger",
        appSubtitle: "Sistem microservices Go dengan kaidah double-entry global, settlement kliring, rekonsiliasi saldo, cek risiko & anti-ganda",
        versionLabel: "Versi Aktif",
        tutorialSectionTitle: "Tutorial Interaktif Langkah demi Langkah (Untuk Orang Awam)",
        tutorialIntro: "Klik \"Jalankan Sekali Jalan (Otomatis)\" untuk menjalankan langkah, melihat popup bukti otomatis di bagian terkait, lalu lanjut ke langkah berikutnya.",
        btnRunStep: "Jalankan Langkah Ini",
        btnAutoWalkthrough: "Jalankan Sekali Jalan (Otomatis)",
        btnPrevStep: "Sebelumnya",
        btnNextStep: "Berikutnya",
        walkthroughIdle: "Siap dijalankan. Klik \"Jalankan Sekali Jalan (Otomatis)\" untuk simulasi otomatis dengan popup bukti.",
        walkthroughRunning: function(idx, total, title) {
          return "Tutorial otomatis (" + idx + "/" + total + "): " + title;
        },
        walkthroughDone: "Tutorial sekali jalan selesai! Semua langkah utama dan bukti hasilnya sudah ditampilkan.",
        testerTitle: "Panel Transaksi, Saldo, Settlement Kliring, Top-Up & Batas Risiko",
        labelIdemKey: "Idempotency Key (Kunci Anti-Potong-Ganda)",
        labelAccountId: "Account ID",
        labelAmount: "Nominal Transfer",
        labelTopupAmount: "Nominal Top-Up (Pilih Sendiri)",
        labelRiskLimitAmount: "Batas Nominal Preset Risiko (Atur Sendiri)",
        activeRiskCapText: function(cap) {
          return "Batas risiko aktif saat ini: " + Number(cap).toLocaleString("id-ID") + " (Kirim Transfer > batas ini langsung kena preset risiko)";
        },
        btnSendTransfer: "Kirim Transfer",
        btnCheckBalance: "Cek Saldo Akun",
        btnSettleClearing: "Settle Clearing (1000 → 1010)",
        btnTopUp: "Top-Up Saldo (Konfirmasi)",
        btnSaveRiskCap: "Atur Batas Risiko (Konfirmasi)",
        errInvalidAccount: "Account ID wajib diisi dan tidak boleh kosong.",
        errInvalidKey: "Idempotency Key wajib diisi agar transaksi aman dari duplikasi.",
        errInvalidAmount: "Nominal harus berupa angka valid lebih besar dari 0.",
        errDateOrder: "Validasi gagal: Tanggal Mulai (Dari Tanggal) tidak boleh lebih besar dari Tanggal Akhir (Sampai Tanggal).",
        plainResultDefault: "Penjelasan hasil dalam bahasa sederhana akan muncul di sini setelah Anda menjalankan aksi.",
        labelHttpStatus: "Status HTTP:",
        labelReqId: "Request ID:",
        smartSummaryTitle: "Summary Interaktif Neraca Saldo, Rekonsiliasi & Cashflow (AI-Assisted)",
        smartSummaryBadge: "Auto-Generated Insight",
        btnGenerateSummary: "Generate Ulang Summary",
        smartSummaryDesc: "Ringkasan otomatis atas Neraca Saldo, rekonsiliasi saldo tersimpan vs jurnal, status pos kliring (1000), arus kas (cashflow), dampak, dan opini.",
        summaryRefreshing: "Menarik data terbaru dari Neraca Saldo, Rekonsiliasi & Buku Besar...",
        summaryRefreshedAt: function(ts) {
          return "Terakhir diperbarui dari server pada: " + ts;
        },
        sumBoxBalanceTitle: "1. Ringkasan Neraca & Rekonsiliasi",
        sumBoxCashflowTitle: "2. Summary Cashflow & Kliring",
        sumBoxImpactTitle: "3. Analisis Dampak & Opini",
        tbTitle: "Neraca Saldo / Trial Balance (Double-Entry, Saldo Normal & Rekonsiliasi)",
        tbDesc: "Memisahkan Total Mutasi (DEBIT/CREDIT) dari Posisi Saldo Akhir (Saldo DEBIT & Saldo Kredit) sekaligus memverifikasi rekonsiliasi saldo tersimpan vs jurnal.",
        btnRefreshTB: "Segarkan Neraca & Rekonsiliasi",
        thTbAcc: "Kode Akun",
        thTbName: "Nama Akun",
        thTbType: "Kategori",
        thTbNormal: "Saldo Normal",
        thTbDebit: "Mutasi DEBIT",
        thTbCredit: "Mutasi CREDIT",
        thTbDebitBal: "Saldo DEBIT",
        thTbCreditBal: "Saldo CREDIT",
        thTbRecon: "Rekonsiliasi",
        auditTitle: "Buku Besar Audit (Jurnal Ganda DEBIT & CREDIT)",
        auditDesc: "Menampilkan baris jurnal ganda asli (DEBIT dan CREDIT) maksimal 10 baris per halaman. Klik judul kolom untuk mengurutkan (ASC / DESC / Default).",
        labelOrderFilter: "Urutan Data (Terbaru / Terlama)",
        optOrderNewest: "Terbaru ke Terlama",
        optOrderOldest: "Terlama ke Terbaru",
        labelAccountFilter: "Filter Nama Akun",
        optAccAll: "Semua Akun",
        labelSideFilter: "Filter Sisi Jurnal",
        optSideAll: "Keduanya (DEBIT & CREDIT)",
        optSideDebit: "Khusus DEBIT",
        optSideCredit: "Khusus CREDIT",
        labelFromDate: "Dari Tanggal (Mulai)",
        labelToDate: "Sampai Tanggal (Akhir)",
        btnFilterRange: "Tampilkan Rentang Tanggal",
        btnAllTime: "Seluruh Waktu (Awal s.d. Saat Ini)",
        btnResetSort: "Reset Urutan Kolom",
        btnPrevPage: "Previous (Sebelumnya)",
        btnNextPage: "Next (Berikutnya)",
        auditPageText: function(page, totalPages, totalRows) {
          return "Halaman " + page + " dari " + totalPages + " (Maks. 10 baris/hal • Total " + totalRows + " baris)";
        },
        thNo: "No.",
        thType: "Jenis",
        thSide: "Sisi Jurnal",
        thAccount: "Kode Akun",
        thAccountName: "Nama Akun",
        thAmount: "Nominal",
        thStatus: "Status",
        thKey: "Kunci / Ref",
        thTime: "Waktu (WIB)",
        releaseHistoryTitle: "Riwayat Versi & Peningkatan per Rilis (SemVer)",
        btnInspectVersion: "Lihat JSON /v1/version",
        semverExplanation: "Kaedah SemVer (MAJOR.MINOR.PATCH): MAJOR = perubahan besar/breaking, MINOR = fitur baru kompatibel, PATCH = perbaikan bug/stabilitas. Riwayat versi lama tetap ditampilkan.",
        modalYes: "Ya, Lanjutkan",
        modalNo: "Tidak / Batal",
        modalSeeProof: "Lihat Bukti & Penjelasan",
        modalNextStep: "Lanjut ke Langkah Berikutnya",
        modalFinishTutorial: "Selesai Tutorial",
        confirmSettleTitle: "Konfirmasi Settlement Kliring (1000 → 1010)",
        confirmSettleBody: "Apakah Anda yakin ingin memindahkan saldo pos kliring (1000) ke rekening penyelesaian (1010 SETTLEMENT_BANK)?",
        confirmSettleNote: "Setelah selesai, tampilan otomatis scroll ke tabel Neraca Saldo dengan highlight 3 detik.",
        confirmTopupTitle: "Konfirmasi Top-Up Saldo",
        confirmTopupBody: function(acc, amt) {
          return "Apakah Anda yakin ingin melakukan TOP-UP sebesar " + Number(amt).toLocaleString("id-ID") + " ke akun " + acc + "?";
        },
        confirmTopupNote: "Jurnal ganda akan mencatat DEBIT pada akun tujuan (ASSET) dan CREDIT pada akun 3000 (EQUITY_TOPUP) secara seimbang.",
        confirmRiskCapTitle: "Konfirmasi Batas Nominal Preset Risiko",
        confirmRiskCapBody: function(cap) {
          return "Apakah Anda yakin ingin mengatur batas nominal preset risiko menjadi " + Number(cap).toLocaleString("id-ID") + "?";
        },
        confirmRiskCapNote: "Jika nominal Kirim Transfer melebihi " + Number(cap).toLocaleString("id-ID") + ", transaksi akan langsung terblokir oleh preset risiko.",
        steps: [
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Langkah 1: Cek Saldo Akun Awal",
            desc: "Memeriksa saldo akun acc-101 dan memastikan jurnal pembukaan seimbang.",
            why: "Bukti tampil di Panel Hasil (HTTP & JSON) untuk memastikan dana awal tersedia.",
            proofExplanation: "Pada panel hasil ini terlihat respons saldo akun acc-101 beserta catatan jurnal pembukaannya."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Langkah 2: Kirim Transfer Valid (COMMITTED)",
            desc: "Mengirim transfer 250.000 dengan kunci unik baru agar tercatat COMMITTED dengan jurnal ganda seimbang.",
            why: "Bukti tampil di Panel Hasil dengan status 201 Created.",
            proofExplanation: "Transfer 250.000 tercatat COMMITTED dengan pasangan jurnal ganda seimbang antara akun dan pos kliring 1000."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Langkah 3: Uji Anti-Potong-Ganda (Idempotency)",
            desc: "Mengirim ulang request dengan kunci yang sama persis untuk memastikan tidak ada jurnal ganda baru.",
            why: "Bukti tampil di Panel Hasil dengan \"duplicate\": true.",
            proofExplanation: "Kunci idempotency yang sama terdeteksi sehingga sistem mengembalikan respons aman (duplicate: true) tanpa menggandakan jurnal."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Langkah 4: Uji Preset Risiko (Melebihi Batas Risiko)",
            desc: "Menetapkan batas risiko di 500.000 lalu menguji transfer 750.000 agar langsung terkena preset risiko.",
            why: "Bukti tampil di Panel Hasil dengan penolakan preset risiko (422 REJECTED).",
            proofExplanation: "Karena nominal transfer (750.000) melebihi batas preset risiko yang diatur (500.000), transfer langsung ditolak oleh preset risiko."
          },
          {
            scrollTargetId: "sectionTrialBalance",
            highlightTargetId: "sectionTrialBalance",
            title: "Langkah 5: Verifikasi Neraca Saldo & Rekonsiliasi",
            desc: "Menyegarkan data Neraca Saldo dan Rekonsiliasi agar keseimbangan DEBIT/CREDIT dan status rekonsiliasi terlihat.",
            why: "Bukti tampil pada tabel Neraca Saldo di bawah.",
            proofExplanation: "Tabel Neraca Saldo menampilkan mutasi DEBIT/CREDIT, posisi saldo akhir, dan status rekonsiliasi tiap akun."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Koneksi gagal. Pastikan api-gateway, risk-service, dan ledger-service sedang berjalan.";
          if (actionType === "risk_reject") {
            return "Terblokir Preset Risiko (422 REJECTED): Nominal transfer (" + Number(data.amount).toLocaleString("id-ID") + ") melebihi batas preset risiko (" + Number(data.risk_limit).toLocaleString("id-ID") + ").";
          }
          if (actionType === "risk_cap") {
            return "Batas preset risiko diperbarui menjadi " + Number(data.risk_limit).toLocaleString("id-ID") + ".";
          }
          if (actionType === "transfer") {
            if (status === 201) return "Berhasil (201 Created): Transfer COMMITTED dengan jurnal ganda seimbang (1000 DEBIT / akun CREDIT). Saldo kini " + Number(data.balance_after).toLocaleString("id-ID") + ".";
            if (status === 200 && data && data.duplicate) return "Anti-Ganda Aktif (200 OK): Request duplikat terdeteksi (duplicate: true). Jurnal tidak digandakan.";
            if (status === 422 && data && data.status === "REJECTED") return "Ditolak Aturan Risiko (422): Nominal melebihi batas risiko aman.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Saldo Tidak Cukup (422): Gunakan Top-Up untuk menambah saldo.";
          }
          if (actionType === "settle") {
            if (status === 200 && data) return "Settlement Kliring Berhasil: " + Number(data.settled_amount).toLocaleString("id-ID") + " dipindahkan dari 1000 ke 1010 SETTLEMENT_BANK.";
            if (status === 422) return "Tidak ada saldo kliring (1000) yang perlu di-settle saat ini.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Saldo akun " + data.account_id + " (" + data.account_name + " / " + data.account_type + "): " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-Up berhasil dengan jurnal ganda seimbang! Saldo " + data.account_id + " kini " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Buku Besar Audit memuat " + data.count + " baris jurnal (filter: " + (data.side_filter || "ALL") + ").";
          }
          if (actionType === "version") {
            if (status === 200 && data) return "Metadata versi " + data.version + " (" + data.versioning_spec + ") berhasil dimuat.";
          }
          return "Respons diterima dengan status HTTP " + status + ".";
        }
      },
      en: {
        appTitle: "PulseLedger",
        appSubtitle: "Go microservices system with global double-entry standards, clearing settlement, balance reconciliation, risk checks & idempotency",
        versionLabel: "Active Release",
        tutorialSectionTitle: "Interactive Step-by-Step Walkthrough (Beginner-Friendly)",
        tutorialIntro: "Click \"Run Full Walkthrough (Auto)\" to run each step, see the result popup, auto-scroll to the proof with an explanation popup, and advance automatically.",
        btnRunStep: "Run This Step",
        btnAutoWalkthrough: "Run Full Walkthrough (Auto)",
        btnPrevStep: "Previous",
        btnNextStep: "Next",
        walkthroughIdle: "Ready. Click \"Run Full Walkthrough (Auto)\" to run all steps with proof popups.",
        walkthroughRunning: function(idx, total, title) {
          return "Auto walkthrough (" + idx + "/" + total + "): " + title;
        },
        walkthroughDone: "Full walkthrough completed! All steps and proof views have been shown.",
        testerTitle: "Transfer, Balance, Clearing Settlement, Top-Up & Risk Cap Panel",
        labelIdemKey: "Idempotency Key (Deduplication Key)",
        labelAccountId: "Account ID",
        labelAmount: "Transfer Amount",
        labelTopupAmount: "Top-Up Amount (Custom)",
        labelRiskLimitAmount: "Risk Preset Limit (Custom)",
        activeRiskCapText: function(cap) {
          return "Active risk limit: " + Number(cap).toLocaleString("en-US") + " (Send Transfer > limit triggers risk block)";
        },
        btnSendTransfer: "Send Transfer",
        btnCheckBalance: "Check Balance",
        btnSettleClearing: "Settle Clearing (1000 → 1010)",
        btnTopUp: "Top-Up Balance (Confirm)",
        btnSaveRiskCap: "Set Risk Limit (Confirm)",
        errInvalidAccount: "Account ID is required and cannot be blank.",
        errInvalidKey: "Idempotency Key is required to prevent duplicate postings.",
        errInvalidAmount: "Amount must be a valid positive number greater than 0.",
        errDateOrder: "Validation error: Start Date (From Date) cannot be later than End Date (To Date).",
        plainResultDefault: "A plain-language summary of the result will appear here after you run an action.",
        labelHttpStatus: "HTTP Status:",
        labelReqId: "Request ID:",
        smartSummaryTitle: "Interactive Trial Balance, Reconciliation & Cashflow Summary (AI-Assisted)",
        smartSummaryBadge: "Auto-Generated Insight",
        btnGenerateSummary: "Regenerate Summary",
        smartSummaryDesc: "Automated analysis over Trial Balance, stored-vs-ledger reconciliation, clearing account (1000) status, cashflow, impact, and opinion.",
        summaryRefreshing: "Fetching live Trial Balance, Reconciliation & Ledger Audit data...",
        summaryRefreshedAt: function(ts) {
          return "Last refreshed from server at: " + ts;
        },
        sumBoxBalanceTitle: "1. Trial Balance & Reconciliation",
        sumBoxCashflowTitle: "2. Cashflow & Clearing Status",
        sumBoxImpactTitle: "3. Impact Analysis & Opinion",
        tbTitle: "Trial Balance (Double-Entry, Normal Balance & Reconciliation)",
        tbDesc: "Separates cumulative turnover (Total DEBIT/CREDIT) from ending balances (Debit Balance & Credit Balance) while verifying stored-vs-journal reconciliation.",
        btnRefreshTB: "Refresh Trial Balance & Recon",
        thTbAcc: "Account ID",
        thTbName: "Account Name",
        thTbType: "Type",
        thTbNormal: "Normal Side",
        thTbDebit: "Turnover DEBIT",
        thTbCredit: "Turnover CREDIT",
        thTbDebitBal: "Debit Balance",
        thTbCreditBal: "Credit Balance",
        thTbRecon: "Reconciliation",
        auditTitle: "Ledger Audit Book (Balanced DEBIT & CREDIT)",
        auditDesc: "Shows actual double-entry journal legs (DEBIT and CREDIT) up to 10 rows per page. Click any column header to sort (ASC / DESC / Default).",
        labelOrderFilter: "Row Order (Newest / Oldest)",
        optOrderNewest: "Newest to Oldest",
        optOrderOldest: "Oldest to Newest",
        labelAccountFilter: "Filter Account Name",
        optAccAll: "All Accounts",
        labelSideFilter: "Journal Side Filter",
        optSideAll: "Both (DEBIT & CREDIT)",
        optSideDebit: "DEBIT Only",
        optSideCredit: "CREDIT Only",
        labelFromDate: "From Date (Start)",
        labelToDate: "To Date (End)",
        btnFilterRange: "Apply Date Range",
        btnAllTime: "All Time (Inception to Now)",
        btnResetSort: "Reset Column Sort",
        btnPrevPage: "Previous",
        btnNextPage: "Next",
        auditPageText: function(page, totalPages, totalRows) {
          return "Page " + page + " of " + totalPages + " (Max 10 rows/page • Total " + totalRows + " rows)";
        },
        thNo: "No.",
        thType: "Type",
        thSide: "Journal Side",
        thAccount: "Account ID",
        thAccountName: "Account Name",
        thAmount: "Amount",
        thStatus: "Status",
        thKey: "Key / Ref",
        thTime: "Time (WIB)",
        releaseHistoryTitle: "Release History & Changes per Version (SemVer)",
        btnInspectVersion: "View /v1/version JSON",
        semverExplanation: "SemVer rule (MAJOR.MINOR.PATCH): MAJOR = breaking change, MINOR = backward-compatible feature, PATCH = bug fix or stability improvement. Older releases stay visible.",
        modalYes: "Yes, Proceed",
        modalNo: "No / Cancel",
        modalSeeProof: "See Proof & Explanation",
        modalNextStep: "Continue to Next Step",
        modalFinishTutorial: "Finish Tutorial",
        confirmSettleTitle: "Confirm Clearing Settlement (1000 → 1010)",
        confirmSettleBody: "Are you sure you want to settle clearing account (1000) into settlement account (1010 SETTLEMENT_BANK)?",
        confirmSettleNote: "After completion, the view automatically scrolls to Trial Balance with a 3-second highlight.",
        confirmTopupTitle: "Confirm Balance Top-Up",
        confirmTopupBody: function(acc, amt) {
          return "Are you sure you want to TOP-UP " + Number(amt).toLocaleString("en-US") + " to account " + acc + "?";
        },
        confirmTopupNote: "Double-entry booking posts DEBIT to the target account (ASSET) and CREDIT to account 3000 (EQUITY_TOPUP) with equal amount.",
        confirmRiskCapTitle: "Confirm Risk Preset Limit",
        confirmRiskCapBody: function(cap) {
          return "Are you sure you want to set the risk preset limit to " + Number(cap).toLocaleString("en-US") + "?";
        },
        confirmRiskCapNote: "Any Send Transfer amount above " + Number(cap).toLocaleString("en-US") + " will be blocked by the risk preset.",
        steps: [
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Step 1: Check Initial Account Balance",
            desc: "Checks acc-101 balance and ensures a balanced opening journal.",
            why: "Proof appears in the Result Panel (HTTP & JSON) showing available balance.",
            proofExplanation: "The Result Panel displays acc-101 balance details and its opening journal."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Step 2: Send Valid Transfer (COMMITTED)",
            desc: "Sends a 250,000 transfer with a fresh key so it commits with balanced double-entry legs.",
            why: "Proof appears in the Result Panel with 201 Created.",
            proofExplanation: "The 250,000 transfer is COMMITTED with balanced DEBIT/CREDIT legs against clearing account 1000."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Step 3: Test Idempotency (Duplicate Guard)",
            desc: "Replays the exact same key to prove no duplicate journal is created.",
            why: "Proof appears in the Result Panel with \"duplicate\": true.",
            proofExplanation: "The duplicate idempotency key returned \"duplicate\": true without creating another journal."
          },
          {
            scrollTargetId: "sectionResponse",
            highlightTargetId: "sectionResponse",
            title: "Step 4: Test Risk Preset (Exceeding Limit)",
            desc: "Sets risk limit to 500,000 and tests a 750,000 transfer so it hits the risk preset.",
            why: "Proof appears in the Result Panel as 422 REJECTED.",
            proofExplanation: "Because 750,000 exceeds the configured risk limit (500,000), the transfer was blocked by the risk preset."
          },
          {
            scrollTargetId: "sectionTrialBalance",
            highlightTargetId: "sectionTrialBalance",
            title: "Step 5: Verify Trial Balance & Reconciliation",
            desc: "Refreshes Trial Balance and reconciliation status across accounts.",
            why: "Proof appears in the Trial Balance table below.",
            proofExplanation: "The Trial Balance table shows DEBIT/CREDIT turnover, ending balances, and reconciliation status."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Network error. Ensure api-gateway, risk-service, and ledger-service are running.";
          if (actionType === "risk_reject") {
            return "Blocked by Risk Preset (422 REJECTED): Transfer amount (" + Number(data.amount).toLocaleString("en-US") + ") exceeds active risk limit (" + Number(data.risk_limit).toLocaleString("en-US") + ").";
          }
          if (actionType === "risk_cap") {
            return "Risk preset limit updated to " + Number(data.risk_limit).toLocaleString("en-US") + ".";
          }
          if (actionType === "transfer") {
            if (status === 201) return "Created (201): Transfer COMMITTED with balanced double-entry journal (1000 DEBIT / account CREDIT). Balance: " + Number(data.balance_after).toLocaleString("en-US") + ".";
            if (status === 200 && data && data.duplicate) return "Idempotent Replay (200 OK): Duplicate detected (duplicate: true). No duplicate journal created.";
            if (status === 422 && data && data.status === "REJECTED") return "Rejected by Risk Policy (422): Amount exceeds safe threshold.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Insufficient Funds (422): Top up balance first.";
          }
          if (actionType === "settle") {
            if (status === 200 && data) return "Clearing Settlement Succeeded: " + Number(data.settled_amount).toLocaleString("en-US") + " moved from 1000 to 1010 SETTLEMENT_BANK.";
            if (status === 422) return "No unsettled clearing balance (1000) to settle right now.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Balance for " + data.account_id + " (" + data.account_name + " / " + data.account_type + "): " + Number(data.balance).toLocaleString("en-US") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-Up succeeded with balanced double-entry journal! Balance for " + data.account_id + ": " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Ledger Audit loaded " + data.count + " journal lines (filter: " + (data.side_filter || "ALL") + ").";
          }
          if (actionType === "version") {
            if (status === 200 && data) return "Loaded release metadata for " + data.version + " (" + data.versioning_spec + ").";
          }
          return "Received response with HTTP status " + status + ".";
        }
      }
    };

    let currentLang = "id";
    let currentStepIndex = 0;
    let currentAuditPage = 1;
    let sortCol = null;
    let sortDir = null;
    let activeRiskLimit = 1000000;
    let highlightTimer = null;
    let cachedVersionPayload = null;
    let cachedTBPayload = null;
    let cachedEntriesPayload = null;
    let lastSummaryRefreshedAt = "";
    let isBusy = false;
    let idempotencyReplayKey = "tx-idem-demo-001";

    function t() {
      return i18n[currentLang];
    }

    function formatWIBDate(isoStr) {
      if (!isoStr) return "-";
      const d = new Date(isoStr);
      if (Number.isNaN(d.getTime())) return isoStr;
      const loc = currentLang === "en" ? "en-US" : "id-ID";
      const datePart = new Intl.DateTimeFormat(loc, {
        timeZone: "Asia/Jakarta",
        weekday: "long",
        day: "numeric",
        month: "long",
        year: "numeric"
      }).format(d);
      const timePart = new Intl.DateTimeFormat(loc, {
        timeZone: "Asia/Jakarta",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false
      }).format(d);
      return datePart + " • " + timePart + " WIB";
    }

    function clearHighlights() {
      if (highlightTimer) {
        clearTimeout(highlightTimer);
        highlightTimer = null;
      }
      document.querySelectorAll(".tour-highlight").forEach(function(el) {
        el.classList.remove("tour-highlight");
      });
    }

    function scrollAndHighlight3s(elementId) {
      clearHighlights();
      const el = document.getElementById(elementId);
      if (!el) return;
      el.classList.add("tour-highlight");
      const y = el.getBoundingClientRect().top + window.scrollY - 78;
      window.scrollTo({ top: Math.max(0, y), behavior: "smooth" });
      highlightTimer = setTimeout(function() {
        el.classList.remove("tour-highlight");
      }, HIGHLIGHT_DURATION_MS);
    }

    function updateActiveRiskCapLabel() {
      const el = document.getElementById("activeRiskCapLabel");
      if (el) {
        el.textContent = t().activeRiskCapText(activeRiskLimit);
      }
    }

    function showValidation(elId, msg) {
      const el = document.getElementById(elId);
      if (!el) return;
      if (!msg) {
        el.textContent = "";
        el.classList.remove("show");
        return;
      }
      el.textContent = msg;
      el.classList.add("show");
    }

    function validateDateInputs() {
      const fromVal = document.getElementById("fromDate").value;
      const toVal = document.getElementById("toDate").value;
      if (fromVal && toVal && fromVal > toVal) {
        showValidation("auditValidation", t().errDateOrder);
        return false;
      }
      showValidation("auditValidation", "");
      return true;
    }

    function validateTransferForm(requireKey) {
      const acc = document.getElementById("accountId").value.trim();
      const key = document.getElementById("idemKey").value.trim();
      const amt = Number(document.getElementById("amount").value);
      if (!acc) {
        showValidation("testerValidation", t().errInvalidAccount);
        return false;
      }
      if (requireKey && !key) {
        showValidation("testerValidation", t().errInvalidKey);
        return false;
      }
      if (!Number.isFinite(amt) || amt <= 0) {
        showValidation("testerValidation", t().errInvalidAmount);
        return false;
      }
      showValidation("testerValidation", "");
      return true;
    }

    function openModal(title, body, note, buttons) {
      const backdrop = document.getElementById("modalBackdrop");
      document.getElementById("modalTitle").textContent = title;
      document.getElementById("modalBody").textContent = body;
      document.getElementById("modalNote").textContent = note || "";

      const actions = document.getElementById("modalActions");
      actions.innerHTML = "";

      buttons.forEach(function(btnCfg) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = btnCfg.secondary ? "action-btn secondary" : "action-btn";
        btn.textContent = btnCfg.label;
        btn.onclick = async function() {
          closeModal();
          if (btnCfg.onClick) {
            await btnCfg.onClick();
          }
        };
        actions.appendChild(btn);
      });

      backdrop.classList.add("open");
    }

    function closeModal() {
      document.getElementById("modalBackdrop").classList.remove("open");
    }

    function setLanguage(lang) {
      currentLang = lang;
      document.documentElement.lang = lang;
      document.getElementById("btnLangID").classList.toggle("active", lang === "id");
      document.getElementById("btnLangEN").classList.toggle("active", lang === "en");
      applyStaticTranslations();
      renderTutorialStep();
      renderReleases();
      if (cachedTBPayload) renderTrialBalance(cachedTBPayload);
      if (cachedEntriesPayload) {
        populateAccountFilterOptions(cachedEntriesPayload);
        renderAuditTable(cachedEntriesPayload);
      }
      generateInteractiveSummary(false);
    }

    function applyStaticTranslations() {
      const tr = t();
      document.title = tr.appTitle + " — v0.7.4";
      document.getElementById("appTitle").textContent = tr.appTitle;
      document.getElementById("appSubtitle").textContent = tr.appSubtitle;
      document.getElementById("versionLabel").textContent = tr.versionLabel;
      document.getElementById("tutorialSectionTitle").textContent = tr.tutorialSectionTitle;
      document.getElementById("tutorialIntro").textContent = tr.tutorialIntro;
      document.getElementById("btnRunStep").textContent = tr.btnRunStep;
      document.getElementById("btnAutoWalkthrough").textContent = tr.btnAutoWalkthrough;
      document.getElementById("btnPrevStep").textContent = tr.btnPrevStep;
      document.getElementById("btnNextStep").textContent = tr.btnNextStep;
      document.getElementById("walkthroughStatus").textContent = tr.walkthroughIdle;

      document.getElementById("testerTitle").textContent = tr.testerTitle;
      document.getElementById("labelIdemKey").textContent = tr.labelIdemKey;
      document.getElementById("labelAccountId").textContent = tr.labelAccountId;
      document.getElementById("labelAmount").textContent = tr.labelAmount;
      document.getElementById("labelTopupAmount").textContent = tr.labelTopupAmount;
      document.getElementById("labelRiskLimitAmount").textContent = tr.labelRiskLimitAmount;
      updateActiveRiskCapLabel();
      document.getElementById("btnSendTransfer").textContent = tr.btnSendTransfer;
      document.getElementById("btnCheckBalance").textContent = tr.btnCheckBalance;
      document.getElementById("btnSettleClearing").textContent = tr.btnSettleClearing;
      document.getElementById("btnTopUp").textContent = tr.btnTopUp;
      document.getElementById("btnSaveRiskCap").textContent = tr.btnSaveRiskCap;

      document.getElementById("labelHttpStatus").textContent = tr.labelHttpStatus;
      document.getElementById("labelReqId").textContent = tr.labelReqId;

      document.getElementById("smartSummaryTitle").textContent = tr.smartSummaryTitle;
      document.getElementById("smartSummaryBadge").textContent = tr.smartSummaryBadge;
      document.getElementById("btnGenerateSummary").textContent = tr.btnGenerateSummary;
      document.getElementById("smartSummaryDesc").textContent = tr.smartSummaryDesc;

      document.getElementById("tbTitle").textContent = tr.tbTitle;
      document.getElementById("tbDesc").textContent = tr.tbDesc;
      document.getElementById("btnRefreshTB").textContent = tr.btnRefreshTB;
      document.getElementById("thTbAcc").textContent = tr.thTbAcc;
      document.getElementById("thTbName").textContent = tr.thTbName;
      document.getElementById("thTbType").textContent = tr.thTbType;
      document.getElementById("thTbNormal").textContent = tr.thTbNormal;
      document.getElementById("thTbDebit").textContent = tr.thTbDebit;
      document.getElementById("thTbCredit").textContent = tr.thTbCredit;
      document.getElementById("thTbDebitBal").textContent = tr.thTbDebitBal;
      document.getElementById("thTbCreditBal").textContent = tr.thTbCreditBal;
      document.getElementById("thTbRecon").textContent = tr.thTbRecon;

      document.getElementById("auditTitle").textContent = tr.auditTitle;
      document.getElementById("auditDesc").textContent = tr.auditDesc;
      document.getElementById("labelOrderFilter").textContent = tr.labelOrderFilter;
      document.getElementById("optOrderNewest").textContent = tr.optOrderNewest;
      document.getElementById("optOrderOldest").textContent = tr.optOrderOldest;
      document.getElementById("labelAccountFilter").textContent = tr.labelAccountFilter;
      document.getElementById("labelSideFilter").textContent = tr.labelSideFilter;
      document.getElementById("optSideAll").textContent = tr.optSideAll;
      document.getElementById("optSideDebit").textContent = tr.optSideDebit;
      document.getElementById("optSideCredit").textContent = tr.optSideCredit;
      document.getElementById("labelFromDate").textContent = tr.labelFromDate;
      document.getElementById("labelToDate").textContent = tr.labelToDate;
      document.getElementById("btnFilterRange").textContent = tr.btnFilterRange;
      document.getElementById("btnAllTime").textContent = tr.btnAllTime;
      document.getElementById("btnResetSort").textContent = tr.btnResetSort;
      document.getElementById("btnPrevPage").textContent = tr.btnPrevPage;
      document.getElementById("btnNextPage").textContent = tr.btnNextPage;

      renderAuditHeaders();

      document.getElementById("releaseHistoryTitle").textContent = tr.releaseHistoryTitle;
      document.getElementById("btnInspectVersion").textContent = tr.btnInspectVersion;
      document.getElementById("semverExplanation").textContent = tr.semverExplanation;

      const summaryEl = document.getElementById("plainResultSummary");
      if (!summaryEl.dataset.hasResult) {
        summaryEl.textContent = tr.plainResultDefault;
      }
    }

    function renderAuditHeaders() {
      const tr = t();
      const map = {
        thNo: { key: "no", label: tr.thNo },
        thType: { key: "entry_type", label: tr.thType },
        thSide: { key: "side", label: tr.thSide },
        thAccount: { key: "account_id", label: tr.thAccount },
        thAccountName: { key: "account_name", label: tr.thAccountName },
        thAmount: { key: "amount", label: tr.thAmount },
        thStatus: { key: "status", label: tr.thStatus },
        thKey: { key: "idempotency_key", label: tr.thKey },
        thTime: { key: "created_at", label: tr.thTime }
      };
      Object.keys(map).forEach(function(id) {
        const th = document.getElementById(id);
        if (!th) return;
        const info = map[id];
        let arrow = "";
        if (sortCol === info.key && sortDir === "asc") arrow = " ▲";
        else if (sortCol === info.key && sortDir === "desc") arrow = " ▼";
        th.innerHTML = info.label + '<span class="sort-ind">' + arrow + '</span>';
      });
    }

    async function regenerateSummaryLive() {
      const btn = document.getElementById("btnGenerateSummary");
      const metaEl = document.getElementById("summaryRefreshMeta");
      btn.disabled = true;
      metaEl.textContent = t().summaryRefreshing;
      try {
        await loadTrialBalance();
        await loadLedgerEntries(true, false);
        lastSummaryRefreshedAt = new Date().toLocaleTimeString(currentLang === "en" ? "en-US" : "id-ID", { hour12: false }) + " WIB";
        generateInteractiveSummary(true);
        scrollAndHighlight3s("sectionSmartSummary");
      } finally {
        btn.disabled = false;
      }
    }

    function generateInteractiveSummary(highlightRefresh) {
      const container = document.getElementById("smartSummaryCards");
      const metaEl = document.getElementById("summaryRefreshMeta");
      const locale = currentLang === "en" ? "en-US" : "id-ID";
      const tb = cachedTBPayload || {
        balanced: true, all_reconciled: true, all_normal_sides: true,
        variance: 0, total_debit: 0, total_credit: 0, accounts: []
      };
      const ent = cachedEntriesPayload || { count: 0, cash_inflow: 0, cash_outflow: 0, net_cashflow: 0, side_filter: "ALL" };

      if (lastSummaryRefreshedAt) {
        metaEl.textContent = t().summaryRefreshedAt(lastSummaryRefreshedAt);
      }

      const isBalanced = Boolean(tb.balanced);
      const isReconciled = tb.all_reconciled !== undefined ? Boolean(tb.all_reconciled) : true;
      const totalDebit = Number(tb.total_debit || 0);
      const totalCredit = Number(tb.total_credit || 0);
      const variance = Number(tb.variance || 0);
      const inflow = Number(ent.cash_inflow || 0);
      const outflow = Number(ent.cash_outflow || 0);
      const netCF = Number(ent.net_cashflow !== undefined ? ent.net_cashflow : (inflow - outflow));

      const walletAcc = (tb.accounts || []).find(function(a) { return a.account_id === "acc-101"; });
      const clrAcc = (tb.accounts || []).find(function(a) { return a.account_id === "1000"; });
      const walletBal = walletAcc ? Number(walletAcc.balance || 0) : 0;
      const clrBal = clrAcc ? Number(clrAcc.balance || 0) : 0;
      const boxCls = highlightRefresh ? "summary-box refreshed" : "summary-box";

      if (currentLang === "en") {
        let impactText = outflow > inflow
          ? "Outflows (" + outflow.toLocaleString(locale) + ") exceed top-up inflows (" + inflow.toLocaleString(locale) + "), drawing down wallet reserves."
          : "Top-up inflows (" + inflow.toLocaleString(locale) + ") cover or exceed transfer outflows (" + outflow.toLocaleString(locale) + "), keeping liquidity healthy.";
        let clearingNote = clrBal > 0
          ? "Unsettled clearing (1000) is " + clrBal.toLocaleString(locale) + "; settle to 1010 (SETTLEMENT_BANK) to clear transit funds."
          : "Clearing account (1000) is fully settled (0).";
        let opinionText = !isReconciled
          ? "Opinion: Stored-vs-ledger reconciliation has a discrepancy on at least one account; reset DB tables or start fresh so opening balances match journal lines."
          : (walletBal < 300000
              ? "Opinion: Wallet reserve (" + walletBal.toLocaleString(locale) + ") is low; top up before large transfers."
              : "Opinion: Double-entry balance, normal positions, and stored-vs-journal reconciliation are all intact.");

        container.innerHTML =
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxBalanceTitle + '</div>' +
            '<p>Ledger & TB: <strong>' + (isBalanced ? "BALANCED" : "UNBALANCED") + '</strong> (Variance: <strong>' + variance.toLocaleString(locale) + '</strong>)</p>' +
            '<p>Reconciliation: <strong>' + (isReconciled ? "RECONCILED (100%)" : "DISCREPANCY DETECTED") + '</strong></p>' +
            '<p>Total DEBIT: <strong>' + totalDebit.toLocaleString(locale) + '</strong> | Total CREDIT: <strong>' + totalCredit.toLocaleString(locale) + '</strong></p>' +
          '</div>' +
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxCashflowTitle + '</div>' +
            '<p>Inflow (Top-Up): <strong class="dir-credit">+' + inflow.toLocaleString(locale) + '</strong></p>' +
            '<p>Outflow (Transfer): <strong class="dir-debit">-' + outflow.toLocaleString(locale) + '</strong></p>' +
            '<p>Net Cashflow: <strong>' + (netCF >= 0 ? "+" : "") + netCF.toLocaleString(locale) + '</strong> | Clearing (1000): <strong>' + clrBal.toLocaleString(locale) + '</strong></p>' +
          '</div>' +
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxImpactTitle + '</div>' +
            '<p>' + impactText + ' ' + clearingNote + '</p>' +
            '<p>' + opinionText + '</p>' +
          '</div>';
      } else {
        let impactText = outflow > inflow
          ? "Arus keluar transfer (" + outflow.toLocaleString(locale) + ") melebihi top-up masuk (" + inflow.toLocaleString(locale) + "), sehingga menggerus cadangan saldo."
          : "Arus masuk top-up (" + inflow.toLocaleString(locale) + ") mengimbangi atau melampaui transfer keluar (" + outflow.toLocaleString(locale) + "), menjaga likuiditas tetap aman.";
        let clearingNote = clrBal > 0
          ? "Sisa pos kliring (1000) sebesar " + clrBal.toLocaleString(locale) + "; lakukan Settle Clearing (1000 → 1010) agar dana transit terselesaikan."
          : "Pos kliring (1000) sudah terselesaikan penuh (0).";
        let opinionText = !isReconciled
          ? "Opini: Ada SELISIH rekonsiliasi antara saldo tersimpan dan mutasi jurnal pada minimal satu akun; kosongkan/reset tabel DB agar saldo awal dan jurnal sinkron."
          : (walletBal < 300000
              ? "Opini: Sisa saldo akun (" + walletBal.toLocaleString(locale) + ") menipis; lakukan top-up sebelum transfer rutin agar tidak terkena INSUFFICIENT_FUNDS."
              : "Opini: Keseimbangan jurnal ganda, posisi saldo normal, dan rekonsiliasi saldo tersimpan vs jurnal berada dalam kondisi sehat.");

        container.innerHTML =
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxBalanceTitle + '</div>' +
            '<p>Neraca & Jurnal: <strong>' + (isBalanced ? "BALANCE (Seimbang)" : "TIDAK BALANCE") + '</strong> (Selisih: <strong>' + variance.toLocaleString(locale) + '</strong>)</p>' +
            '<p>Rekonsiliasi: <strong>' + (isReconciled ? "TEREKONSILIASI (100%)" : "ADA SELISIH") + '</strong></p>' +
            '<p>Total DEBIT: <strong>' + totalDebit.toLocaleString(locale) + '</strong> | Total CREDIT: <strong>' + totalCredit.toLocaleString(locale) + '</strong></p>' +
          '</div>' +
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxCashflowTitle + '</div>' +
            '<p>Kas Masuk (Top-Up): <strong class="dir-credit">+' + inflow.toLocaleString(locale) + '</strong></p>' +
            '<p>Kas Keluar (Transfer): <strong class="dir-debit">-' + outflow.toLocaleString(locale) + '</strong></p>' +
            '<p>Net Cashflow: <strong>' + (netCF >= 0 ? "+" : "") + netCF.toLocaleString(locale) + '</strong> | Kliring (1000): <strong>' + clrBal.toLocaleString(locale) + '</strong></p>' +
          '</div>' +
          '<div class="' + boxCls + '">' +
            '<div class="summary-box-title">' + t().sumBoxImpactTitle + '</div>' +
            '<p>' + impactText + ' ' + clearingNote + '</p>' +
            '<p>' + opinionText + '</p>' +
          '</div>';
      }

      if (highlightRefresh) {
        setTimeout(function() {
          container.querySelectorAll(".summary-box.refreshed").forEach(function(el) {
            el.classList.remove("refreshed");
          });
        }, HIGHLIGHT_DURATION_MS);
      }
    }

    function renderTutorialStep() {
      const steps = t().steps;
      const step = steps[currentStepIndex];
      document.getElementById("tutorialBadge").textContent =
        (currentLang === "id" ? "Langkah " : "Step ") + (currentStepIndex + 1) + (currentLang === "id" ? " dari " : " of ") + steps.length;
      document.getElementById("stepCounter").textContent =
        (currentLang === "id" ? "LANGKAH " : "STEP ") + (currentStepIndex + 1) + " / " + steps.length;
      document.getElementById("stepTitle").textContent = step.title;
      document.getElementById("stepDesc").textContent = step.desc;
      document.getElementById("stepWhy").textContent = step.why;
    }

    async function executeStepAction(idx, shouldScroll) {
      if (idx === 0) {
        document.getElementById("accountId").value = "acc-101";
        await checkBalance(shouldScroll);
      } else if (idx === 1) {
        const freshKey = "tx-step2-" + Date.now() + "-" + Math.floor(Math.random() * 1000);
        document.getElementById("idemKey").value = freshKey;
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer(shouldScroll);
      } else if (idx === 2) {
        document.getElementById("idemKey").value = idempotencyReplayKey;
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer(shouldScroll);
      } else if (idx === 3) {
        activeRiskLimit = 500000;
        document.getElementById("riskLimitAmount").value = 500000;
        updateActiveRiskCapLabel();
        document.getElementById("idemKey").value = "tx-risk-" + Date.now();
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 750000;
        await sendTransfer(shouldScroll);
      } else if (idx === 4) {
        await refreshAccountingViews(shouldScroll);
      }
    }

    async function runCurrentTutorialStep() {
      if (isBusy) return;
      isBusy = true;
      try {
        await executeStepAction(currentStepIndex, true);
      } finally {
        isBusy = false;
      }
    }

    function runAutoWalkthrough() {
      if (isBusy) return;
      const steps = t().steps;

      const stepRunner = async function(idx) {
        if (idx >= steps.length) {
          isBusy = false;
          document.getElementById("walkthroughStatus").textContent = t().walkthroughDone;
          return;
        }
        currentStepIndex = idx;
        renderTutorialStep();
        const st = steps[idx];
        document.getElementById("walkthroughStatus").textContent =
          t().walkthroughRunning(idx + 1, steps.length, st.title);

        isBusy = true;
        try {
          await executeStepAction(idx, false);
        } finally {
          isBusy = false;
        }

        const resultText = document.getElementById("plainResultSummary").textContent || "";
        const isLast = idx >= steps.length - 1;

        openModal(
          st.title,
          st.desc + " — " + resultText,
          st.why,
          [
            {
              label: t().modalSeeProof,
              secondary: false,
              onClick: async function() {
                scrollAndHighlight3s(st.scrollTargetId);
                openModal(
                  st.title + " — " + (currentLang === "id" ? "Penjelasan Bukti" : "Proof Explanation"),
                  st.proofExplanation,
                  resultText,
                  [
                    {
                      label: isLast ? t().modalFinishTutorial : t().modalNextStep,
                      secondary: false,
                      onClick: async function() {
                        if (!isLast) {
                          await stepRunner(idx + 1);
                        } else {
                          document.getElementById("walkthroughStatus").textContent = t().walkthroughDone;
                        }
                      }
                    }
                  ]
                );
              }
            },
            {
              label: t().modalNo,
              secondary: true,
              onClick: async function() {
                clearHighlights();
              }
            }
          ]
        );
      };

      stepRunner(0);
    }

    function nextTutorialStep() {
      currentStepIndex = (currentStepIndex + 1) % t().steps.length;
      renderTutorialStep();
    }

    function prevTutorialStep() {
      currentStepIndex = (currentStepIndex - 1 + t().steps.length) % t().steps.length;
      renderTutorialStep();
    }

    function requestSettleConfirm() {
      openModal(
        t().confirmSettleTitle,
        t().confirmSettleBody,
        t().confirmSettleNote,
        [
          {
            label: t().modalYes,
            secondary: false,
            onClick: async function() {
              await settleClearing(true);
            }
          },
          {
            label: t().modalNo,
            secondary: true,
            onClick: null
          }
        ]
      );
    }

    function requestTopUpConfirm() {
      const acc = document.getElementById("accountId").value.trim();
      const amt = Number(document.getElementById("topupAmount").value);
      if (!acc) {
        showValidation("testerValidation", t().errInvalidAccount);
        return;
      }
      if (!Number.isFinite(amt) || amt <= 0) {
        showValidation("testerValidation", t().errInvalidAmount);
        return;
      }
      showValidation("testerValidation", "");
      openModal(
        t().confirmTopupTitle,
        t().confirmTopupBody(acc, amt),
        t().confirmTopupNote,
        [
          {
            label: t().modalYes,
            secondary: false,
            onClick: async function() {
              await topUpBalance(acc, amt, true);
            }
          },
          {
            label: t().modalNo,
            secondary: true,
            onClick: null
          }
        ]
      );
    }

    function requestSaveRiskCapConfirm() {
      const cap = Number(document.getElementById("riskLimitAmount").value);
      if (!Number.isFinite(cap) || cap <= 0) {
        showValidation("testerValidation", t().errInvalidAmount);
        return;
      }
      showValidation("testerValidation", "");
      openModal(
        t().confirmRiskCapTitle,
        t().confirmRiskCapBody(cap),
        t().confirmRiskCapNote(cap),
        [
          {
            label: t().modalYes,
            secondary: false,
            onClick: async function() {
              activeRiskLimit = cap;
              updateActiveRiskCapLabel();
              const payload = JSON.stringify({
                status: "RISK_LIMIT_UPDATED",
                risk_limit: activeRiskLimit
              });
              renderResponse(200, "OK", "risk-limit-config", payload, "risk_cap");
              scrollAndHighlight3s("sectionResponse");
            }
          },
          {
            label: t().modalNo,
            secondary: true,
            onClick: null
          }
        ]
      );
    }

    function renderResponse(status, statusText, reqId, rawText, actionType) {
      const statusEl = document.getElementById("httpStatus");
      const reqIdEl = document.getElementById("reqId");
      const boxEl = document.getElementById("responseBox");
      const summaryEl = document.getElementById("plainResultSummary");

      statusEl.className = "";
      reqIdEl.textContent = reqId || "-";
      statusEl.textContent = status + " " + statusText;

      if (status >= 200 && status < 300) {
        statusEl.className = "status-ok";
      } else if (status === 422 || status === 404 || status === 400) {
        statusEl.className = "status-warn";
      } else {
        statusEl.className = "status-err";
      }

      let parsed = null;
      try {
        parsed = JSON.parse(rawText);
        boxEl.textContent = JSON.stringify(parsed, null, 2);
      } catch {
        boxEl.textContent = rawText;
      }

      summaryEl.dataset.hasResult = "1";
      summaryEl.textContent = t().summarize(status, parsed, actionType);
    }

    async function refreshAccountingViews(shouldScrollTB) {
      await loadTrialBalance();
      await loadLedgerEntries(true, false);
      lastSummaryRefreshedAt = new Date().toLocaleTimeString(currentLang === "en" ? "en-US" : "id-ID", { hour12: false }) + " WIB";
      generateInteractiveSummary(false);
      if (shouldScrollTB) {
        scrollAndHighlight3s("sectionTrialBalance");
      }
    }

    async function checkBalance(shouldScroll) {
      const accRaw = document.getElementById("accountId").value.trim();
      if (!accRaw) {
        showValidation("testerValidation", t().errInvalidAccount);
        return;
      }
      showValidation("testerValidation", "");
      const accId = encodeURIComponent(accRaw);
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/accounts/" + accId);
        const text = await res.text();
        renderResponse(res.status, res.statusText, "account-balance", text, "balance");
        await refreshAccountingViews(false);
        if (shouldScroll) {
          scrollAndHighlight3s("sectionResponse");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "balance");
      }
    }

    async function settleClearing(shouldScrollTB) {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/clearing/settle", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ amount: 0 })
        });
        const text = await res.text();
        renderResponse(res.status, res.statusText, "clearing-settle", text, "settle");
        await refreshAccountingViews(false);
        if (shouldScrollTB) {
          scrollAndHighlight3s("sectionTrialBalance");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "settle");
      }
    }

    async function topUpBalance(accId, amt, shouldScroll) {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/accounts/topup", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ account_id: accId, amount: amt })
        });
        const text = await res.text();
        renderResponse(res.status, res.statusText, "account-topup", text, "topup");
        await refreshAccountingViews(false);
        if (shouldScroll) {
          scrollAndHighlight3s("sectionResponse");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "topup");
      }
    }

    async function sendTransfer(shouldScroll) {
      if (!validateTransferForm(true)) return;
      const key = document.getElementById("idemKey").value.trim();
      const acc = document.getElementById("accountId").value.trim();
      const amt = Number(document.getElementById("amount").value);

      if (amt > activeRiskLimit) {
        const rejectedPayload = JSON.stringify({
          status: "REJECTED",
          reason: "amount exceeds custom risk preset limit",
          account_id: acc,
          idempotency_key: key,
          amount: amt,
          risk_limit: activeRiskLimit
        });
        renderResponse(422, "Unprocessable Entity", "risk-preset-guard", rejectedPayload, "risk_reject");
        if (shouldScroll) {
          scrollAndHighlight3s("sectionResponse");
        }
        return;
      }

      const payload = {
        idempotency_key: key,
        account_id: acc,
        amount: amt
      };
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/transfers", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const reqId = res.headers.get("X-Request-Id") || "-";
        const text = await res.text();
        renderResponse(res.status, res.statusText, reqId, text, "transfer");
        if (res.status === 201) {
          await refreshAccountingViews(false);
        }
        if (shouldScroll) {
          scrollAndHighlight3s("sectionResponse");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "transfer");
      }
    }

    function renderTrialBalance(data) {
      const badge = document.getElementById("tbBadge");
      const totals = document.getElementById("tbTotals");
      const tbody = document.getElementById("tbTableBody");
      tbody.innerHTML = "";

      const locale = currentLang === "en" ? "en-US" : "id-ID";
      const isBal = Boolean(data.balanced);
      const isRecon = data.all_reconciled !== undefined ? Boolean(data.all_reconciled) : true;

      badge.textContent = isBal
        ? (currentLang === "en"
            ? "BALANCED (" + (isRecon ? "RECONCILED" : "CHECK RECON") + ")"
            : "BALANCE (" + (isRecon ? "TEREKONSILIASI" : "CEK REKONSILIASI") + ")")
        : (currentLang === "en" ? "UNBALANCED" : "TIDAK BALANCE");
      badge.className = (isBal && isRecon) ? "badge ok" : "badge warn";

      totals.innerHTML =
        '<div class="audit-pill">' + (currentLang === "en" ? "Turnover DEBIT: " : "Mutasi DEBIT: ") + '<strong class="dir-debit">' + Number(data.total_debit || 0).toLocaleString(locale) + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Turnover CREDIT: " : "Mutasi CREDIT: ") + '<strong class="dir-credit">' + Number(data.total_credit || 0).toLocaleString(locale) + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "TB Debit Bal: " : "Saldo Debit TB: ") + '<strong>' + Number(data.sum_debit_bal || 0).toLocaleString(locale) + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "TB Credit Bal: " : "Saldo Kredit TB: ") + '<strong>' + Number(data.sum_credit_bal || 0).toLocaleString(locale) + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Variance: " : "Selisih: ") + '<strong>' + Number(data.variance || 0).toLocaleString(locale) + '</strong></div>';

      (data.accounts || []).forEach(function(acc) {
        const tr = document.createElement("tr");
        const reconLabel = acc.reconciled
          ? (currentLang === "en" ? "OK" : "COCOK")
          : (currentLang === "en" ? "DIFF" : "SELISIH");
        [
          acc.account_id,
          acc.account_name,
          acc.account_type || "ASSET",
          acc.normal_side,
          Number(acc.total_debit || 0).toLocaleString(locale),
          Number(acc.total_credit || 0).toLocaleString(locale),
          Number(acc.debit_balance || 0).toLocaleString(locale),
          Number(acc.credit_balance || 0).toLocaleString(locale),
          reconLabel
        ].forEach(function(val, idx) {
          const td = document.createElement("td");
          td.textContent = val;
          if (idx === 8) {
            td.className = acc.reconciled ? "status-ok" : "status-err";
          }
          tr.appendChild(td);
        });
        tbody.appendChild(tr);
      });
    }

    async function loadTrialBalance() {
      try {
        const res = await fetch("/v1/trial-balance");
        const text = await res.text();
        const parsed = JSON.parse(text);
        if (res.status === 200) {
          cachedTBPayload = parsed;
          renderTrialBalance(parsed);
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "trial_balance");
      }
    }

    function populateAccountFilterOptions(data) {
      const select = document.getElementById("accountFilter");
      const prevVal = select.value || "ALL";
      const rawRows = Array.isArray(data.legs) && data.legs.length > 0 ? data.legs : (data.entries || []);
      const namesSet = new Set();
      rawRows.forEach(function(r) {
        const n = r.account_name || r.account_id;
        if (n) namesSet.add(n);
      });

      select.innerHTML = "";
      const optAll = document.createElement("option");
      optAll.value = "ALL";
      optAll.textContent = t().optAccAll;
      select.appendChild(optAll);

      Array.from(namesSet).sort().forEach(function(name) {
        const opt = document.createElement("option");
        opt.value = name;
        opt.textContent = name;
        select.appendChild(opt);
      });

      if (Array.from(select.options).some(function(o) { return o.value === prevVal; })) {
        select.value = prevVal;
      } else {
        select.value = "ALL";
      }
    }

    function onAuditFilterChange() {
      currentAuditPage = 1;
      if (cachedEntriesPayload) renderAuditTable(cachedEntriesPayload);
    }

    function onSideFilterChange() {
      currentAuditPage = 1;
      const hasRange = Boolean(document.getElementById("fromDate").value || document.getElementById("toDate").value);
      loadLedgerEntries(!hasRange, false);
    }

    function toggleColumnSort(colKey) {
      if (sortCol !== colKey) {
        sortCol = colKey;
        sortDir = "asc";
      } else if (sortDir === "asc") {
        sortDir = "desc";
      } else {
        sortCol = null;
        sortDir = null;
      }
      currentAuditPage = 1;
      renderAuditHeaders();
      if (cachedEntriesPayload) renderAuditTable(cachedEntriesPayload);
    }

    function resetAuditSort() {
      sortCol = null;
      sortDir = null;
      currentAuditPage = 1;
      renderAuditHeaders();
      if (cachedEntriesPayload) renderAuditTable(cachedEntriesPayload);
    }

    function getFilteredAndSortedRows(data) {
      const rawRows = Array.isArray(data.legs) && data.legs.length > 0 ? data.legs : (data.entries || []);
      const accFilter = document.getElementById("accountFilter").value || "ALL";
      const orderMode = document.getElementById("orderFilter").value || "NEWEST";

      const baseRows = rawRows.map(function(row, idx) {
        const side = row.side || row.direction || "";
        const accName = row.account_name || row.account_id || "";
        return {
          _defaultIdx: idx,
          entry_type: row.entry_type || "",
          side: side,
          account_id: row.account_id || "",
          account_name: accName,
          amount: Number(row.amount || 0),
          status: row.status || "",
          idempotency_key: row.idempotency_key || "",
          created_at: row.created_at || ""
        };
      });

      const filtered = baseRows.filter(function(r) {
        if (accFilter !== "ALL" && r.account_name !== accFilter) return false;
        return true;
      });

      if (orderMode === "OLDEST") {
        filtered.reverse();
      }

      filtered.forEach(function(r, i) {
        r.no = i + 1;
      });

      if (sortCol && sortDir) {
        const mult = sortDir === "asc" ? 1 : -1;
        filtered.sort(function(a, b) {
          if (sortCol === "no" || sortCol === "amount") {
            return (Number(a[sortCol] || 0) - Number(b[sortCol] || 0)) * mult;
          }
          if (sortCol === "created_at") {
            const ta = new Date(a.created_at || 0).getTime();
            const tb = new Date(b.created_at || 0).getTime();
            return (ta - tb) * mult;
          }
          return String(a[sortCol] || "").localeCompare(String(b[sortCol] || "")) * mult;
        });
      }

      return filtered;
    }

    function renderAuditTable(data) {
      const totalsEl = document.getElementById("auditTotals");
      const tbody = document.getElementById("ledgerTableBody");
      const pageInfoEl = document.getElementById("auditPageInfo");
      const btnPrev = document.getElementById("btnPrevPage");
      const btnNext = document.getElementById("btnNextPage");
      tbody.innerHTML = "";

      const locale = currentLang === "en" ? "en-US" : "id-ID";
      const creditFmt = Number(data.total_credit || 0).toLocaleString(locale);
      const debitFmt = Number(data.total_debit || 0).toLocaleString(locale);
      const varFmt = Number(data.variance || 0).toLocaleString(locale);

      const filteredRows = getFilteredAndSortedRows(data);
      const totalRows = filteredRows.length;

      totalsEl.innerHTML =
        '<div class="audit-pill">Total DEBIT: <strong class="dir-debit">' + debitFmt + '</strong></div>' +
        '<div class="audit-pill">Total CREDIT: <strong class="dir-credit">' + creditFmt + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Variance: " : "Selisih: ") + '<strong>' + varFmt + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Filtered Rows: " : "Baris Tampil: ") + '<strong>' + totalRows + '</strong></div>';

      const totalPages = Math.max(1, Math.ceil(totalRows / PAGE_SIZE));
      if (currentAuditPage > totalPages) currentAuditPage = totalPages;
      if (currentAuditPage < 1) currentAuditPage = 1;

      const startIdx = (currentAuditPage - 1) * PAGE_SIZE;
      const pageRows = filteredRows.slice(startIdx, startIdx + PAGE_SIZE);

      pageInfoEl.textContent = t().auditPageText(currentAuditPage, totalPages, totalRows);
      btnPrev.disabled = currentAuditPage <= 1;
      btnNext.disabled = currentAuditPage >= totalPages;

      pageRows.forEach(function(row) {
        const tr = document.createElement("tr");
        const cells = [
          String(row.no),
          row.entry_type,
          row.side,
          row.account_id,
          row.account_name,
          Number(row.amount).toLocaleString(locale),
          row.status,
          row.idempotency_key,
          formatWIBDate(row.created_at)
        ];
        cells.forEach(function(val, idx) {
          const td = document.createElement("td");
          td.textContent = val;
          if (idx === 2) {
            td.className = row.side === "CREDIT" ? "dir-credit" : "dir-debit";
          }
          tr.appendChild(td);
        });
        tbody.appendChild(tr);
      });
    }

    function prevAuditPage() {
      if (currentAuditPage > 1) {
        currentAuditPage--;
        if (cachedEntriesPayload) renderAuditTable(cachedEntriesPayload);
      }
    }

    function nextAuditPage() {
      const totalRows = cachedEntriesPayload ? getFilteredAndSortedRows(cachedEntriesPayload).length : 0;
      const totalPages = Math.max(1, Math.ceil(totalRows / PAGE_SIZE));
      if (currentAuditPage < totalPages) {
        currentAuditPage++;
        if (cachedEntriesPayload) renderAuditTable(cachedEntriesPayload);
      }
    }

    async function loadLedgerEntries(allTime, shouldScroll) {
      if (!allTime && !validateDateInputs()) {
        return;
      }
      currentAuditPage = 1;
      const fromVal = document.getElementById("fromDate").value;
      const toVal = document.getElementById("toDate").value;
      const sideVal = document.getElementById("sideFilter").value || "ALL";
      const params = new URLSearchParams();
      params.set("side", sideVal);

      if (allTime) {
        params.set("all_time", "true");
      } else {
        if (fromVal) params.set("from_date", fromVal);
        if (toVal) params.set("to_date", toVal);
      }

      document.getElementById("httpStatus").textContent = "...";
      try {
        const query = params.toString() ? ("?" + params.toString()) : "";
        const res = await fetch("/v1/entries" + query);
        const text = await res.text();
        const parsed = JSON.parse(text);
        if (res.status === 200) {
          cachedEntriesPayload = parsed;
          populateAccountFilterOptions(parsed);
          renderAuditTable(parsed);
        }
        renderResponse(res.status, res.statusText, "ledger-audit", text, "entries");
        if (shouldScroll) {
          scrollAndHighlight3s("sectionAudit");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "entries");
      }
    }

    function renderReleases() {
      const container = document.getElementById("releaseList");
      container.innerHTML = "";
      if (!cachedVersionPayload || !Array.isArray(cachedVersionPayload.releases)) return;

      document.getElementById("headerVersion").textContent = "v" + cachedVersionPayload.version;

      cachedVersionPayload.releases.forEach(function(rel) {
        const loc = currentLang === "en" ? rel.en : rel.id;
        const typeText = currentLang === "en" ? rel.type_en : rel.type_id;

        const box = document.createElement("div");
        box.className = "release-item";

        const top = document.createElement("div");
        top.className = "release-top";

        const ver = document.createElement("span");
        ver.className = "release-ver";
        ver.textContent = rel.version;

        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = typeText;

        top.appendChild(ver);
        top.appendChild(badge);

        const sum = document.createElement("div");
        sum.style.fontWeight = "600";
        sum.style.fontSize = "0.92rem";
        sum.textContent = loc.summary;

        const ul = document.createElement("ul");
        ul.className = "change-list";
        (loc.changes || []).forEach(function(c) {
          const li = document.createElement("li");
          li.textContent = c;
          ul.appendChild(li);
        });

        box.appendChild(top);
        box.appendChild(sum);
        box.appendChild(ul);
        container.appendChild(box);
      });
    }

    async function loadVersionInfo(shouldScroll) {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/version");
        const text = await res.text();
        cachedVersionPayload = JSON.parse(text);
        renderReleases();
        renderResponse(res.status, res.statusText, "version-meta", text, "version");
        if (shouldScroll) {
          scrollAndHighlight3s("sectionResponse");
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "version");
      }
    }

    applyStaticTranslations();
    renderTutorialStep();
    loadVersionInfo(false);
    refreshAccountingViews(false);
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	riskURL := envOrDefault("RISK_SERVICE_URL", "http://localhost:8081")
	ledgerURL := envOrDefault("LEDGER_SERVICE_URL", "http://localhost:8082")

	httpClient := &http.Client{
		Timeout: 2 * time.Second,
	}

	mux := http.NewServeMux()
	releases := buildReleaseHistory()

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(demoUIHTML))
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "api-gateway",
			"version": serviceVersion,
		})
	})

	mux.HandleFunc("GET /v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, VersionInfoResponse{
			Service:        "pulseledger",
			Version:        serviceVersion,
			VersioningSpec: versioningSpec,
			LatestRelease:  releases[0],
			Releases:       releases,
		})
	})

	mux.HandleFunc("GET /v1/trial-balance", func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ledgerURL+"/v1/trial-balance", nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.Error("trial balance lookup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /v1/reconciliation", func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ledgerURL+"/v1/reconciliation", nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.Error("reconciliation lookup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("POST /v1/clearing/settle", func(w http.ResponseWriter, r *http.Request) {
		var req SettleClearingRequest
		if r.Body != nil && r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
				return
			}
		}
		body, err := json.Marshal(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed encoding payload"})
			return
		}
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, ledgerURL+"/v1/clearing/settle", bytes.NewReader(body))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := httpClient.Do(httpReq)
		if err != nil {
			logger.Error("clearing settlement failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /v1/accounts/{account_id}", func(w http.ResponseWriter, r *http.Request) {
		accountID := r.PathValue("account_id")
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ledgerURL+"/v1/accounts/"+accountID, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.Error("ledger account lookup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("POST /v1/accounts/topup", func(w http.ResponseWriter, r *http.Request) {
		var req TopUpRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}
		body, err := json.Marshal(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed encoding payload"})
			return
		}
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, ledgerURL+"/v1/accounts/topup", bytes.NewReader(body))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := httpClient.Do(httpReq)
		if err != nil {
			logger.Error("ledger topup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /v1/entries", func(w http.ResponseWriter, r *http.Request) {
		targetURL := ledgerURL + "/v1/entries"
		if rawQuery := r.URL.RawQuery; rawQuery != "" {
			targetURL += "?" + rawQuery
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed creating upstream request"})
			return
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			logger.Error("ledger entries lookup failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ledger service unavailable"})
			return
		}
		defer resp.Body.Close()

		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(buf.Bytes())
	})

	mux.HandleFunc("POST /v1/transfers", func(w http.ResponseWriter, r *http.Request) {
		reqID := fmt.Sprintf("req-%d", time.Now().UnixNano())
		w.Header().Set("X-Request-ID", reqID)

		var req TransferRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error":      "invalid json payload",
				"request_id": reqID,
			})
			return
		}

		riskEval, err := evaluateRisk(r.Context(), httpClient, riskURL, reqID, req)
		if err != nil {
			logger.Error("risk-service call failed", "request_id", reqID, "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":      "risk service unavailable",
				"request_id": reqID,
			})
			return
		}
		if !riskEval.Approved {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status":     "REJECTED",
				"reason":     riskEval.Reason,
				"request_id": reqID,
			})
			return
		}

		ledgerResp, statusCode, err := createLedgerEntry(r.Context(), httpClient, ledgerURL, reqID, req)
		if err != nil {
			logger.Error("ledger-service call failed", "request_id", reqID, "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error":      "ledger service unavailable",
				"request_id": reqID,
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write(ledgerResp)
	})

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting api-gateway", "addr", srv.Addr, "version", serviceVersion)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api-gateway failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down api-gateway gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("api-gateway forced shutdown", "error", err)
	}
}

func evaluateRisk(ctx context.Context, client *http.Client, baseURL, reqID string, req TransferRequest) (RiskEvalResponse, error) {
	var out RiskEvalResponse
	body, err := json.Marshal(map[string]any{
		"account_id": req.AccountID,
		"amount":     req.Amount,
	})
	if err != nil {
		return out, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/evaluate", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Request-ID", reqID)

	resp, err := client.Do(httpReq)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

func createLedgerEntry(ctx context.Context, client *http.Client, baseURL, reqID string, req TransferRequest) ([]byte, int, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, 0, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/entries", bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Request-ID", reqID)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	buf := new(bytes.Buffer)
	_, err = buf.ReadFrom(resp.Body)
	return buf.Bytes(), resp.StatusCode, err
}

func envOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
