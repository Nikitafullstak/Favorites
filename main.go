package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Bookmark struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Tags      string    `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
}

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite", "./bookmarks.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Создание таблицы
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS bookmarks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		url TEXT UNIQUE NOT NULL,
		tags TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		log.Fatal(err)
	}

	// Маршруты
	http.HandleFunc("/", homePage)
	http.HandleFunc("/add", addBookmark)
	http.HandleFunc("/search", searchBookmarks)
	http.HandleFunc("/remove", removeBookmark)

	log.Println("Сервер запущен на http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// Главная страница с HTML интерфейсом
func homePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, homeHTML)
}

// Добавление закладки
func addBookmark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.ParseForm()
	title := r.FormValue("title")
	url := r.FormValue("url")
	tags := r.FormValue("tags")

	if title == "" || url == "" {
		http.Error(w, "Title and URL are required", http.StatusBadRequest)
		return
	}

	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		http.Error(w, "URL must start with http:// or https://", http.StatusBadRequest)
		return
	}

	_, err := db.Exec("INSERT INTO bookmarks (title, url, tags) VALUES (?, ?, ?)",
		title, url, tags)

	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			http.Error(w, "URL already exists", http.StatusConflict)
			return
		}
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	fmt.Fprintf(w, "Bookmark added")
}

// Поиск закладок
func searchBookmarks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	tag := r.URL.Query().Get("tag")
	var rows *sql.Rows
	var err error

	if tag == "" {
		rows, err = db.Query("SELECT id, title, url, tags, created_at FROM bookmarks ORDER BY created_at DESC")
	} else {
		rows, err = db.Query(`
			SELECT id, title, url, tags, created_at 
			FROM bookmarks 
			WHERE tags LIKE ? OR tags LIKE ? OR tags LIKE ? OR tags = ?`,
			tag+",%", "%,"+tag+",%", "%,"+tag, tag)
	}

	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var bookmarks []Bookmark
	for rows.Next() {
		var b Bookmark
		err := rows.Scan(&b.ID, &b.Title, &b.URL, &b.Tags, &b.CreatedAt)
		if err != nil {
			continue
		}
		bookmarks = append(bookmarks, b)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(bookmarks)
}

// Удаление закладки
func removeBookmark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "ID required", http.StatusBadRequest)
		return
	}

	result, err := db.Exec("DELETE FROM bookmarks WHERE id = ?", id)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		http.Error(w, "Bookmark not found", http.StatusNotFound)
		return
	}

	fmt.Fprintf(w, "Bookmark deleted")
}

const homeHTML = `
<!DOCTYPE html>
<html>
<head>
    <title>Bookmark Manager</title>
    <meta charset="UTF-8">
    <style>
        body { font-family: Arial; max-width: 800px; margin: 0 auto; padding: 20px; }
        input, button { margin: 5px; padding: 8px; }
        .bookmark { border: 1px solid #ccc; margin: 10px 0; padding: 10px; border-radius: 5px; }
        button { background: #007bff; color: white; border: none; cursor: pointer; }
        .delete { background: #dc3545; }
        input { width: 100%; }
    </style>
</head>
<body>
    <h1>Bookmark Manager</h1>
    
    <h3>Add Bookmark</h3>
    <form id="addForm">
        <input type="text" id="title" placeholder="Title" required><br>
        <input type="text" id="url" placeholder="URL (http:// or https://)" required><br>
        <input type="text" id="tags" placeholder="Tags (comma separated)"><br>
        <button type="submit">Add Bookmark</button>
    </form>
    
    <hr>
    
    <h3>Search by Tag</h3>
    <input type="text" id="searchTag" placeholder="Enter tag">
    <button onclick="searchBookmarks()">Search</button>
    <button onclick="loadAll()">Show All</button>
    
    <h3>Bookmarks</h3>
    <div id="results"></div>
    
    <script>
        async function addBookmark(title, url, tags) {
            const formData = new FormData();
            formData.append('title', title);
            formData.append('url', url);
            formData.append('tags', tags);
            
            const response = await fetch('/add', { method: 'POST', body: formData });
            if (response.ok) {
                alert('Bookmark added!');
                loadAll();
                document.getElementById('addForm').reset();
            } else {
                const error = await response.text();
                alert('Error: ' + error);
            }
        }
        
        async function searchBookmarks() {
            const tag = document.getElementById('searchTag').value;
            if (!tag) {
                alert('Enter a tag');
                return;
            }
            const response = await fetch('/search?tag=' + encodeURIComponent(tag));
            const bookmarks = await response.json();
            displayBookmarks(bookmarks);
        }
        
        async function loadAll() {
            const response = await fetch('/search?tag=');
            const bookmarks = await response.json();
            displayBookmarks(bookmarks);
        }
        
        async function deleteBookmark(id) {
            if (confirm('Delete this bookmark?')) {
                await fetch('/remove?id=' + id, { method: 'DELETE' });
                loadAll();
            }
        }
        
        function displayBookmarks(bookmarks) {
            const container = document.getElementById('results');
            if (!bookmarks.length) {
                container.innerHTML = '<p>No bookmarks found</p>';
                return;
            }
            
            let html = '';
            for (let i = 0; i < bookmarks.length; i++) {
                const b = bookmarks[i];
                html += '<div class="bookmark">';
                html += '<strong>' + escapeHtml(b.title) + '</strong><br>';
                html += '<a href="' + escapeHtml(b.url) + '" target="_blank">' + escapeHtml(b.url) + '</a><br>';
                html += '<small>Tags: ' + escapeHtml(b.tags || 'none') + '</small><br>';
                html += '<small>Added: ' + new Date(b.created_at).toLocaleString() + '</small><br>';
                html += '<button class="delete" onclick="deleteBookmark(' + b.id + ')">Delete</button>';
                html += '</div>';
            }
            container.innerHTML = html;
        }
        
        function escapeHtml(text) {
            const div = document.createElement('div');
            div.textContent = text;
            return div.innerHTML;
        }
        
        document.getElementById('addForm').addEventListener('submit', (e) => {
            e.preventDefault();
            const title = document.getElementById('title').value;
            const url = document.getElementById('url').value;
            const tags = document.getElementById('tags').value;
            addBookmark(title, url, tags);
        });
        
        loadAll();
    </script>
</body>
</html>`