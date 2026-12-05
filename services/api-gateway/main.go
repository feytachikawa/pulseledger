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
	serviceVersion = "0.3.0"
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
			Version: "v0.3.0",
			TypeID:  "MINOR — Fitur Baru & Panduan Interaktif",
			TypeEN:  "MINOR — Backward-Compatible Feature & Guided UX",
			ID: LocalizedRelease{
				Summary: "Pelacakan saldo akun, top-up demo, peralihan bahasa seragam (ID/EN), dan tutorial interaktif sekali jalan.",
				Changes: []string{
					"Menambahkan pelacakan saldo akun otomatis (saldo awal 1.000.000) dan fitur top-up +500.000.",
					"Menambahkan tutorial 4 langkah interaktif dengan mode eksekusi otomatis sekali jalan untuk pengguna awam.",
					"Menambahkan tombol ganti bahasa (ID / EN) yang menyelaraskan seluruh teks UI, panduan, dan catatan rilis.",
				},
			},
			EN: LocalizedRelease{
				Summary: "Account balance tracking, demo top-up, unified language switcher (ID/EN), and one-click auto walkthrough.",
				Changes: []string{
					"Added account balance tracking with automatic initial balance (1,000,000) and +500,000 top-up action.",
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
      font-family: ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.55;
    }
    .container {
      max-width: 1000px;
      margin: 28px auto 52px;
      padding: 0 20px;
    }
    .header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 14px;
      margin-bottom: 20px;
    }
    h1 { margin: 0; font-size: 1.52rem; letter-spacing: -0.01em; }
    .subtitle { color: var(--muted); font-size: 0.92rem; margin-top: 4px; }
    .header-controls {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 10px;
    }
    .version-pill {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      background: var(--panel);
      border: 1px solid var(--border);
      padding: 7px 12px;
      border-radius: 999px;
      font-size: 0.84rem;
    }
    .version-tag {
      background: rgba(34, 197, 94, 0.16);
      color: #86efac;
      font-weight: 700;
      padding: 2px 8px;
      border-radius: 999px;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    }
    .lang-switch {
      display: inline-flex;
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 8px;
      overflow: hidden;
    }
    .lang-btn {
      border: none;
      background: transparent;
      color: var(--muted);
      padding: 7px 12px;
      font-size: 0.82rem;
      font-weight: 700;
      cursor: pointer;
    }
    .lang-btn.active {
      background: var(--accent);
      color: #fff;
    }
    .card {
      background: var(--panel);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 20px;
      margin-bottom: 18px;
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
    .step-title {
      font-size: 1.03rem;
      font-weight: 700;
      margin: 0 0 6px;
    }
    .step-desc, .step-why {
      margin: 0 0 8px;
      font-size: 0.9rem;
    }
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
    .guide-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(215px, 1fr));
      gap: 12px;
      margin-top: 14px;
    }
    .guide-item {
      background: var(--panel-soft);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 12px;
    }
    .guide-item strong {
      display: block;
      font-size: 0.9rem;
      margin-bottom: 4px;
    }
    .guide-item span {
      display: block;
      font-size: 0.84rem;
      color: var(--muted);
    }
    .grid-form {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
      gap: 12px;
      margin-bottom: 14px;
    }
    label {
      display: block;
      font-size: 0.82rem;
      color: var(--muted);
      margin-bottom: 6px;
    }
    input {
      width: 100%;
      padding: 10px 12px;
      border-radius: 8px;
      border: 1px solid var(--border);
      background: #10161c;
      color: var(--text);
      font-size: 0.92rem;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 10px;
    }
    button.action-btn {
      border: none;
      border-radius: 8px;
      padding: 10px 14px;
      font-size: 0.88rem;
      font-weight: 600;
      cursor: pointer;
      color: #fff;
      background: var(--accent);
    }
    button.action-btn:hover { background: var(--accent-hover); }
    button.action-btn.secondary {
      background: #25313f;
      color: var(--text);
      border: 1px solid var(--border);
    }
    button.action-btn.secondary:hover { background: #303f50; }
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
      font-size: 0.85rem;
    }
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
    .change-list {
      margin: 8px 0 0;
      padding-left: 18px;
      font-size: 0.88rem;
    }
    .change-list li { margin-bottom: 5px; }
  </style>
</head>
<body>
  <div class="container">
    <div class="header">
      <div>
        <h1 id="appTitle">PulseLedger</h1>
        <div class="subtitle" id="appSubtitle"></div>
      </div>
      <div class="header-controls">
        <div class="lang-switch" role="group" aria-label="Language Switcher">
          <button type="button" class="lang-btn active" id="btnLangID" onclick="setLanguage('id')">ID</button>
          <button type="button" class="lang-btn" id="btnLangEN" onclick="setLanguage('en')">EN</button>
        </div>
        <div class="version-pill">
          <span id="versionLabel"></span>
          <span class="version-tag" id="headerVersion">v0.3.0</span>
          <span style="color: var(--muted);">SemVer</span>
        </div>
      </div>
    </div>

    <div class="card">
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

      <div class="guide-grid" id="featureGuideGrid"></div>
    </div>

    <div class="card">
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
        <button type="button" class="action-btn secondary" id="btnTopUp" onclick="topUpBalance()"></button>
        <button type="button" class="action-btn secondary" id="btnHighRisk" onclick="presetHighRisk()"></button>
        <button type="button" class="action-btn secondary" id="btnViewEntries" onclick="loadLedgerEntries()"></button>
      </div>
    </div>

    <div class="card">
      <div class="friendly-summary" id="plainResultSummary"></div>
      <div class="meta-bar">
        <div><span id="labelHttpStatus"></span> <span id="httpStatus">-</span></div>
        <div><span id="labelReqId"></span> <span id="reqId">-</span></div>
      </div>
      <pre id="responseBox"></pre>
    </div>

    <div class="card">
      <div class="card-header">
        <h2 class="card-title" id="releaseHistoryTitle"></h2>
        <button type="button" class="action-btn secondary" id="btnInspectVersion" onclick="loadVersionInfo()"></button>
      </div>
      <div style="color: var(--muted); font-size: 0.85rem;" id="semverExplanation"></div>
      <div id="releaseList"></div>
    </div>
  </div>

  <script>
    const i18n = {
      id: {
        appTitle: "PulseLedger",
        appSubtitle: "Sistem microservices Go untuk evaluasi risiko transaksi, pelacakan saldo, dan buku besar anti-ganda",
        versionLabel: "Versi Aktif",
        tutorialSectionTitle: "Tutorial Interaktif Langkah demi Langkah (Ramah Pemula)",
        tutorialIntro: "Anda bisa menjalankan langkah satu per satu atau klik \"Jalankan Sekali Jalan (Otomatis)\" untuk melihat seluruh skenario berjalan berurutan.",
        btnRunStep: "Jalankan Langkah Ini",
        btnAutoWalkthrough: "Jalankan Sekali Jalan (Otomatis)",
        btnPrevStep: "Sebelumnya",
        btnNextStep: "Berikutnya",
        walkthroughIdle: "Siap dijalankan. Klik \"Jalankan Sekali Jalan (Otomatis)\" untuk simulasi lengkap dari awal hingga akhir.",
        walkthroughRunning: function(idx, total, title) {
          return "Menjalankan otomatis langkah " + idx + " dari " + total + ": " + title + "...";
        },
        walkthroughDone: "Selesai! Seluruh 4 langkah utama telah dijalankan. Perhatikan hasil pada panel respons di bawah.",
        testerTitle: "Panel Uji Coba Transaksi & Saldo",
        labelIdemKey: "Idempotency Key (Kunci Unik Anti-Potong-Ganda)",
        labelAccountId: "Account ID (ID Akun)",
        labelAmount: "Amount (Nominal Transfer)",
        btnSendTransfer: "Kirim Transfer",
        btnCheckBalance: "Cek Saldo Akun",
        btnTopUp: "Top-Up +500.000",
        btnHighRisk: "Preset Risiko Tinggi (5.000.000)",
        btnViewEntries: "Lihat Riwayat Ledger",
        plainResultDefault: "Penjelasan hasil dalam bahasa sederhana akan muncul di sini setelah Anda menjalankan aksi.",
        labelHttpStatus: "Status HTTP:",
        labelReqId: "Request ID:",
        releaseHistoryTitle: "Riwayat Versi & Peningkatan per Rilis (SemVer)",
        btnInspectVersion: "Lihat JSON /v1/version",
        semverExplanation: "Kaedah SemVer (MAJOR.MINOR.PATCH): MAJOR = perubahan besar/breaking, MINOR = fitur baru yang kompatibel dengan versi lama, PATCH = perbaikan bug atau peningkatan stabilitas. Riwayat versi lama tetap dipertahankan agar asal fitur jelas.",
        guides: [
          {
            title: "1. Kirim Transfer & Idempotency",
            desc: "Memeriksa batas risiko, memotong saldo, lalu mencatat transaksi. Jika dikirim ulang dengan Idempotency Key yang sama, saldo tidak terpotong dua kali."
          },
          {
            title: "2. Cek Saldo & Top-Up",
            desc: "Menampilkan saldo akun (awal 1.000.000 untuk akun baru) dan menambah saldo (+500.000) agar pengujian bisa terus dilakukan."
          },
          {
            title: "3. Batas Risiko Otomatis",
            desc: "Menolak otomatis transfer di atas 1.000.000 sebagai simulasi perlindungan transaksi bernilai tinggi."
          },
          {
            title: "4. Riwayat Buku Besar (Ledger)",
            desc: "Menampilkan daftar transaksi tercatat secara kronologis untuk keperluan audit dan pemeriksaan."
          }
        ],
        steps: [
          {
            title: "Langkah 1: Cek Saldo Akun Awal",
            desc: "Memeriksa saldo akun acc-101. Akun baru otomatis mendapat saldo awal 1.000.000.",
            why: "Kegunaan: Memastikan dana tersedia sebelum transaksi diproses ke buku besar."
          },
          {
            title: "Langkah 2: Kirim Transfer Valid (250.000)",
            desc: "Mengirim transfer 250.000 dengan kunci tx-tutorial-001. Status menjadi COMMITTED dan saldo berkurang.",
            why: "Kegunaan: Membuktikan alur validasi risiko, pemotongan saldo, dan pencatatan transaksi berjalan."
          },
          {
            title: "Langkah 3: Kirim Ulang Request yang Sama (Uji Anti-Ganda)",
            desc: "Mengirim ulang request identik (tx-tutorial-001). Sistem mendeteksi duplikasi (\"duplicate\": true) sehingga saldo tidak terpotong lagi.",
            why: "Kegunaan: Mencegah potongan saldo ganda akibat klik berulang atau gangguan jaringan saat retry."
          },
          {
            title: "Langkah 4: Uji Penolakan Risiko Tinggi (5.000.000)",
            desc: "Mencoba transfer 5.000.000. Sistem menolak otomatis (REJECTED) karena melampaui batas risiko aman.",
            why: "Kegunaan: Menjaga keamanan sistem dengan menyaring transaksi berisiko tinggi sebelum masuk ledger."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Koneksi ke server gagal. Pastikan api-gateway, risk-service, dan ledger-service sedang berjalan.";
          if (actionType === "transfer") {
            if (status === 201) return "Berhasil (201 Created): Transaksi dicatat (COMMITTED) dan saldo akun telah diperbarui.";
            if (status === 200 && data && data.duplicate) return "Aman / Anti-Ganda (200 OK): Request duplikat terdeteksi (duplicate: true). Transaksi lama dikembalikan tanpa memotong saldo lagi.";
            if (status === 422 && data && data.status === "REJECTED") return "Ditolak Aturan Risiko (422): Nominal melebihi batas risiko aman sehingga transaksi tidak diproses.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Saldo Tidak Cukup (422): Sisa saldo akun lebih kecil dari nominal transfer. Gunakan Top-Up +500.000.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Saldo akun " + data.account_id + " saat ini adalah " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-up berhasil! Saldo akun " + data.account_id + " kini menjadi " + Number(data.balance).toLocaleString("id-ID") + ".";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Menampilkan " + data.count + " transaksi terakhir dari buku besar (ledger).";
          }
          if (actionType === "version") {
            if (status === 200 && data) return "Metadata versi " + data.version + " (" + data.versioning_spec + ") berhasil dimuat.";
          }
          return "Respons diterima dengan status HTTP " + status + ".";
        }
      },
      en: {
        appTitle: "PulseLedger",
        appSubtitle: "Go microservices system for transaction risk evaluation, account balances, and idempotent ledger recording",
        versionLabel: "Active Release",
        tutorialSectionTitle: "Interactive Step-by-Step Walkthrough (Beginner-Friendly)",
        tutorialIntro: "Run each step individually or click \"Run Full Walkthrough (Auto)\" to execute all scenarios in sequence.",
        btnRunStep: "Run This Step",
        btnAutoWalkthrough: "Run Full Walkthrough (Auto)",
        btnPrevStep: "Previous",
        btnNextStep: "Next",
        walkthroughIdle: "Ready. Click \"Run Full Walkthrough (Auto)\" to run the complete end-to-end demo automatically.",
        walkthroughRunning: function(idx, total, title) {
          return "Auto-running step " + idx + " of " + total + ": " + title + "...";
        },
        walkthroughDone: "Completed! All 4 steps ran in sequence. Inspect the response panel below.",
        testerTitle: "Transfer & Balance Playground",
        labelIdemKey: "Idempotency Key (Unique Deduplication Key)",
        labelAccountId: "Account ID",
        labelAmount: "Amount",
        btnSendTransfer: "Send Transfer",
        btnCheckBalance: "Check Balance",
        btnTopUp: "Top-Up +500,000",
        btnHighRisk: "Preset High Risk (5,000,000)",
        btnViewEntries: "View Ledger Entries",
        plainResultDefault: "A plain-language explanation of the result will appear here after you run an action.",
        labelHttpStatus: "HTTP Status:",
        labelReqId: "Request ID:",
        releaseHistoryTitle: "Release History & Changes per Version (SemVer)",
        btnInspectVersion: "View /v1/version JSON",
        semverExplanation: "SemVer rule (MAJOR.MINOR.PATCH): MAJOR = breaking change, MINOR = backward-compatible feature, PATCH = bug fix or stability improvement. Older release notes are preserved so each feature's origin stays clear.",
        guides: [
          {
            title: "1. Send Transfer & Idempotency",
            desc: "Checks risk threshold, debits balance, and records the entry. Replaying the same Idempotency Key will not debit the balance twice."
          },
          {
            title: "2. Check Balance & Top-Up",
            desc: "Views account balance (starts at 1,000,000 for new accounts) and adds +500,000 so testing stays effortless."
          },
          {
            title: "3. Automated Risk Threshold",
            desc: "Automatically rejects transfers above 1,000,000 to demonstrate high-value risk guardrails."
          },
          {
            title: "4. Ledger Audit History",
            desc: "Lists committed transactions in reverse chronological order for auditing and inspection."
          }
        ],
        steps: [
          {
            title: "Step 1: Check Initial Account Balance",
            desc: "Checks balance for account acc-101. New accounts automatically start with 1,000,000.",
            why: "Purpose: Ensures sufficient funds before committing a ledger transfer."
          },
          {
            title: "Step 2: Send Valid Transfer (250,000)",
            desc: "Sends a 250,000 transfer using key tx-tutorial-001. Status becomes COMMITTED and balance decreases.",
            why: "Purpose: Demonstrates end-to-end risk check, balance debit, and durable ledger recording."
          },
          {
            title: "Step 3: Replay Identical Request (Idempotency Check)",
            desc: "Resends the exact same request (tx-tutorial-001). The system returns \"duplicate\": true without debiting again.",
            why: "Purpose: Protects users from double charges during retries or flaky network connections."
          },
          {
            title: "Step 4: Trigger Risk Rejection (5,000,000)",
            desc: "Attempts a 5,000,000 transfer. The system rejects it (REJECTED) for exceeding the safe threshold.",
            why: "Purpose: Demonstrates policy isolation by blocking high-risk transfers before ledger write."
          }
        ],
        summarize: function(status, data, actionType) {
          if (status === 0) return "Network error. Make sure api-gateway, risk-service, and ledger-service are running.";
          if (actionType === "transfer") {
            if (status === 201) return "Created (201): Entry committed (COMMITTED) and account balance updated.";
            if (status === 200 && data && data.duplicate) return "Idempotent Replay (200 OK): Duplicate request detected (duplicate: true). Original result returned without double debit.";
            if (status === 422 && data && data.status === "REJECTED") return "Rejected by Risk Policy (422): Amount exceeds the automated risk threshold.";
            if (status === 422 && data && data.status === "INSUFFICIENT_FUNDS") return "Insufficient Funds (422): Account balance is lower than the requested amount. Use Top-Up +500,000.";
          }
          if (actionType === "balance") {
            if (status === 200 && data) return "Current balance for " + data.account_id + " is " + Number(data.balance).toLocaleString("en-US") + ".";
          }
          if (actionType === "topup") {
            if (status === 200 && data) return "Top-up succeeded! Balance for " + data.account_id + " is now " + Number(data.balance).toLocaleString("en-US") + ".";
          }
          if (actionType === "entries") {
            if (status === 200 && data) return "Showing " + data.count + " recent ledger entries.";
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
    let isAutoRunning = false;

    function t() {
      return i18n[currentLang];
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
      document.title = tr.appTitle + " — v" + "0.3.0";
      document.getElementById("appTitle").textContent = tr.appTitle;
      document.getElementById("appSubtitle").textContent = tr.appSubtitle;
      document.getElementById("versionLabel").textContent = tr.versionLabel;
      document.getElementById("tutorialSectionTitle").textContent = tr.tutorialSectionTitle;
      document.getElementById("tutorialIntro").textContent = tr.tutorialIntro;
      document.getElementById("btnRunStep").textContent = tr.btnRunStep;
      document.getElementById("btnAutoWalkthrough").textContent = tr.btnAutoWalkthrough;
      document.getElementById("btnPrevStep").textContent = tr.btnPrevStep;
      document.getElementById("btnNextStep").textContent = tr.btnNextStep;
      if (!isAutoRunning) {
        document.getElementById("walkthroughStatus").textContent = tr.walkthroughIdle;
      }
      document.getElementById("testerTitle").textContent = tr.testerTitle;
      document.getElementById("labelIdemKey").textContent = tr.labelIdemKey;
      document.getElementById("labelAccountId").textContent = tr.labelAccountId;
      document.getElementById("labelAmount").textContent = tr.labelAmount;
      document.getElementById("btnSendTransfer").textContent = tr.btnSendTransfer;
      document.getElementById("btnCheckBalance").textContent = tr.btnCheckBalance;
      document.getElementById("btnTopUp").textContent = tr.btnTopUp;
      document.getElementById("btnHighRisk").textContent = tr.btnHighRisk;
      document.getElementById("btnViewEntries").textContent = tr.btnViewEntries;
      document.getElementById("labelHttpStatus").textContent = tr.labelHttpStatus;
      document.getElementById("labelReqId").textContent = tr.labelReqId;
      document.getElementById("releaseHistoryTitle").textContent = tr.releaseHistoryTitle;
      document.getElementById("btnInspectVersion").textContent = tr.btnInspectVersion;
      document.getElementById("semverExplanation").textContent = tr.semverExplanation;

      const summaryEl = document.getElementById("plainResultSummary");
      if (!summaryEl.dataset.hasResult) {
        summaryEl.textContent = tr.plainResultDefault;
      }

      const guideGrid = document.getElementById("featureGuideGrid");
      guideGrid.innerHTML = "";
      tr.guides.forEach(function(item) {
        const div = document.createElement("div");
        div.className = "guide-item";
        const strong = document.createElement("strong");
        strong.textContent = item.title;
        const span = document.createElement("span");
        span.textContent = item.desc;
        div.appendChild(strong);
        div.appendChild(span);
        guideGrid.appendChild(div);
      });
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

    async function executeStepByIndex(idx) {
      currentStepIndex = idx;
      renderTutorialStep();
      if (idx === 0) {
        document.getElementById("accountId").value = "acc-101";
        await checkBalance();
      } else if (idx === 1) {
        document.getElementById("idemKey").value = "tx-tutorial-001";
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer();
      } else if (idx === 2) {
        document.getElementById("idemKey").value = "tx-tutorial-001";
        document.getElementById("accountId").value = "acc-101";
        document.getElementById("amount").value = 250000;
        await sendTransfer();
      } else if (idx === 3) {
        presetHighRisk();
        await sendTransfer();
      }
    }

    async function runCurrentTutorialStep() {
      await executeStepByIndex(currentStepIndex);
    }

    async function runFullWalkthrough() {
      if (isAutoRunning) return;
      isAutoRunning = true;
      const steps = t().steps;
      const statusLog = document.getElementById("walkthroughStatus");
      for (let i = 0; i < steps.length; i++) {
        statusLog.textContent = t().walkthroughRunning(i + 1, steps.length, steps[i].title);
        await executeStepByIndex(i);
        await new Promise(function(resolve) { setTimeout(resolve, 750); });
      }
      isAutoRunning = false;
      statusLog.textContent = t().walkthroughDone;
    }

    function nextTutorialStep() {
      currentStepIndex = (currentStepIndex + 1) % t().steps.length;
      renderTutorialStep();
    }

    function prevTutorialStep() {
      currentStepIndex = (currentStepIndex - 1 + t().steps.length) % t().steps.length;
      renderTutorialStep();
    }

    function presetHighRisk() {
      document.getElementById("idemKey").value = "tx-risk-" + Date.now();
      document.getElementById("accountId").value = "acc-101";
      document.getElementById("amount").value = 5000000;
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

    async function topUpBalance() {
      const payload = {
        account_id: document.getElementById("accountId").value.trim() || "acc-101",
        amount: 500000
      };
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/accounts/topup", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const text = await res.text();
        renderResponse(res.status, res.statusText, "account-topup", text, "topup");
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
      } catch (err) {
        renderResponse(0, "Network Error", "-", String(err), "transfer");
      }
    }

    async function loadLedgerEntries() {
      document.getElementById("httpStatus").textContent = "...";
      try {
        const res = await fetch("/v1/entries");
        const text = await res.text();
        renderResponse(res.status, res.statusText, "direct-ledger", text, "entries");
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
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, ledgerURL+"/v1/entries", nil)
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
