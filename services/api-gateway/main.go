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
	serviceVersion = "0.4.0"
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

type RiskEvalResponse struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason"`
}

func buildReleaseHistory() []ReleaseEntry {
	return []ReleaseEntry{
		{
			Version: "v0.4.0",
			TypeID:  "MINOR — Audit Debit/Kredit, Popup Konfirmasi & Fokus Tutorial",
			TypeEN:  "MINOR — Debit/Credit Audit, Confirm Modals & Focused Walkthrough",
			ID: LocalizedRelease{
				Summary: "Pencatatan top-up sebagai CREDIT & transfer sebagai DEBIT, filter rentang tanggal/seluruh waktu, popup konfirmasi, nominal kustom, fixed header, dan perbaikan double-click langkah 2.",
				Changes: []string{
					"Top-up (CREDIT) dan transfer (DEBIT) tercatat di riwayat ledger lengkap dengan ringkasan saldo masuk/keluar.",
					"Menambahkan filter rentang tanggal (dari – sampai) serta mode seluruh waktu (dari awal sampai saat ini).",
					"Menambahkan popup konfirmasi yakin/tidak untuk top-up (dengan nominal bebas) dan preset risiko tinggi (dengan nominal kustom).",
					"Menjadikan bar bahasa (ID/EN) dan versi berposisi fixed agar tidak bergeser saat ganti bahasa.",
					"Memperbaiki langkah 2 tutorial agar tahan double-click dan konsisten menghasilkan COMMITTED.",
					"Menambahkan mode sekali jalan otomatis yang melakukan auto-scroll dan memunculkan dialog fokus untuk orang awam.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Top-up CREDIT & transfer DEBIT ledger audit, date-range or all-time filters, confirmation modals, custom amounts, fixed top bar, and step-2 double-click guard.",
				Changes: []string{
					"Recorded top-up (CREDIT) and transfer (DEBIT) entries in ledger history with inflow/outflow totals.",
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
      max-width: 1020px;
      height: 100%;
      margin: 0 auto;
      padding: 0 20px;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 12px;
    }
    .brand-mini {
      font-weight: 700;
      font-size: 0.95rem;
      white-space: nowrap;
    }
    .fixed-right {
      display: flex;
      align-items: center;
      gap: 10px;
      flex-shrink: 0;
    }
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
    .lang-btn.active {
      background: var(--accent);
      color: #fff;
    }
    .container {
      max-width: 1020px;
      margin: 18px auto 56px;
      padding: 0 20px;
    }
    h1 { margin: 0; font-size: 1.5rem; letter-spacing: -0.01em; }
    .subtitle { color: var(--muted); font-size: 0.92rem; margin-top: 4px; }
    .card {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 20px;
      margin-bottom: 18px;
      scroll-margin-top: 72px;
    }
    .card-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 10px;
      margin-bottom: 10px;
    }
    .card-title { margin: 0; font-size: 1.08rem; }
    .badge {
      display: inline-block;
      font-size: 0.76rem;
      padding: 3px 9px;
      border-radius: 999px;
      background: rgba(59, 130, 246, 0.16);
      color: #93c5fd;
    }
    .tutorial-box {
      background: var(--panel-soft);
      border: 1px solid #35495e;
      border-radius: 10px;
      padding: 16px;
      margin-top: 12px;
    }
    .step-indicator {
      font-size: 0.8rem;
      color: #93c5fd;
      font-weight: 700;
      margin-bottom: 4px;
    }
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
      grid-template-columns: repeat(auto-fit, minmax(175px, 1fr));
      gap: 12px;
      margin-bottom: 14px;
    }
    .sub-panel {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 14px;
      margin-top: 14px;
    }
    label {
      display: block;
      font-size: 0.82rem;
      color: var(--muted);
      margin-bottom: 6px;
    }
    input {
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
      gap: 10px;
    }
    button.action-btn {
      border: none;
      border-radius: 8px;
      padding: 9px 13px;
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
      overflow-x: auto;
      font-size: 0.84rem;
    }
    .audit-summary {
      display: flex;
      flex-wrap: wrap;
      gap: 14px;
      margin: 12px 0;
      font-size: 0.86rem;
    }
    .audit-pill {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      padding: 6px 12px;
      border-radius: 8px;
    }
    .audit-table-wrap {
      overflow-x: auto;
      margin-top: 10px;
    }
    table {
      width: 100%;
      border-collapse: collapse;
      font-size: 0.84rem;
    }
    th, td {
      padding: 9px 10px;
      border-bottom: 1px solid var(--border);
      text-align: left;
      white-space: nowrap;
    }
    th { color: var(--muted); font-weight: 600; background: var(--panel-soft); }
    .dir-credit { color: var(--ok); font-weight: 700; }
    .dir-debit { color: #93c5fd; font-weight: 700; }
    .status-ok { color: var(--ok); font-weight: 700; }
    .status-warn { color: var(--warn); font-weight: 700; }
    .status-err { color: var(--err); font-weight: 700; }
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
      max-width: 500px;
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
          <span class="version-tag" id="headerVersion">v0.4.0</span>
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
          <button type="button" class="action-btn secondary" id="btnAutoWalkthrough" onclick="runFullWalkthrough()"></button>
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
          <input id="amount" type="number" value="250000" />
        </div>
      </div>

      <div class="actions">
        <button type="button" class="action-btn" id="btnSendTransfer" onclick="sendTransfer()"></button>
        <button type="button" class="action-btn secondary" id="btnCheckBalance" onclick="checkBalance()"></button>
      </div>

      <div class="sub-panel">
        <div class="grid-form" style="margin-bottom: 10px;">
          <div>
            <label for="topupAmount" id="labelTopupAmount"></label>
            <input id="topupAmount" type="number" value="500000" min="1" />
          </div>
          <div>
            <label for="highRiskAmount" id="labelHighRiskAmount"></label>
            <input id="highRiskAmount" type="number" value="5000000" min="1" />
          </div>
        </div>
        <div class="actions">
          <button type="button" class="action-btn secondary" id="btnTopUp" onclick="requestTopUpConfirm()"></button>
          <button type="button" class="action-btn secondary" id="btnHighRisk" onclick="requestHighRiskConfirm()"></button>
        </div>
      </div>
    </div>

    <div class="card" id="sectionResponse">
      <div class="friendly-summary" id="plainResultSummary"></div>
      <div class="meta-bar">
        <div><span id="labelHttpStatus"></span> <span id="httpStatus">-</span></div>
        <div><span id="labelReqId"></span> <span id="reqId">-</span></div>
      </div>
      <pre id="responseBox"></pre>
    </div>

    <div class="card" id="sectionAudit">
      <div class="card-header">
        <h2 class="card-title" id="auditTitle"></h2>
      </div>
      <div style="color: var(--muted); font-size: 0.86rem; margin-bottom: 12px;" id="auditDesc"></div>

      <div class="grid-form">
        <div>
          <label for="fromDate" id="labelFromDate"></label>
          <input id="fromDate" type="date" />
        </div>
        <div>
          <label for="toDate" id="labelToDate"></label>
          <input id="toDate" type="date" />
        </div>
      </div>

      <div class="actions">
        <button type="button" class="action-btn" id="btnFilterRange" onclick="loadLedgerEntries(false)"></button>
        <button type="button" class="action-btn secondary" id="btnAllTime" onclick="loadLedgerEntries(true)"></button>
      </div>

      <div class="audit-summary" id="auditTotals"></div>

      <div class="audit-table-wrap">
        <table>
          <thead>
            <tr>
              <th id="thId"></th>
              <th id="thType"></th>
              <th id="thDir"></th>
              <th id="thAccount"></th>
              <th id="thAmount"></th>
              <th id="thStatus"></th>
              <th id="thKey"></th>
              <th id="thTime"></th>
            </tr>
          </thead>
          <tbody id="ledgerTableBody"></tbody>
        </table>
      </div>
    </div>

    <div class="card" id="sectionReleases">
      <div class="card-header">
        <h2 class="card-title" id="releaseHistoryTitle"></h2>
        <button type="button" class="action-btn secondary" id="btnInspectVersion" onclick="loadVersionInfo()"></button>
      </div>
      <div style="color: var(--muted); font-size: 0.85rem;" id="semverExplanation"></div>
      <div id="releaseList"></div>
    </div>
  </div>

  <!-- Modal Konfirmasi & Fokus Tutorial -->
  <div class="modal-backdrop" id="modalBackdrop" role="dialog" aria-modal="true">
    <div class="modal-card">
      <h3 class="modal-title" id="modalTitle"></h3>
      <p class="modal-body" id="modalBody"></p>
      <p class="modal-note" id="modalNote"></p>
      <div class="actions" id="modalActions"></div>
    </div>
  </div>

  <script>
    const i18n = {
      id: {
        appTitle: "PulseLedger",
        appSubtitle: "Sistem microservices Go untuk evaluasi risiko, pembukuan debit/kredit, dan buku besar anti-ganda",
        versionLabel: "Versi Aktif",
        tutorialSectionTitle: "Tutorial Interaktif Langkah demi Langkah (Untuk Orang Awam)",
        tutorialIntro: "Anda bisa menjalankan per langkah atau klik \"Jalankan Sekali Jalan (Otomatis)\" yang akan menggulir ke bagian terkait dan membuka dialog penjelasan untuk setiap langkah.",
        btnRunStep: "Jalankan Langkah Ini",
        btnAutoWalkthrough: "Jalankan Sekali Jalan (Otomatis)",
        btnPrevStep: "Sebelumnya",
        btnNextStep: "Berikutnya",
        walkthroughIdle: "Siap dijalankan. Klik \"Jalankan Sekali Jalan (Otomatis)\" untuk simulasi terpandu dengan auto-scroll dan dialog fokus.",
        walkthroughRunning: function(idx, total, title) {
          return "Mode otomatis (" + idx + "/" + total + "): " + title;
        },
        walkthroughDone: "Tutorial otomatis selesai! Seluruh alur saldo, transfer COMMITTED, anti-ganda, dan batas risiko telah diperagakan.",
        testerTitle: "Panel Transaksi, Saldo, Top-Up & Batas Risiko",
        labelIdemKey: "Idempotency Key (Kunci Anti-Potong-Ganda)",
        labelAccountId: "Account ID",
        labelAmount: "Nominal Transfer",
        labelTopupAmount: "Nominal Top-Up (Pilih Sendiri)",
        labelHighRiskAmount: "Nominal Batas Risiko Tinggi (Atur Sendiri)",
        btnSendTransfer: "Kirim Transfer",
        btnCheckBalance: "Cek Saldo Akun",
        btnTopUp: "Top-Up Saldo (Konfirmasi)",
        btnHighRisk: "Terapkan Preset Risiko Tinggi (Konfirmasi)",
        plainResultDefault: "Penjelasan hasil dalam bahasa sederhana akan muncul di sini setelah Anda menjalankan aksi.",
        labelHttpStatus: "Status HTTP:",
        labelReqId: "Request ID:",
        auditTitle: "Buku Besar Audit (Pembukuan DEBIT & CREDIT)",
        auditDesc: "Mencatat seluruh top-up (CREDIT / saldo masuk) dan transfer (DEBIT / saldo keluar). Pilih rentang tanggal atau klik \"Seluruh Waktu\" untuk melihat dari awal sampai saat ini.",
        labelFromDate: "Dari Tanggal",
        labelToDate: "Sampai Tanggal",
        btnFilterRange: "Tampilkan Rentang Tanggal",
        btnAllTime: "Seluruh Waktu (Awal s.d. Saat Ini)",
        thId: "ID",
        thType: "Jenis",
        thDir: "Posisi",
        thAccount: "Akun",
        thAmount: "Nominal",
        thStatus: "Status",
        thKey: "Kunci / Ref",
        thTime: "Waktu (UTC)",
        releaseHistoryTitle: "Riwayat Versi & Peningkatan per Rilis (SemVer)",
        btnInspectVersion: "Lihat JSON /v1/version",
        semverExplanation: "Kaedah SemVer (MAJOR.MINOR.PATCH): MAJOR = perubahan besar/breaking, MINOR = fitur baru kompatibel, PATCH = perbaikan bug/stabilitas. Versi lama tetap ditampilkan agar asal fitur terlihat jelas.",
        modalYes: "Ya, Lanjutkan",
        modalNo: "Tidak / Batal",
        modalNext: "Lanjut ke Langkah Berikutnya",
        modalFinish: "Selesai",
        confirmTopupTitle: "Konfirmasi Top-Up Saldo",
        confirmTopupBody: function(acc, amt) {
          return "Apakah Anda yakin ingin melakukan TOP-UP (CREDIT) sebesar " + Number(amt).toLocaleString("id-ID") + " ke akun " + acc + "?";
        },
        confirmTopupNote: "Transaksi top-up akan menambah saldo akun dan tercatat sebagai CREDIT pada riwayat buku besar.",
        confirmRiskTitle: "Konfirmasi Preset Risiko Tinggi",
        confirmRiskBody: function(acc, amt) {
          return "Apakah Anda yakin ingin mengatur & menguji nominal risiko tinggi sebesar " + Number(amt).toLocaleString("id-ID") + " pada akun " + acc + "?";
        },
        confirmRiskNote: "Nominal di atas batas aman (1.000.000) akan ditolak otomatis oleh risk-service (422 REJECTED).",
        steps: [
          {
            targetId: "sectionTester",
            title: "Langkah 1: Cek Saldo Akun Awal",
            desc: "Sistem mengecek saldo akun acc-101. Akun baru otomatis mendapat saldo awal 1.000.000.",
            why: "Penjelasan awam: Seperti mengecek saldo rekening sebelum bertransaksi agar kita tahu dana mencukupi."
          },
          {
            targetId: "sectionTester",
            title: "Langkah 2: Kirim Transfer Valid (COMMITTED)",
            desc: "Sistem mengirim transfer 250.000 dengan kunci unik baru agar statusnya COMMITTED dan saldo berkurang (DEBIT).",
            why: "Penjelasan awam: Transaksi normal yang lolos cek risiko akan dicatat ke buku besar sebagai pengeluaran/debit dan mengurangi saldo."
          },
          {
            targetId: "sectionTester",
            title: "Langkah 3: Uji Anti-Potong-Ganda (Idempotency)",
            desc: "Sistem mengirim ulang request dengan kunci yang sama persis. Hasilnya \"duplicate\": true sehingga saldo tidak dipotong lagi.",
            why: "Penjelasan awam: Jika sinyal internet putus lalu Anda menekan kirim ulang, sistem tidak akan menagih atau memotong saldo dua kali."
          },
          {
            targetId: "sectionAudit",
            title: "Langkah 4: Uji Batas Risiko Tinggi & Audit Buku Besar",
            desc: "Sistem menguji nominal risiko tinggi (5.000.000) yang ditolak otomatis, lalu memuat riwayat buku besar DEBIT & CREDIT.",
            why: "Penjelasan awam: Transaksi berisiko tinggi dicegah otomatis, sementara transaksi sah tercatat rapi di buku besar untuk diaudit."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Koneksi gagal. Pastikan api-gateway, risk-service, dan ledger-service sedang berjalan.";
          if (actionType === "transfer") {
            if (status === 201) return "Berhasil (201 Created): Transfer COMMITTED (DEBIT) dan saldo akun diperbarui menjadi " + Number(data.balance_after).toLocaleString("id-ID") + ".";
            if (status === 200 && data && data.duplicate) return "Anti-Ganda Aktif (200 OK): Request duplikat terdeteksi (duplicate: true). Saldo tidak dipotong ulang.";
            if (status === 422 && data && data.status === "REJECTED") return "Ditolak Aturan Risiko (422): Nominal melebihi batas risiko aman sehingga transaksi diblokir.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Saldo Tidak Cukup (422): Gunakan Top-Up untuk menambah saldo akun.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Saldo akun " + data.account_id + " saat ini: " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-Up CREDIT berhasil! Saldo akun " + data.account_id + " kini " + Number(data.balance).toLocaleString("id-ID") + " dan tercatat di riwayat.";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Riwayat audit memuat " + data.count + " entri (Total CREDIT: " + Number(data.total_credit).toLocaleString("id-ID") + " | Total DEBIT: " + Number(data.total_debit).toLocaleString("id-ID") + ").";
          }
          if (actionType === "version") {
            if (status === 200 && data) return "Metadata versi " + data.version + " (" + data.versioning_spec + ") berhasil dimuat.";
          }
          return "Respons diterima dengan status HTTP " + status + ".";
        }
      },
      en: {
        appTitle: "PulseLedger",
        appSubtitle: "Go microservices system for risk evaluation, debit/credit bookkeeping, and idempotent ledger recording",
        versionLabel: "Active Release",
        tutorialSectionTitle: "Interactive Step-by-Step Walkthrough (Beginner-Friendly)",
        tutorialIntro: "Run step by step or click \"Run Full Walkthrough (Auto)\" to auto-scroll to each area and open a focused plain-language dialog for every step.",
        btnRunStep: "Run This Step",
        btnAutoWalkthrough: "Run Full Walkthrough (Auto)",
        btnPrevStep: "Previous",
        btnNextStep: "Next",
        walkthroughIdle: "Ready. Click \"Run Full Walkthrough (Auto)\" for a guided run with auto-scroll and focused dialog explanations.",
        walkthroughRunning: function(idx, total, title) {
          return "Auto walkthrough (" + idx + "/" + total + "): " + title;
        },
        walkthroughDone: "Walkthrough finished! Balance check, COMMITTED transfer, idempotency replay, and risk rejection have all been demonstrated.",
        testerTitle: "Transfer, Balance, Top-Up & Risk Threshold Panel",
        labelIdemKey: "Idempotency Key (Deduplication Key)",
        labelAccountId: "Account ID",
        labelAmount: "Transfer Amount",
        labelTopupAmount: "Top-Up Amount (Custom)",
        labelHighRiskAmount: "High-Risk Threshold Amount (Custom)",
        btnSendTransfer: "Send Transfer",
        btnCheckBalance: "Check Balance",
        btnTopUp: "Top-Up Balance (Confirm)",
        btnHighRisk: "Apply High-Risk Preset (Confirm)",
        plainResultDefault: "A plain-language summary of the result will appear here after you run an action.",
        labelHttpStatus: "HTTP Status:",
        labelReqId: "Request ID:",
        auditTitle: "Ledger Audit Book (DEBIT & CREDIT)",
        auditDesc: "Records top-ups (CREDIT / inflow) and transfers (DEBIT / outflow). Filter by date range or click \"All Time\" from inception to now.",
        labelFromDate: "From Date",
        labelToDate: "To Date",
        btnFilterRange: "Apply Date Range",
        btnAllTime: "All Time (Inception to Now)",
        thId: "ID",
        thType: "Type",
        thDir: "Side",
        thAccount: "Account",
        thAmount: "Amount",
        thStatus: "Status",
        thKey: "Key / Ref",
        thTime: "Time (UTC)",
        releaseHistoryTitle: "Release History & Changes per Version (SemVer)",
        btnInspectVersion: "View /v1/version JSON",
        semverExplanation: "SemVer rule (MAJOR.MINOR.PATCH): MAJOR = breaking change, MINOR = backward-compatible feature, PATCH = bug fix or stability improvement. Older versions remain visible so feature history stays clear.",
        modalYes: "Yes, Proceed",
        modalNo: "No / Cancel",
        modalNext: "Next Step",
        modalFinish: "Finish",
        confirmTopupTitle: "Confirm Balance Top-Up",
        confirmTopupBody: function(acc, amt) {
          return "Are you sure you want to TOP-UP (CREDIT) " + Number(amt).toLocaleString("en-US") + " to account " + acc + "?";
        },
        confirmTopupNote: "Top-up adds account balance and is recorded as a CREDIT entry in the ledger audit log.",
        confirmRiskTitle: "Confirm High-Risk Preset",
        confirmRiskBody: function(acc, amt) {
          return "Are you sure you want to apply & test high-risk amount " + Number(amt).toLocaleString("en-US") + " on account " + acc + "?";
        },
        confirmRiskNote: "Amounts above the safe threshold (1,000,000) are automatically rejected by risk-service (422 REJECTED).",
        steps: [
          {
            targetId: "sectionTester",
            title: "Step 1: Check Initial Account Balance",
            desc: "Checks balance for acc-101. New accounts automatically start with 1,000,000.",
            why: "Plain-language explanation: Like checking your balance first so you know funds are available before a transfer."
          },
          {
            targetId: "sectionTester",
            title: "Step 2: Send Valid Transfer (COMMITTED)",
            desc: "Sends a 250,000 transfer with a fresh unique key so it commits (COMMITTED) and debits the balance (DEBIT).",
            why: "Plain-language explanation: A valid transfer passing risk checks is recorded as DEBIT and reduces account balance."
          },
          {
            targetId: "sectionTester",
            title: "Step 3: Test Idempotency (Duplicate Guard)",
            desc: "Replays the exact same request key. The response shows \"duplicate\": true without debiting balance again.",
            why: "Plain-language explanation: If your connection drops and you retry, the system prevents double-charging your balance."
          },
          {
            targetId: "sectionAudit",
            title: "Step 4: Test High-Risk Rejection & Audit Ledger",
            desc: "Tests a high-risk amount (5,000,000) that gets rejected, then loads the DEBIT & CREDIT ledger audit table.",
            why: "Plain-language explanation: High-risk transfers are blocked automatically, while valid entries stay in the audit ledger."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Network error. Ensure api-gateway, risk-service, and ledger-service are running.";
          if (actionType === "transfer") {
            if (status === 201) return "Created (201): Transfer COMMITTED (DEBIT). Updated balance: " + Number(data.balance_after).toLocaleString("en-US") + ".";
            if (status === 200 && data && data.duplicate) return "Idempotent Replay (200 OK): Duplicate detected (duplicate: true). Balance was not debited again.";
            if (status === 422 && data && data.status === "REJECTED") return "Rejected by Risk Policy (422): Amount exceeds safe threshold.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Insufficient Funds (422): Top up balance first.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Current balance for " + data.account_id + ": " + Number(data.balance).toLocaleString("en-US") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-Up CREDIT succeeded! Balance for " + data.account_id + " is now " + Number(data.balance).toLocaleString("en-US") + ".";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Audit log loaded " + data.count + " entries (Total CREDIT: " + Number(data.total_credit).toLocaleString("en-US") + " | Total DEBIT: " + Number(data.total_debit).toLocaleString("en-US") + ").";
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
    let cachedVersionPayload = null;
    let isBusy = false;
    let idempotencyReplayKey = "tx-idem-demo-001";

    function t() {
      return i18n[currentLang];
    }

    function openConfirmModal(title, body, note, onConfirm) {
      const backdrop = document.getElementById("modalBackdrop");
      document.getElementById("modalTitle").textContent = title;
      document.getElementById("modalBody").textContent = body;
      document.getElementById("modalNote").textContent = note;

      const actions = document.getElementById("modalActions");
      actions.innerHTML = "";

      const btnYes = document.createElement("button");
      btnYes.type = "button";
      btnYes.className = "action-btn";
      btnYes.textContent = t().modalYes;
      btnYes.onclick = async function() {
        closeModal();
        await onConfirm();
      };

      const btnNo = document.createElement("button");
      btnNo.type = "button";
      btnNo.className = "action-btn secondary";
      btnNo.textContent = t().modalNo;
      btnNo.onclick = closeModal;

      actions.appendChild(btnYes);
      actions.appendChild(btnNo);
      backdrop.classList.add("open");
    }

    function openTutorialFocusModal(stepTitle, stepDesc, stepWhy, isLast, onNext) {
      const backdrop = document.getElementById("modalBackdrop");
      document.getElementById("modalTitle").textContent = stepTitle;
      document.getElementById("modalBody").textContent = stepDesc;
      document.getElementById("modalNote").textContent = stepWhy;

      const actions = document.getElementById("modalActions");
      actions.innerHTML = "";

      const btnNext = document.createElement("button");
      btnNext.type = "button";
      btnNext.className = "action-btn";
      btnNext.textContent = isLast ? t().modalFinish : t().modalNext;
      btnNext.onclick = async function() {
        closeModal();
        if (onNext) await onNext();
      };

      const btnClose = document.createElement("button");
      btnClose.type = "button";
      btnClose.className = "action-btn secondary";
      btnClose.textContent = t().modalNo;
      btnClose.onclick = closeModal;

      actions.appendChild(btnNext);
      actions.appendChild(btnClose);
      backdrop.classList.add("open");
    }

    function closeModal() {
      document.getElementById("modalBackdrop").classList.remove("open");
    }

    function scrollToSection(id) {
      const el = document.getElementById(id);
      if (el) {
        el.scrollIntoView({ behavior: "smooth", block: "start" });
      }
    }

    function setLanguage(lang) {
      currentLang = lang;
      document.documentElement.lang = lang;
      document.getElementById("btnLangID").classList.toggle("active", lang === "id");
      document.getElementById("btnLangEN").classList.toggle("active", lang === "en");
      applyStaticTranslations();
      renderTutorialStep();
      renderReleases();
    }

    function applyStaticTranslations() {
      const tr = t();
      document.title = tr.appTitle + " — v0.4.0";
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
      document.getElementById("labelHighRiskAmount").textContent = tr.labelHighRiskAmount;
      document.getElementById("btnSendTransfer").textContent = tr.btnSendTransfer;
      document.getElementById("btnCheckBalance").textContent = tr.btnCheckBalance;
      document.getElementById("btnTopUp").textContent = tr.btnTopUp;
      document.getElementById("btnHighRisk").textContent = tr.btnHighRisk;

      document.getElementById("labelHttpStatus").textContent = tr.labelHttpStatus;
      document.getElementById("labelReqId").textContent = tr.labelReqId;

      document.getElementById("auditTitle").textContent = tr.auditTitle;
      document.getElementById("auditDesc").textContent = tr.auditDesc;
      document.getElementById("labelFromDate").textContent = tr.labelFromDate;
      document.getElementById("labelToDate").textContent = tr.labelToDate;
      document.getElementById("btnFilterRange").textContent = tr.btnFilterRange;
      document.getElementById("btnAllTime").textContent = tr.btnAllTime;
      document.getElementById("thId").textContent = tr.thId;
      document.getElementById("thType").textContent = tr.thType;
      document.getElementById("thDir").textContent = tr.thDir;
      document.getElementById("thAccount").textContent = tr.thAccount;
      document.getElementById("thAmount").textContent = tr.thAmount;
      document.getElementById("thStatus").textContent = tr.thStatus;
      document.getElementById("thKey").textContent = tr.thKey;
      document.getElementById("thTime").textContent = tr.thTime;

      document.getElementById("releaseHistoryTitle").textContent = tr.releaseHistoryTitle;
      document.getElementById("btnInspectVersion").textContent = tr.btnInspectVersion;
      document.getElementById("semverExplanation").textContent = tr.semverExplanation;

      const summaryEl = document.getElementById("plainResultSummary");
      if (!summaryEl.dataset.hasResult) {
        summaryEl.textContent = tr.plainResultDefault;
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

    async function executeStepLogic(idx) {
      currentStepIndex = idx;
      renderTutorialStep();
      const step = t().steps[idx];
      scrollToSection(step.targetId);

      if (idx === 0) {
        document.getElementById("accountId").value = "acc-101";
        await checkBalance();
      } else if (idx === 1) {
        const freshKey = "tx-step2-" + Date.now() + "-" + Math.floor(Math.random() * 1000);
        document.getElementById("idemKey").value = freshKey;
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer();
      } else if (idx === 2) {
        document.getElementById("idemKey").value = idempotencyReplayKey;
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer();
      } else if (idx === 3) {
        const riskVal = Number(document.getElementById("highRiskAmount").value) || 5000000;
        document.getElementById("idemKey").value = "tx-risk-" + Date.now();
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = riskVal;
        await sendTransfer();
        await loadLedgerEntries(true);
      }
    }

    async function runCurrentTutorialStep() {
      if (isBusy) return;
      isBusy = true;
      try {
        await executeStepLogic(currentStepIndex);
      } finally {
        isBusy = false;
      }
    }

    function runFullWalkthrough() {
      if (isBusy) return;
      const steps = t().steps;
      const runStepAt = async function(idx) {
        if (idx >= steps.length) {
          isBusy = false;
          document.getElementById("walkthroughStatus").textContent = t().walkthroughDone;
          return;
        }
        isBusy = true;
        document.getElementById("walkthroughStatus").textContent = t().walkthroughRunning(idx + 1, steps.length, steps[idx].title);
        try {
          await executeStepLogic(idx);
        } finally {
          isBusy = false;
        }
        const st = t().steps[idx];
        openTutorialFocusModal(
          st.title,
          st.desc + " | " + (document.getElementById("plainResultSummary").textContent || ""),
          st.why,
          idx === steps.length - 1,
          function() { return runStepAt(idx + 1); }
        );
      };
      runStepAt(0);
    }

    function nextTutorialStep() {
      currentStepIndex = (currentStepIndex + 1) % t().steps.length;
      renderTutorialStep();
    }

    function prevTutorialStep() {
      currentStepIndex = (currentStepIndex - 1 + t().steps.length) % t().steps.length;
      renderTutorialStep();
    }

    function requestTopUpConfirm() {
      const acc = document.getElementById("accountId").value.trim() || "acc-101";
      const amt = Number(document.getElementById("topupAmount").value);
      if (!amt || amt <= 0) {
        renderResponse(422, "Unprocessable Entity", "-", JSON.stringify({ error: "amount must be positive" }), "topup");
        return;
      }
      openConfirmModal(
        t().confirmTopupTitle,
        t().confirmTopupBody(acc, amt),
        t().confirmTopupNote,
        async function() {
          await topUpBalance(acc, amt);
        }
      );
    }

    function requestHighRiskConfirm() {
      const acc = document.getElementById("accountId").value.trim() || "acc-101";
      const amt = Number(document.getElementById("highRiskAmount").value) || 5000000;
      openConfirmModal(
        t().confirmRiskTitle,
        t().confirmRiskBody(acc, amt),
        t().confirmRiskNote,
        async function() {
          document.getElementById("idemKey").value = "tx-risk-" + Date.now();
          document.getElementById("accountId").value = acc;
          document.getElementById("amount").value = amt;
          await sendTransfer();
        }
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
      } else if (status === 422 || status === 404) {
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

    async function checkBalance() {
      const accId = encodeURIComponent(document.getElementById("accountId").value.trim() || "acc-101");
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/accounts/" + accId);
        const text = await res.text();
        renderResponse(res.status, res.statusText, "account-balance", text, "balance");
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "balance");
      }
    }

    async function topUpBalance(accId, amt) {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/accounts/topup", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ account_id: accId, amount: amt })
        });
        const text = await res.text();
        renderResponse(res.status, res.statusText, "account-topup", text, "topup");
        await loadLedgerEntries(true);
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "topup");
      }
    }

    async function sendTransfer() {
      const payload = {
        idempotency_key: document.getElementById("idemKey").value.trim(),
        account_id: document.getElementById("accountId").value.trim(),
        amount: Number(document.getElementById("amount").value)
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
          await loadLedgerEntries(true);
        }
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "transfer");
      }
    }

    function renderAuditTable(data) {
      const totalsEl = document.getElementById("auditTotals");
      const tbody = document.getElementById("ledgerTableBody");
      tbody.innerHTML = "";

      const locale = currentLang === "en" ? "en-US" : "id-ID";
      const creditFmt = Number(data.total_credit || 0).toLocaleString(locale);
      const debitFmt = Number(data.total_debit || 0).toLocaleString(locale);
      const netFmt = Number(data.net_flow || 0).toLocaleString(locale);

      totalsEl.innerHTML =
        '<div class="audit-pill">' + (currentLang === "en" ? "Total CREDIT (Inflow): " : "Total CREDIT (Masuk): ") + '<strong class="dir-credit">' + creditFmt + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Total DEBIT (Outflow): " : "Total DEBIT (Keluar): ") + '<strong class="dir-debit">' + debitFmt + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Net Flow: " : "Selisih Bersih: ") + '<strong>' + netFmt + '</strong></div>' +
        '<div class="audit-pill">' + (currentLang === "en" ? "Entries: " : "Jumlah Entri: ") + '<strong>' + (data.count || 0) + '</strong></div>';

      (data.entries || []).forEach(function(row) {
        const tr = document.createElement("tr");
        const isCredit = row.direction === "CREDIT";
        const cells = [
          String(row.id),
          row.entry_type,
          row.direction,
          row.account_id,
          Number(row.amount).toLocaleString(locale),
          row.status,
          row.idempotency_key,
          row.created_at
        ];
        cells.forEach(function(val, idx) {
          const td = document.createElement("td");
          td.textContent = val;
          if (idx === 2) {
            td.className = isCredit ? "dir-credit" : "dir-debit";
          }
          tr.appendChild(td);
        });
        tbody.appendChild(tr);
      });
    }

    async function loadLedgerEntries(allTime) {
      const fromVal = document.getElementById("fromDate").value;
      const toVal = document.getElementById("toDate").value;
      const params = new URLSearchParams();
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
          renderAuditTable(parsed);
        }
        renderResponse(res.status, res.statusText, "ledger-audit", text, "entries");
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

    async function loadVersionInfo() {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/version");
        const text = await res.text();
        cachedVersionPayload = JSON.parse(text);
        renderReleases();
        renderResponse(res.status, res.statusText, "version-meta", text, "version");
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "version");
      }
    }

    applyStaticTranslations();
    renderTutorialStep();
    loadVersionInfo();
    loadLedgerEntries(true);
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
