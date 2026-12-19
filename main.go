package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"html/template"
	"log"
	"math/big"
	_ "modernc.org/sqlite"
	"net/http"
	"os/exec"
	"sync"
	"time"
	"unicode/utf8"
	"encoding/json"
	"net/url"
	"strings"
)
const turnstileSecret = "YOUR_TURNSTILE_KEY_GOES_HERE"

func verifyTurnstile(token string) bool {
	if token == "" {
		return false
	}

	resp, err := http.PostForm("https://challenges.cloudflare.com/turnstile/v0/siteverify", url.Values{
		"secret":   {turnstileSecret},
		"response": {token},
	})
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	var result struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false
	}
	return result.Success
}

func loginForm(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "signin.html")
	}
func verifyHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
		}
		if !verifyTurnstile(r.FormValue("cf-turnstile-response")) {
		http.Error(w, "Captcha verification failed! Please try again.", http.StatusBadRequest)
		return
	}

	name := r.FormValue("username")
	password := r.FormValue("password")

	var savedHash string
	err := readDB.QueryRow("SELECT password_hash FROM users WHERE username = ?", name).Scan(&savedHash)
	if err == sql.ErrNoRows {
		http.Error(w, "User not found in database! consider signing up on /SignUp to continue", http.StatusUnauthorized)
		return
	} else if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(savedHash), []byte(password))
	if err != nil {
		http.Error(w, "Wrong password or username", http.StatusUnauthorized)
		return
	}

	fmt.Fprintf(w, "Verified! Welcome back %s. Your password matched the stored hash.", name)
}

var (
	writeDB *sql.DB
	readDB  *sql.DB
)

func initDB() {
	var err error
	dsn := "users.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(300000)&_pragma=synchronous(NORMAL)"

	// 1. Writer pool: strictly 1 connection so writes serialize without SQLITE_BUSY
	writeDB, err = sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatal(err)
	}
	writeDB.SetMaxOpenConns(1)

	// 2. Reader pool: multiple concurrent connections for SELECT queries in WAL mode
	readDB, err = sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatal(err)
	}
	readDB.SetMaxOpenConns(8)
	readDB.SetMaxIdleConns(8)

	createTableSQL := `CREATE TABLE IF NOT EXISTS users (
		username TEXT PRIMARY KEY,
		password_hash TEXT NOT NULL,
		name TEXT,
		email TEXT,
		PhoneNumber TEXT UNIQUE NOT NULL
	);`
	if _, err := writeDB.Exec(createTableSQL); err != nil {
		log.Fatal(err)
	}
}

func SignUp(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "signup.html")
}
func result(w http.ResponseWriter, r *http.Request) {
if !verifyTurnstile(r.FormValue("cf-turnstile-response")) {
		http.Error(w, "Captcha verification failed! Please try again.", http.StatusBadRequest)
		return
		}
	username := r.FormValue("username")
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.TrimSpace(r.FormValue("email"))
	PhoneNumber := strings.TrimSpace(r.FormValue("mobile-number"))
	password := strings.TrimSpace(r.FormValue("password"))
	cfmpassword := strings.TrimSpace(r.FormValue("confirm-password"))
	nusername := utf8.RuneCountInString(username)
	npassword := utf8.RuneCountInString(password)
	nphonenumber := utf8.RuneCountInString(PhoneNumber)
	if nphonenumber != 10 {
		fmt.Fprintf(w, "Sorry! only indian phone numbers are accepted")
		return
	}
	for i := 0; i < len(PhoneNumber); i++ {
		if PhoneNumber[i] < '0' || PhoneNumber[i] > '9' {
			fmt.Fprintf(w, "sorry, Only Indian number is accepted!")
			return
		}
	}
	if nusername < 4 {
		fmt.Fprintf(w, "Username too short")
		return
	}
	if npassword < 8 {
		fmt.Fprintf(w, "Password too short")
		return
	}
	if password != cfmpassword {
		fmt.Fprintf(w, "sorry but both passwords doesnt match")
		return
	}
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintf(w, "error storing the password securely! deleted the password from our server no need to get upset!")
		return
	}
	_, err = writeDB.Exec("INSERT INTO users (username, password_hash,name,email,PhoneNumber) VALUES (?, ?, ?,?,?)", username, string(hashedBytes), name, email, PhoneNumber)
	if err != nil {
		http.Error(w, "User already exists or DB error", http.StatusConflict)
		return
	} else {
		fmt.Fprintf(w, "Welcome %s\n", name)
		fmt.Fprintf(w, "password Saved successfully!")
	}
}

type ResetSession struct {
	Username  string
	OTP       string
	ExpiresAt time.Time
	Attempts  int
	LastSentAt time.Time
}

var (
	resetSessions = make(map[string]ResetSession)
	resetMu       sync.Mutex
)

func GenerateOtp() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}
func ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.ServeFile(w, r, "ForgotPassword.html")
		return
	}
		if !verifyTurnstile(r.FormValue("cf-turnstile-response")) {
		http.Error(w, "Captcha verification failed! Please try again.", http.StatusBadRequest)
		return
	}

	phone := r.FormValue("recPhoneNumber")
	var username string
	query := `SELECT username FROM users WHERE PhoneNumber = ?`
	err := readDB.QueryRow(query, phone).Scan(&username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fmt.Fprintf(w, "Sorry no users found")
		} else {
			fmt.Fprintf(w, "error unknown! Wanna take one more try?")
		}
		return
	}
resetMu.Lock()
if existing , exists :=resetSessions[phone]; exists {
    if time.Since(existing.LastSentAt) < 60*time.Second {
    resetMu.Unlock()
        http.Error(w, "please wait 60 seconds before requesting another OTP",http.StatusTooManyRequests)
    return
    }
}
resetMu.Unlock()
	otp, err := GenerateOtp()
	if err != nil {
		http.Error(w, "Error Generating Otp", http.StatusInternalServerError)
		return
	}
	

	resetMu.Lock()
	resetSessions[phone] = ResetSession{
		Username:  username,
		OTP:       otp,
		ExpiresAt: time.Now().Add(5 * time.Minute),
		LastSentAt: time.Now(),
	}
	resetMu.Unlock()

	msg := fmt.Sprintf("Hi OTP:%s (valid for 5 mins)", otp)
	cmd := exec.Command("termux-sms-send", "-s", "0", "-n", phone, msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send SMS: %s", string(out)), http.StatusInternalServerError)
		return
	}

	tmpl, err := template.ParseFiles("Verify.html")
	if err != nil {
		http.Error(w, "Template error", http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, phone)
}

func ConfirmReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/ResetPassword", http.StatusSeeOther)
		return
	}
	if !verifyTurnstile(r.FormValue("cf-turnstile-response")) {
		http.Error(w, "Captcha verification failed! Please try again.", http.StatusBadRequest)
		return
		}

	phone := r.FormValue("phone")
	enteredOTP := r.FormValue("otp")
	newPassword := r.FormValue("new_password")

	if utf8.RuneCountInString(newPassword) < 8 {
		http.Error(w, "Password must be at least 8 characters", http.StatusBadRequest)
		return
	}

	resetMu.Lock()
	session, exists := resetSessions[phone]
	if !exists {
	    resetMu.Unlock()
	    http.Error(w,"No active sessions found",http.StatusUnauthorized)
	    return
	}
	  if time.Now().After(session.ExpiresAt) {
	      delete(resetSessions, phone)
	      resetMu.Unlock()
	      http.Error(w,"OTP expired or invalid",http.StatusUnauthorized)
	      return
	  } 
	  if session.OTP != enteredOTP {
		session.Attempts++
		if session.Attempts >= 3 {
			http.Error(w, "Sorry session has been cleared! Try again!(you made 3 wrong attempts which led to this)",http.StatusUnauthorized)
			delete(resetSessions, phone)
			resetMu.Unlock()
			return
		} else {
			resetSessions[phone] = session
		}
		resetMu.Unlock()
		http.Error(w, "Invalid or expired OTP!", http.StatusUnauthorized)

		return
	}
	delete(resetSessions, phone)
	resetMu.Unlock()

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Error hashing password", http.StatusInternalServerError)
		return
	}

	_, err = writeDB.Exec(`UPDATE users SET password_hash = ? WHERE username = ?`, string(hashedBytes), session.Username)
	if err != nil {
		http.Error(w, "Database update failed", http.StatusInternalServerError)
		return
	}

	fmt.Fprintf(w, "Password updated for %s! Go to /login to sign in.", session.Username)
}
func cleanExpiredSessions() {
    ticker :=time.NewTicker(5*time.Minute)
    defer ticker.Stop() 
    for now := range ticker.C {
        resetMu.Lock()
    for phone,session := range resetSessions {
        if now.After(session.ExpiresAt) {
            delete(resetSessions,phone)
        }
    }
    
    resetMu.Unlock()
    }
}
func aboutDev(w http.ResponseWriter, r *http.Request) {
    http.ServeFile(w,r,"about.html")
}
func main() {
	initDB()
	go cleanExpiredSessions()
	defer writeDB.Close()
	defer readDB.Close()
	http.HandleFunc("/SignUp", SignUp)
	http.HandleFunc("/result", result)
	http.HandleFunc("/", loginForm)
	http.HandleFunc("/verify", verifyHandler)
	http.HandleFunc("/ResetPassword", ResetPassword)
	http.HandleFunc("/ConfirmReset", ConfirmReset)
	http.HandleFunc("/about",aboutDev)
	fmt.Println("online")
	http.ListenAndServe(":8080", nil)
}
