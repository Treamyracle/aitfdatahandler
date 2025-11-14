package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Struct ini HARUS cocok dengan format JSON yang dikirim Python
type QAData struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Ini adalah fungsi utama yang akan dijalankan Vercel
func Handler(w http.ResponseWriter, r *http.Request) {
	// 1. Hanya izinkan metode POST
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	// 2. Ambil DATABASE_URL dari Environment Variables Vercel
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Println("DATABASE_URL tidak diset")
		http.Error(w, "Konfigurasi server error", http.StatusInternalServerError)
		return
	}

	// 3. Koneksi ke Neon DB
	// Kita buat pool baru setiap request; di lingkungan serverless ini aman
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Printf("Gagal koneksi ke database: %v\n", err)
		http.Error(w, "Gagal koneksi database", http.StatusInternalServerError)
		return
	}
	defer pool.Close() // Tutup koneksi setelah selesai

	// 4. Decode JSON body yang masuk
	var data []QAData
	err = json.NewDecoder(r.Body).Decode(&data)
	if err != nil {
		http.Error(w, "Format JSON tidak valid", http.StatusBadRequest)
		return
	}

	if len(data) == 0 {
		http.Error(w, "Tidak ada data untuk diproses", http.StatusBadRequest)
		return
	}

	// 5. Masukkan data ke Database (Secara efisien)
	// Kita gunakan 'CopyFrom' untuk batch insert, ini JAUH lebih cepat
	// daripada 1000x loop INSERT.

	// Siapkan data untuk CopyFrom
	rows := make([][]interface{}, len(data))
	for i, item := range data {
		rows[i] = []interface{}{item.Question, item.Answer}
	}

	// Jalankan batch insert
	copyCount, err := pool.CopyFrom(
		ctx,
		pgx.Identifier{"synthetic_data"}, // Nama tabel
		[]string{"question", "answer"},   // Nama kolom
		pgx.CopyFromRows(rows),           // Sumber data
	)

	if err != nil {
		log.Printf("Gagal batch insert: %v\n", err)
		http.Error(w, "Gagal menyimpan data", http.StatusInternalServerError)
		return
	}

	// 6. Kirim respons sukses
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated) // 201 Created
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "Data berhasil disimpan",
		"rows_written": copyCount,
	})

	fmt.Printf("Berhasil menyimpan %d baris data.\n", copyCount)
}
