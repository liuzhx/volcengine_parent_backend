package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	mrand "math/rand"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"protocols"
	"protocols/config"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/golang/glog"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite"
)

type ttsRequest struct {
	Text      string  `json:"text"`
	VoiceType string  `json:"voice_type"`
	Speed     float64 `json:"speed"`
	Pitch     float64 `json:"pitch"`
	Volume    float64 `json:"volume"`
	Encoding  string  `json:"encoding"`
}

type user struct {
	Email         string `json:"email"`
	Nickname      string `json:"nickname"`
	PasswordHash  string `json:"password_hash"`
	Salt          string `json:"salt"`
	Paid          bool   `json:"paid"`
	CloneVoiceID  string `json:"clone_voice_id"`
	BalanceCents  int    `json:"balance_cents"`
	ConsumedChars int    `json:"consumed_chars"`
	ConsumedCents int    `json:"consumed_cents"`
	PaidUntil     int64  `json:"paid_until"`
	AutoRenew     bool   `json:"auto_renew"`
	VipQuotaLeft  int    `json:"vip_quota_left"`
	LastRenewTs   int64  `json:"last_renew_ts"`
}

var (
	usersMu    sync.Mutex
	sessionsMu sync.Mutex
	sessions   = map[string]string{} // sessionToken -> email
	db         *sql.DB
)

type order struct {
	OrderID    string `json:"order_id"`
	Email      string `json:"email"`
	Provider   string `json:"provider"`
	OutTradeNo string `json:"out_trade_no"`
	Amount     int    `json:"amount"`
	Plan       string `json:"plan"`
	Status     string `json:"status"`
	CodeURL    string `json:"code_url"`
	CreatedAt  int64  `json:"created_at"`
	PaidAt     int64  `json:"paid_at"`
}

func readOrders() ([]order, error) {
	rows, err := db.Query("SELECT order_id,email,provider,out_trade_no,amount,plan,status,code_url,created_at,paid_at FROM orders ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []order
	for rows.Next() {
		var o order
		if err := rows.Scan(&o.OrderID, &o.Email, &o.Provider, &o.OutTradeNo, &o.Amount, &o.Plan, &o.Status, &o.CodeURL, &o.CreatedAt, &o.PaidAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func writeOrders(osl []order) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO orders(order_id,email,provider,out_trade_no,amount,plan,status,code_url,created_at,paid_at) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(order_id) DO UPDATE SET email=excluded.email,provider=excluded.provider,out_trade_no=excluded.out_trade_no,amount=excluded.amount,plan=excluded.plan,status=excluded.status,code_url=excluded.code_url,created_at=excluded.created_at,paid_at=excluded.paid_at")
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, o := range osl {
		if _, err := stmt.Exec(o.OrderID, o.Email, o.Provider, o.OutTradeNo, o.Amount, o.Plan, o.Status, o.CodeURL, o.CreatedAt, o.PaidAt); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func hashPassword(pwd, salt string) string {
	h := sha256.Sum256([]byte(salt + pwd))
	return hex.EncodeToString(h[:])
}

func readUsers() ([]user, error) {
	rows, err := db.Query("SELECT email,password_hash,salt,paid,clone_voice_id,balance_cents,consumed_chars,consumed_cents,COALESCE(nickname,''),COALESCE(paid_until,0),COALESCE(auto_renew,0),COALESCE(vip_quota_left,0),COALESCE(last_renew_ts,0) FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []user
	for rows.Next() {
		var u user
		var paidInt int
		var autoRenewInt int
		if err := rows.Scan(&u.Email, &u.PasswordHash, &u.Salt, &paidInt, &u.CloneVoiceID, &u.BalanceCents, &u.ConsumedChars, &u.ConsumedCents, &u.Nickname, &u.PaidUntil, &autoRenewInt, &u.VipQuotaLeft, &u.LastRenewTs); err != nil {
			return nil, err
		}
		u.Paid = paidInt != 0
		u.AutoRenew = autoRenewInt != 0
		out = append(out, u)
	}
	return out, nil
}

func writeUsers(us []user) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO users(email,password_hash,salt,paid,clone_voice_id,balance_cents,consumed_chars,consumed_cents,nickname,paid_until,auto_renew,vip_quota_left,last_renew_ts) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(email) DO UPDATE SET password_hash=excluded.password_hash,salt=excluded.salt,paid=excluded.paid,clone_voice_id=excluded.clone_voice_id,balance_cents=excluded.balance_cents,consumed_chars=excluded.consumed_chars,consumed_cents=excluded.consumed_cents,nickname=excluded.nickname,paid_until=excluded.paid_until,auto_renew=excluded.auto_renew,vip_quota_left=excluded.vip_quota_left,last_renew_ts=excluded.last_renew_ts")
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, u := range us {
		paidInt := 0
		if u.Paid {
			paidInt = 1
		}
		autoRenewInt := 0
		if u.AutoRenew {
			autoRenewInt = 1
		}
		if _, err := stmt.Exec(u.Email, u.PasswordHash, u.Salt, paidInt, u.CloneVoiceID, u.BalanceCents, u.ConsumedChars, u.ConsumedCents, u.Nickname, u.PaidUntil, autoRenewInt, u.VipQuotaLeft, u.LastRenewTs); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func parsePrivateKey(path string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bl, _ := pem.Decode(b)
	if bl == nil {
		return nil, fmt.Errorf("invalid pem")
	}
	k, err := x509.ParsePKCS8PrivateKey(bl.Bytes)
	if err == nil {
		if v, ok := k.(*rsa.PrivateKey); ok {
			return v, nil
		}
	}
	k2, err := x509.ParsePKCS1PrivateKey(bl.Bytes)
	if err != nil {
		return nil, err
	}
	return k2, nil
}

func wechatAuthorization(method, uri string, body []byte, mchid, serial string, key *rsa.PrivateKey) (string, error) {
	ts := fmt.Sprintf("%d", time.Now().Unix())
	nonce := genToken()
	msg := method + "\n" + uri + "\n" + ts + "\n" + nonce + "\n" + string(body) + "\n"
	h := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	auth := fmt.Sprintf("WECHATPAY2-SHA256-RSA2048 mchid=\"%s\",nonce_str=\"%s\",timestamp=\"%s\",serial_no=\"%s\",signature=\"%s\"", mchid, nonce, ts, serial, base64.StdEncoding.EncodeToString(sig))
	return auth, nil
}

func findUser(us []user, email string) (int, *user) {
	for i := range us {
		if strings.EqualFold(us[i].Email, email) {
			return i, &us[i]
		}
	}
	return -1, nil
}

func genToken() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func currentUser(r *http.Request) *user {
	c, err := r.Cookie("session")
	if err != nil || c.Value == "" {
		return nil
	}
	sessionsMu.Lock()
	email := sessions[c.Value]
	sessionsMu.Unlock()
	if email == "" {
		return nil
	}
	usersMu.Lock()
	defer usersMu.Unlock()
	us, err := readUsers()
	if err != nil {
		return nil
	}
	_, u := findUser(us, email)
	if u != nil && u.PaidUntil > 0 {
		if time.Now().Unix() < u.PaidUntil {
			u.Paid = true
		} else {
			u.Paid = false
		}
	}
	return u
}

func requireAuth(w http.ResponseWriter, r *http.Request) *user {
	u := currentUser(r)
	if u == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return nil
	}
	return u
}

func registerHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email, Password, Nickname string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Email == "" || in.Password == "" || in.Nickname == "" {
			http.Error(w, "email/password/nickname required", http.StatusBadRequest)
			return
		}
		if !validNickname(strings.TrimSpace(in.Nickname)) {
			http.Error(w, "invalid nickname", http.StatusBadRequest)
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		us, err := readUsers()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, existing := findUser(us, in.Email); existing != nil {
			http.Error(w, "email exists", http.StatusConflict)
			return
		}
		salt := genToken()
		u := user{Email: in.Email, Nickname: in.Nickname, Salt: salt, PasswordHash: hashPassword(in.Password, salt), Paid: false, CloneVoiceID: ""}
		us = append(us, u)
		if err := writeUsers(us); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tok := genToken()
		sessionsMu.Lock()
		sessions[tok] = u.Email
		sessionsMu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "session", Value: tok, Path: "/", HttpOnly: true})
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}
}

func loginHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Email, Password string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Email == "" || in.Password == "" {
			http.Error(w, "email/password required", http.StatusBadRequest)
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		us, err := readUsers()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx, u := findUser(us, in.Email)
		if u == nil {
			http.Error(w, "not found", http.StatusUnauthorized)
			return
		}
		if u.PasswordHash != hashPassword(in.Password, u.Salt) {
			http.Error(w, "invalid password", http.StatusUnauthorized)
			return
		}
		tok := genToken()
		sessionsMu.Lock()
		sessions[tok] = us[idx].Email
		sessionsMu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "session", Value: tok, Path: "/", HttpOnly: true})
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}
}

func meHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cu := requireAuth(w, r)
		if cu == nil {
			return
		}
		usersMu.Lock()
		us, _ := readUsers()
		idx, u := findUser(us, cu.Email)
		if u == nil {
			usersMu.Unlock()
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		now := time.Now().Unix()
		if u.PaidUntil > 0 {
			u.Paid = now < u.PaidUntil
		}
		if u.AutoRenew && u.PaidUntil > 0 {
			daysLeft := (u.PaidUntil - now) / 86400
			if daysLeft <= 3 && u.LastRenewTs < u.PaidUntil && u.BalanceCents >= 990 {
				prev := u.PaidUntil
				u.BalanceCents -= 990
				u.PaidUntil = prev + 30*86400
				u.VipQuotaLeft += 50000
				u.LastRenewTs = u.PaidUntil
				us[idx] = *u
				_ = writeUsers(us)
			}
		}
		out, _ := json.Marshal(map[string]any{"email": u.Email, "nickname": u.Nickname, "paid": u.Paid, "paid_until": u.PaidUntil, "auto_renew": u.AutoRenew, "vip_quota_left": u.VipQuotaLeft, "clone_voice_id": u.CloneVoiceID, "balance_cents": u.BalanceCents, "consumed_chars": u.ConsumedChars, "consumed_cents": u.ConsumedCents, "renew_notice": (u.PaidUntil-now)/86400 <= 3 && (u.PaidUntil-now) > 0})
		usersMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

var nickRE = regexp.MustCompile(`^[\p{Han}A-Za-z0-9]{2,20}$`)

func validNickname(s string) bool {
	r := []rune(strings.TrimSpace(s))
	if len(r) < 2 || len(r) > 20 {
		return false
	}
	return nickRE.MatchString(string(r))
}

func updateNicknameHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		var in struct{ Nickname string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Nickname) == "" {
			http.Error(w, "nickname required", http.StatusBadRequest)
			return
		}
		if !validNickname(strings.TrimSpace(in.Nickname)) {
			http.Error(w, "invalid nickname", http.StatusBadRequest)
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		us, err := readUsers()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx, cu := findUser(us, u.Email)
		if cu == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		us[idx].Nickname = strings.TrimSpace(in.Nickname)
		if err := writeUsers(us); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}
}

func samplesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		typ := r.URL.Query().Get("type")
		b, err := os.ReadFile("config/samples.json")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var m map[string][]string
		if err := json.Unmarshal(b, &m); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		arr := m[typ]
		if len(arr) == 0 {
			http.Error(w, "no samples", http.StatusNotFound)
			return
		}
		mrand.Seed(time.Now().UnixNano())
		pick := arr[mrand.Intn(len(arr))]
		w.Header().Set("Content-Type", "application/json")
		out, _ := json.Marshal(map[string]string{"text": pick})
		w.Write(out)
	}
}

func subscriptionCancelHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		us, err := readUsers()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx, cu := findUser(us, u.Email)
		if cu == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		us[idx].AutoRenew = false
		if err := writeUsers(us); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}
}

func logoutHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		if err == nil && c.Value != "" {
			sessionsMu.Lock()
			delete(sessions, c.Value)
			sessionsMu.Unlock()
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", HttpOnly: true, MaxAge: -1, Expires: time.Unix(0, 0)})
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}
}

func createOrderHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		if cfg.WechatMchID == "" || cfg.WechatAppID == "" || cfg.WechatSerial == "" || cfg.WechatPrivateKeyPath == "" || cfg.WechatNotifyURL == "" {
			http.Error(w, "wechat config required", http.StatusInternalServerError)
			return
		}
		priv, err := parsePrivateKey(cfg.WechatPrivateKeyPath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		orderID := uuid.New().String()
		outTradeNo := orderID
		amount := 100
		var in struct {
			Plan   string `json:"plan"`
			Amount int    `json:"amount"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if strings.EqualFold(in.Plan, "monthly") {
			amount = 990
		} else if strings.EqualFold(in.Plan, "topup") && in.Amount > 0 {
			amount = in.Amount
		}
		body := map[string]any{
			"appid":        cfg.WechatAppID,
			"mchid":        cfg.WechatMchID,
			"description":  "语音复刻付费",
			"out_trade_no": outTradeNo,
			"notify_url":   cfg.WechatNotifyURL,
			"amount":       map[string]any{"total": amount, "currency": "CNY"},
		}
		b, _ := json.Marshal(body)
		uri := "/v3/pay/transactions/native"
		auth, err := wechatAuthorization("POST", uri, b, cfg.WechatMchID, cfg.WechatSerial, priv)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		req, _ := http.NewRequest("POST", "https://api.mch.weixin.qq.com"+uri, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", auth)
		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		buf := new(bytes.Buffer)
		io.Copy(buf, resp.Body)
		if resp.StatusCode/100 != 2 {
			http.Error(w, buf.String(), resp.StatusCode)
			return
		}
		var out struct {
			CodeURL string `json:"code_url"`
		}
		json.Unmarshal(buf.Bytes(), &out)
		usersMu.Lock()
		osl, _ := readOrders()
		osl = append(osl, order{OrderID: orderID, Email: u.Email, Provider: "wechat", OutTradeNo: outTradeNo, Amount: amount, Plan: strings.ToLower(in.Plan), Status: "pending", CodeURL: out.CodeURL, CreatedAt: time.Now().Unix()})
		_ = writeOrders(osl)
		usersMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		respBody, _ := json.Marshal(map[string]any{
			"order_id":     orderID,
			"out_trade_no": outTradeNo,
			"code_url":     out.CodeURL,
		})
		w.Write(respBody)
	}
}

func orderStatusHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		id := r.URL.Query().Get("order_id")
		if id == "" {
			http.Error(w, "order_id required", http.StatusBadRequest)
			return
		}
		usersMu.Lock()
		osl, err := readOrders()
		if err != nil {
			usersMu.Unlock()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx := -1
		for i := range osl {
			if osl[i].OrderID == id && strings.EqualFold(osl[i].Email, u.Email) {
				idx = i
				break
			}
		}
		if idx < 0 {
			usersMu.Unlock()
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		cur := osl[idx]
		if cur.Status == "paid" {
			usersMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"status":"paid"}`))
			return
		}
		usersMu.Unlock()
		if cfg.WechatMchID == "" || cfg.WechatSerial == "" || cfg.WechatPrivateKeyPath == "" {
			http.Error(w, "wechat config required", http.StatusInternalServerError)
			return
		}
		priv, err := parsePrivateKey(cfg.WechatPrivateKeyPath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		uri := fmt.Sprintf("/v3/pay/transactions/out-trade-no/%s?mchid=%s", cur.OutTradeNo, cfg.WechatMchID)
		auth, err := wechatAuthorization("GET", uri, []byte(""), cfg.WechatMchID, cfg.WechatSerial, priv)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		req, _ := http.NewRequest("GET", "https://api.mch.weixin.qq.com"+uri, nil)
		req.Header.Set("Authorization", auth)
		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		buf := new(bytes.Buffer)
		io.Copy(buf, resp.Body)
		if resp.StatusCode/100 != 2 {
			http.Error(w, buf.String(), resp.StatusCode)
			return
		}
		var qr struct {
			TradeState string `json:"trade_state"`
		}
		json.Unmarshal(buf.Bytes(), &qr)
		if qr.TradeState == "SUCCESS" {
			usersMu.Lock()
			osl, _ = readOrders()
			for i := range osl {
				if osl[i].OrderID == id {
					osl[i].Status = "paid"
					osl[i].PaidAt = time.Now().Unix()
					break
				}
			}
			_ = writeOrders(osl)
			us, _ := readUsers()
			for i := range us {
				if strings.EqualFold(us[i].Email, u.Email) {
					if strings.EqualFold(cur.Plan, "monthly") {
						now := time.Now().Unix()
						base := now
						if us[i].PaidUntil > now {
							base = us[i].PaidUntil
						}
						us[i].PaidUntil = base + 30*86400
						us[i].AutoRenew = true
						us[i].VipQuotaLeft += 50000
						us[i].Paid = true
					} else {
						us[i].BalanceCents += cur.Amount
					}
					break
				}
			}
			_ = writeUsers(us)
			usersMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"status":"paid"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"pending"}`))
	}
}

func payAndAssignHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		us, err := readUsers()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		idx, cu := findUser(us, u.Email)
		if cu == nil {
			http.Error(w, "not found", http.StatusUnauthorized)
			return
		}
		us[idx].Paid = true
		if us[idx].CloneVoiceID == "" {
			// do not auto-assign; user will choose an "未上传数据" resource later
		}
		if err := writeUsers(us); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out, _ := json.Marshal(map[string]any{"paid": true, "clone_voice_id": us[idx].CloneVoiceID})
		if us[idx].CloneVoiceID == "" {
			w.Header().Set("X-Clone-Assigned", "false")
		} else {
			w.Header().Set("X-Clone-Assigned", "true")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

func ttsHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		var req ttsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		voice := req.VoiceType
		if voice == "" {
			voice = cfg.VoiceType
		}
		glog.Infof("tts request: email=%s voice=%s text_len=%d", u.Email, voice, len([]rune(req.Text)))
		if strings.HasPrefix(voice, "S_") {
			if !u.Paid || u.CloneVoiceID == "" || u.CloneVoiceID != voice {
				glog.Infof("tts forbidden: email=%s paid=%v clone=%s want=%s", u.Email, u.Paid, u.CloneVoiceID, voice)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		chars := len([]rune(req.Text))
		unit := cfg.PriceTTSPer10kCents
		if strings.HasPrefix(voice, "S_") {
			unit = cfg.PriceClonePer10kCents
		}
		nowTs := time.Now().Unix()
		vipUse := 0
		if u.PaidUntil > nowTs && u.VipQuotaLeft > 0 {
			if u.VipQuotaLeft >= chars {
				vipUse = chars
			} else {
				vipUse = u.VipQuotaLeft
			}
		}
		paidChars := chars - vipUse
		cost := (paidChars*unit + 9999) / 10000
		if cost <= 0 {
			cost = 0
		}
		if u.BalanceCents < cost {
			glog.Infof("tts payment required: email=%s cost=%d balance=%d vip_use=%d", u.Email, cost, u.BalanceCents, vipUse)
			http.Error(w, fmt.Sprintf("insufficient balance: need %d, have %d", cost, u.BalanceCents), http.StatusPaymentRequired)
			return
		}
		encoding := req.Encoding
		if encoding == "" {
			encoding = cfg.Encoding
		}
		audio, resp, err := doTTSOnce(cfg, voice, encoding, req.Speed, req.Pitch, req.Volume, req.Text)
		if err != nil {
			glog.Errorf("tts backend error: email=%s voice=%s err=%v", u.Email, voice, err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		usersMu.Lock()
		us, _ := readUsers()
		for i := range us {
			if strings.EqualFold(us[i].Email, u.Email) {
				if vipUse > 0 && us[i].VipQuotaLeft > 0 && us[i].PaidUntil > nowTs {
					use := vipUse
					if use > us[i].VipQuotaLeft {
						use = us[i].VipQuotaLeft
					}
					us[i].VipQuotaLeft -= use
				}
				if cost > 0 && us[i].BalanceCents >= cost {
					us[i].BalanceCents -= cost
					us[i].ConsumedCents += cost
				}
				us[i].ConsumedChars += chars
				break
			}
		}
		_ = writeUsers(us)
		usersMu.Unlock()
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Tt-Logid", resp.Header.Get("x-tt-logid"))
		w.Header().Set("X-Chars", fmt.Sprintf("%d", chars))
		w.Header().Set("X-Cost-Cents", fmt.Sprintf("%d", cost))
		_, _ = w.Write(audio)
	}
}

func doTTSOnce(cfg *config.Config, voice, encoding string, speed, pitch, volume float64, text string) ([]byte, *http.Response, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer;"+cfg.AccessToken)
	conn, resp, err := websocket.DefaultDialer.DialContext(context.Background(), cfg.Endpoint, header)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close()
	req := map[string]any{
		"app": map[string]any{
			"appid": cfg.AppID,
			"token": cfg.AccessToken,
			"cluster": func() string {
				if cfg.Cluster != "" {
					return cfg.Cluster
				}
				if len(voice) > 0 && voice[0:2] == "S_" {
					return "volcano_icl"
				}
				return "volcano_tts"
			}(),
		},
		"user": map[string]any{"uid": uuid.New().String()},
		"audio": map[string]any{
			"voice_type": voice,
			"encoding":   encoding,
			"speed_ratio": func() float64 {
				if speed != 0 {
					return speed
				}
				return 1.0
			}(),
			"pitch_ratio": func() float64 {
				if pitch != 0 {
					return pitch
				}
				return 1.0
			}(),
			"volume_ratio": func() float64 {
				if volume != 0 {
					return volume
				}
				return 1.0
			}(),
		},
		"request": map[string]any{
			"reqid":          uuid.New().String(),
			"text":           text,
			"operation":      "submit",
			"with_timestamp": "1",
			"extra_param": func() string {
				b, _ := json.Marshal(map[string]any{"disable_markdown_filter": false})
				return string(b)
			}(),
		},
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	if err := protocols.FullClientRequest(conn, payload); err != nil {
		return nil, nil, err
	}
	var audio []byte
	for {
		msg, err := protocols.ReceiveMessage(conn)
		if err != nil {
			return nil, nil, err
		}
		switch msg.MsgType {
		case protocols.MsgTypeFrontEndResultServer:
		case protocols.MsgTypeAudioOnlyServer:
			audio = append(audio, msg.Payload...)
		default:
			return nil, nil, fmt.Errorf(msg.String())
		}
		if msg.MsgType == protocols.MsgTypeAudioOnlyServer && msg.Sequence < 0 {
			break
		}
	}
	if len(audio) == 0 {
		return nil, nil, fmt.Errorf("audio is empty")
	}
	return audio, resp, nil
}

func splitText(s string, max int) []string {
	rs := []rune(s)
	out := []string{}
	i := 0
	for i < len(rs) {
		j := i + max
		if j > len(rs) {
			j = len(rs)
		}
		out = append(out, string(rs[i:j]))
		i = j
	}
	return out
}

func concatWav(blobs [][]byte) ([]byte, error) {
	if len(blobs) == 0 {
		return nil, fmt.Errorf("no audio")
	}
	var fmtChunk []byte
	var dataAll []byte
	for idx, b := range blobs {
		if len(b) < 44 {
			return nil, fmt.Errorf("invalid wav")
		}
		if string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
			return nil, fmt.Errorf("not wav")
		}
		pos := 12
		var dataChunk []byte
		var fmtFound bool
		for pos+8 <= len(b) {
			id := string(b[pos : pos+4])
			sz := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
			if pos+8+sz > len(b) {
				break
			}
			if id == "fmt " {
				if !fmtFound {
					fmtChunk = b[pos : pos+8+sz]
					fmtFound = true
				}
			} else if id == "data" {
				dataChunk = b[pos+8 : pos+8+sz]
			}
			pos += 8 + sz
		}
		if dataChunk == nil {
			return nil, fmt.Errorf("no data chunk")
		}
		if idx == 0 && !fmtFound {
			return nil, fmt.Errorf("no fmt chunk")
		}
		dataAll = append(dataAll, dataChunk...)
	}
	riff := make([]byte, 12)
	copy(riff[0:4], []byte("RIFF"))
	totalSize := 4 + len(fmtChunk) + 8 + len(dataAll)
	binary.LittleEndian.PutUint32(riff[4:8], uint32(totalSize))
	copy(riff[8:12], []byte("WAVE"))
	dataHdr := make([]byte, 8)
	copy(dataHdr[0:4], []byte("data"))
	binary.LittleEndian.PutUint32(dataHdr[4:8], uint32(len(dataAll)))
	out := bytes.NewBuffer(nil)
	out.Write(riff)
	out.Write(fmtChunk)
	out.Write(dataHdr)
	out.Write(dataAll)
	return out.Bytes(), nil
}

func ttsBatchHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		var req struct {
			Text         string  `json:"text"`
			VoiceType    string  `json:"voice_type"`
			Speed        float64 `json:"speed"`
			Pitch        float64 `json:"pitch"`
			Volume       float64 `json:"volume"`
			Encoding     string  `json:"encoding"`
			SegmentChars int     `json:"segment_chars"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		voice := req.VoiceType
		if voice == "" {
			voice = cfg.VoiceType
		}
		if strings.HasPrefix(voice, "S_") {
			if !u.Paid || u.CloneVoiceID == "" || u.CloneVoiceID != voice {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		enc := req.Encoding
		if enc == "" {
			enc = cfg.Encoding
		}
		seg := req.SegmentChars
		if seg <= 0 || seg > 2000 {
			seg = 800
		}
		chars := len([]rune(req.Text))
		unit := cfg.PriceTTSPer10kCents
		if strings.HasPrefix(voice, "S_") {
			unit = cfg.PriceClonePer10kCents
		}
		cost := (chars*unit + 9999) / 10000
		if u.BalanceCents < cost {
			http.Error(w, fmt.Sprintf("insufficient balance: need %d, have %d", cost, u.BalanceCents), http.StatusPaymentRequired)
			return
		}
		parts := splitText(req.Text, seg)
		audios := make([][]byte, 0, len(parts))
		for _, p := range parts {
			a, _, err := doTTSOnce(cfg, voice, enc, req.Speed, req.Pitch, req.Volume, p)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			audios = append(audios, a)
		}
		merged, err := concatWav(audios)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		usersMu.Lock()
		us, _ := readUsers()
		for i := range us {
			if strings.EqualFold(us[i].Email, u.Email) {
				if us[i].BalanceCents >= cost {
					us[i].BalanceCents -= cost
					us[i].ConsumedChars += chars
					us[i].ConsumedCents += cost
				}
				break
			}
		}
		_ = writeUsers(us)
		usersMu.Unlock()
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Chars", fmt.Sprintf("%d", chars))
		w.Header().Set("X-Cost-Cents", fmt.Sprintf("%d", cost))
		_, _ = w.Write(merged)
	}
}

type uploadResp struct {
	StatusCode int `json:"status_code"`
	BaseResp   any `json:"BaseResp"`
}

func encodeFile(fileHeader *multipart.FileHeader) (string, string, error) {
	f, err := fileHeader.Open()
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, f); err != nil {
		return "", "", err
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	ext := filepath.Ext(fileHeader.Filename)
	if len(ext) > 0 {
		ext = ext[1:]
	}
	if ext == "" {
		ext = "wav"
	}
	return encoded, ext, nil
}

func voiceCloneUploadHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		spk := r.FormValue("speaker_id")
		if spk == "" {
			http.Error(w, "speaker_id required", http.StatusBadRequest)
			return
		}
		if !u.Paid {
			http.Error(w, "payment required", http.StatusPaymentRequired)
			return
		}
		if u.CloneVoiceID == "" {
			rb, err := os.ReadFile("config/clone_resources.json")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var pr struct {
				Resources []struct {
					VoiceID, Status string
				} `json:"resources"`
			}
			if err := json.Unmarshal(rb, &pr); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			allowed := false
			for _, r := range pr.Resources {
				if r.VoiceID == spk && r.Status == "未上传数据" {
					allowed = true
					break
				}
			}
			if !allowed {
				http.Error(w, "invalid resource", http.StatusForbidden)
				return
			}
			usersMu.Lock()
			us, err := readUsers()
			if err != nil {
				usersMu.Unlock()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			// ensure not claimed by other users
			for _, x := range us {
				if x.Email != u.Email && x.CloneVoiceID == spk {
					usersMu.Unlock()
					http.Error(w, "resource claimed", http.StatusForbidden)
					return
				}
			}
			// claim for current user
			for i := range us {
				if strings.EqualFold(us[i].Email, u.Email) {
					us[i].CloneVoiceID = spk
					break
				}
			}
			if err := writeUsers(us); err != nil {
				usersMu.Unlock()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			usersMu.Unlock()
		} else if spk != u.CloneVoiceID {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		lang := r.FormValue("language")
		if lang == "" {
			lang = "0"
		}
		fh, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file required", http.StatusBadRequest)
			return
		}
		fh.Close()
		fileHeader := r.MultipartForm.File["file"][0]
		encoded, format, err := encodeFile(fileHeader)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		langInt := 0
		if lang == "1" {
			langInt = 1
		}
		body := map[string]any{
			"appid":      cfg.AppID,
			"speaker_id": spk,
			"audios": []map[string]any{{
				"audio_bytes":  encoded,
				"audio_format": format,
			}},
			"source":       2,
			"language":     langInt,
			"model_type":   4,
			"extra_params": "{}",
		}
		b, _ := json.Marshal(body)
		rid := cfg.VoiceCloneResourceID
		if rid == "" {
			rid = "seed-icl-2.0"
		}
		glog.Infof("voiceclone upload req appid=%s speaker_id=%s language=%d format=%s bytes=%d rid=%s", cfg.AppID, spk, langInt, format, len(encoded), rid)

		body["param"] = fmt.Sprintf("{\"license\":\"%s\"}", rid)
		b, _ = json.Marshal(body)
		req, _ := http.NewRequest("POST", "https://openspeech.bytedance.com/api/v1/mega_tts/audio/upload", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer;"+cfg.AccessToken)
		rid = cfg.VoiceCloneResourceID
		if rid == "" {
			rid = "seed-icl-2.0"
		}
		req.Header.Set("Resource-Id", rid)
		req.Header.Set("X-Api-Resource-Id", rid)
		client := &http.Client{Timeout: 60 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		buf := new(bytes.Buffer)
		io.Copy(buf, resp.Body)
		logid := resp.Header.Get("x-tt-logid")
		glog.Infof("voiceclone upload upstream status=%d logid=%s body=%s", resp.StatusCode, logid, buf.String())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Upstream-Status", http.StatusText(resp.StatusCode))
		w.Header().Set("X-Upstream-Logid", logid)
		w.Header().Set("X-Used-Resource-Id", rid)
		w.WriteHeader(resp.StatusCode)
		w.Write(buf.Bytes())
	}
}

func voiceCloneStatusHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := requireAuth(w, r)
		if u == nil {
			return
		}
		if !u.Paid || u.CloneVoiceID == "" {
			http.Error(w, "payment required", http.StatusPaymentRequired)
			return
		}
		var payload struct {
			SpeakerID string `json:"speaker_id"`
			Language  int    `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if payload.SpeakerID == "" {
			http.Error(w, "speaker_id required", http.StatusBadRequest)
			return
		}
		if payload.SpeakerID != u.CloneVoiceID {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		body := map[string]any{
			"appid":      cfg.AppID,
			"speaker_id": payload.SpeakerID,
		}
		rid := cfg.VoiceCloneResourceID
		if rid == "" {
			rid = "seed-icl-2.0"
		}
		body["param"] = fmt.Sprintf("{\"license\":\"%s\"}", rid)
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", "https://openspeech.bytedance.com/api/v1/mega_tts/status", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer;"+cfg.AccessToken)
		// reuse rid for headers
		req.Header.Set("Resource-Id", rid)
		req.Header.Set("X-Api-Resource-Id", rid)
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		buf := new(bytes.Buffer)
		io.Copy(buf, resp.Body)
		logid := resp.Header.Get("x-tt-logid")
		glog.Infof("voiceclone status upstream status=%d logid=%s rid=%s speaker=%s body=%s", resp.StatusCode, logid, rid, payload.SpeakerID, buf.String())
		remaining := -1
		if resp.StatusCode/100 == 2 {
			remaining = parseAvailableTrainingTimesFor(buf.Bytes(), payload.SpeakerID)
			glog.Infof("voiceclone status parsed speaker=%s remaining=%d", payload.SpeakerID, remaining)
		}
		if remaining < 0 {
			altRemaining := fetchAvailableTrainingTimesOpenAPI(cfg, payload.SpeakerID)
			glog.Infof("voiceclone status fallback remaining=%d", altRemaining)
			if altRemaining >= 0 {
				remaining = altRemaining
			}
		}
		if remaining >= 0 {
			if _, err := db.Exec("INSERT INTO clone_resources(voice_id,alias,status,expires_at,remaining_uses) VALUES(?,?,?,?,?) ON CONFLICT(voice_id) DO UPDATE SET remaining_uses=excluded.remaining_uses", payload.SpeakerID, "", "", "", remaining); err != nil {
				glog.Errorf("clone_resources update failed speaker=%s err=%v", payload.SpeakerID, err)
			} else {
				glog.Infof("clone_resources updated speaker=%s remaining=%d", payload.SpeakerID, remaining)
			}
		} else {
			glog.Warningf("voiceclone status no remaining parsed for speaker=%s", payload.SpeakerID)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Upstream-Status", http.StatusText(resp.StatusCode))
		w.Header().Set("X-Upstream-Logid", logid)
		w.Header().Set("X-Used-Resource-Id", rid)
		if remaining >= 0 {
			w.Header().Set("X-Parsed-Remaining", fmt.Sprintf("%d", remaining))
		}
		w.WriteHeader(resp.StatusCode)
		w.Write(buf.Bytes())
	}
}

func voicesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if requireAuth(w, r) == nil {
			return
		}
		b, err := os.ReadFile("config/voices.json")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}
}

type cloneResource struct {
	VoiceID       string `json:"voice_id"`
	Alias         string `json:"alias"`
	Status        string `json:"status"`
	ExpiresAt     string `json:"expires_at"`
	RemainingUses int    `json:"remaining_uses"`
}

type aliasItem struct {
	VoiceID string `json:"voice_id"`
	Alias   string `json:"alias"`
}

var aliasMu = struct { /* no comments */
}{}

func cloneResourcesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if requireAuth(w, r) == nil {
			return
		}
		rows, err := db.Query("SELECT voice_id,alias,status,expires_at,remaining_uses FROM clone_resources")
		var payload struct {
			Resources []cloneResource `json:"resources"`
		}
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var cr cloneResource
				rows.Scan(&cr.VoiceID, &cr.Alias, &cr.Status, &cr.ExpiresAt, &cr.RemainingUses)
				payload.Resources = append(payload.Resources, cr)
			}
		}
		if len(payload.Resources) == 0 {
			rb, e2 := os.ReadFile("config/clone_resources.json")
			if e2 == nil {
				var p2 struct {
					Resources []cloneResource `json:"resources"`
				}
				if json.Unmarshal(rb, &p2) == nil {
					payload.Resources = p2.Resources
					for _, cr := range p2.Resources {
						_, _ = db.Exec("INSERT INTO clone_resources(voice_id,alias,status,expires_at,remaining_uses) VALUES(?,?,?,?,?) ON CONFLICT(voice_id) DO UPDATE SET alias=excluded.alias,status=excluded.status,expires_at=excluded.expires_at,remaining_uses=excluded.remaining_uses", cr.VoiceID, cr.Alias, cr.Status, cr.ExpiresAt, cr.RemainingUses)
					}
				}
			}
		}
		ab, err := os.ReadFile("config/speaker_alias.json")
		if err == nil {
			var am struct {
				Aliases []aliasItem `json:"aliases"`
			}
			if json.Unmarshal(ab, &am) == nil {
				mp := map[string]string{}
				for _, a := range am.Aliases {
					mp[a.VoiceID] = a.Alias
				}
				for i := range payload.Resources {
					if v, ok := mp[payload.Resources[i].VoiceID]; ok && v != "" {
						payload.Resources[i].Alias = v
					}
					if payload.Resources[i].Alias == "" {
						payload.Resources[i].Alias = payload.Resources[i].VoiceID
					}
				}
			}
		}
		out, _ := json.Marshal(payload)
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

func getSpeakerAliasHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if requireAuth(w, r) == nil {
			return
		}
		b, err := os.ReadFile("config/speaker_alias.json")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}
}

func postSpeakerAliasHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if requireAuth(w, r) == nil {
			return
		}
		var in aliasItem
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.VoiceID == "" || in.Alias == "" {
			http.Error(w, "voice_id/alias required", http.StatusBadRequest)
			return
		}
		b, err := os.ReadFile("config/speaker_alias.json")
		var am struct {
			Aliases []aliasItem `json:"aliases"`
		}
		if err == nil {
			_ = json.Unmarshal(b, &am)
		}
		found := false
		for i := range am.Aliases {
			if am.Aliases[i].VoiceID == in.VoiceID {
				am.Aliases[i].Alias = in.Alias
				found = true
				break
			}
		}
		if !found {
			am.Aliases = append(am.Aliases, in)
		}
		out, _ := json.Marshal(am)
		if err := os.WriteFile("config/speaker_alias.json", out, 0644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

func parseAvailableTrainingTimesFor(b []byte, target string) int {
	var root map[string]any
	if json.Unmarshal(b, &root) != nil {
		return -1
	}
	toInt := func(v any) (int, bool) {
		switch n := v.(type) {
		case float64:
			return int(n), true
		case int:
			return n, true
		case string:
			if n == "" {
				return -1, false
			}
			var val int
			if _, err := fmt.Sscanf(n, "%d", &val); err == nil {
				return val, true
			}
		}
		return -1, false
	}
	getStr := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k]; ok {
				if s, ok2 := v.(string); ok2 {
					return s
				}
			}
		}
		return ""
	}
	getVal := func(m map[string]any, keys ...string) (int, bool) {
		for _, k := range keys {
			if v, ok := m[k]; ok {
				if x, ok2 := toInt(v); ok2 {
					return x, true
				}
			}
		}
		return -1, false
	}
	var statuses []any
	if res, ok := root["Result"].(map[string]any); ok {
		if st, ok := res["Statuses"].([]any); ok {
			statuses = st
		}
	}
	if len(statuses) == 0 {
		var walk func(any) int
		walk = func(x any) int {
			switch t := x.(type) {
			case map[string]any:
				sid := getStr(t, "SpeakerID", "speaker_id")
				if sid != "" && strings.EqualFold(sid, target) {
					if v, ok := getVal(t, "AvailableTrainingTimes", "available_training_times"); ok {
						return v
					}
				}
				for _, vv := range t {
					r := walk(vv)
					if r >= 0 {
						return r
					}
				}
			case []any:
				for _, it := range t {
					r := walk(it)
					if r >= 0 {
						return r
					}
				}
			}
			return -1
		}
		return walk(root)
	}
	for _, s := range statuses {
		if m, ok := s.(map[string]any); ok {
			sid := getStr(m, "SpeakerID", "speaker_id")
			if sid != "" && strings.EqualFold(sid, target) {
				if v, ok := getVal(m, "AvailableTrainingTimes", "available_training_times"); ok {
					return v
				}
			}
		}
	}
	return -1
}

func fetchAvailableTrainingTimesOpenAPI(cfg *config.Config, speakerID string) int {
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		glog.Warning("openapi ak/sk missing; skip")
		return -1
	}
	service := "speech_saas_prod"
	region := "cn-north-1"
	action := "ListMegaTTSTrainStatus"
	version := "2023-11-07"
	addr := "https://open.volcengineapi.com"
	path := "/"
	q := url.Values{}
	q.Set("Action", action)
	q.Set("Version", version)
	u := addr + path + "?" + q.Encode()
	now := time.Now()
	date := now.UTC().Format("20060102T150405Z")
	authDate := date[:8]
	body := map[string]any{"AppID": cfg.AppID}
	if speakerID != "" {
		body["SpeakerIDs"] = []string{speakerID}
	}
	jb, _ := json.Marshal(body)
	bh := sha256.Sum256(jb)
	payload := hex.EncodeToString(bh[:])
	req, _ := http.NewRequest("POST", u, bytes.NewReader(jb))
	req.Header.Set("X-Date", date)
	req.Header.Set("X-Content-Sha256", payload)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signedHeaders := []string{"host", "x-date", "x-content-sha256", "content-type"}
	headerList := []string{
		"host:" + req.URL.Host,
		"x-date:" + req.Header.Get("X-Date"),
		"x-content-sha256:" + req.Header.Get("X-Content-Sha256"),
		"content-type:" + req.Header.Get("Content-Type"),
	}
	canonicalString := strings.Join([]string{
		req.Method,
		path,
		strings.Replace(q.Encode(), "+", "%20", -1),
		strings.Join(headerList, "\n") + "\n",
		strings.Join(signedHeaders, ";"),
		payload,
	}, "\n")
	ch := sha256.Sum256([]byte(canonicalString))
	hashedCanonical := hex.EncodeToString(ch[:])
	credentialScope := authDate + "/" + region + "/" + service + "/request"
	signString := strings.Join([]string{"HMAC-SHA256", date, credentialScope, hashedCanonical}, "\n")
	kDate := hmac.New(sha256.New, []byte(cfg.SecretAccessKey))
	kDate.Write([]byte(authDate))
	kRegion := hmac.New(sha256.New, kDate.Sum(nil))
	kRegion.Write([]byte(region))
	kService := hmac.New(sha256.New, kRegion.Sum(nil))
	kService.Write([]byte(service))
	kSigning := hmac.New(sha256.New, kService.Sum(nil))
	kSigning.Write([]byte("request"))
	mac := hmac.New(sha256.New, kSigning.Sum(nil))
	mac.Write([]byte(signString))
	signature := hex.EncodeToString(mac.Sum(nil))
	authorization := "HMAC-SHA256 Credential=" + cfg.AccessKeyID + "/" + credentialScope + ", SignedHeaders=" + strings.Join(signedHeaders, ";") + ", Signature=" + signature
	req.Header.Set("Authorization", authorization)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		glog.Warningf("openapi request failed: %v", err)
		return -1
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	io.Copy(buf, resp.Body)
	glog.Infof("openapi status resp code=%d body=%s", resp.StatusCode, buf.String())
	if resp.StatusCode/100 != 2 {
		return -1
	}
	return parseAvailableTrainingTimesFor(buf.Bytes(), speakerID)
}

func main() {
	flag.Set("logtostderr", "true")
	flag.Parse()
	cfg, err := config.Load("config.json")
	if err != nil {
		glog.Exit(err)
	}

	db, err = sql.Open("sqlite", "app.db")
	if err != nil {
		glog.Exit(err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	db.Exec("PRAGMA journal_mode=WAL")
	db.Exec("PRAGMA synchronous=NORMAL")
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS users(email TEXT PRIMARY KEY,password_hash TEXT,salt TEXT,paid INTEGER,clone_voice_id TEXT,balance_cents INTEGER,consumed_chars INTEGER,consumed_cents INTEGER,nickname TEXT,paid_until INTEGER,auto_renew INTEGER,vip_quota_left INTEGER,last_renew_ts INTEGER)")
	if err != nil {
		glog.Exit(err)
	}
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN nickname TEXT")
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN paid_until INTEGER")
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN auto_renew INTEGER")
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN vip_quota_left INTEGER")
	_, _ = db.Exec("ALTER TABLE users ADD COLUMN last_renew_ts INTEGER")
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS orders(order_id TEXT PRIMARY KEY,email TEXT,provider TEXT,out_trade_no TEXT,amount INTEGER,plan TEXT,status TEXT,code_url TEXT,created_at INTEGER,paid_at INTEGER)")
	if err != nil {
		glog.Exit(err)
	}
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS clone_resources(voice_id TEXT PRIMARY KEY,alias TEXT,status TEXT,expires_at TEXT,remaining_uses INTEGER)")
	if err != nil {
		glog.Exit(err)
	}
	var cnt int
	_ = db.QueryRow("SELECT COUNT(1) FROM users").Scan(&cnt)
	if cnt == 0 {
		b, err := os.ReadFile("config/users.json")
		if err == nil {
			var out struct {
				Users []user `json:"users"`
			}
			if json.Unmarshal(b, &out) == nil {
				_ = writeUsers(out.Users)
			}
		}
	}
	_ = db.QueryRow("SELECT COUNT(1) FROM orders").Scan(&cnt)
	if cnt == 0 {
		b, err := os.ReadFile("config/orders.json")
		if err == nil {
			var out struct {
				Orders []order `json:"orders"`
			}
			if json.Unmarshal(b, &out) == nil {
				_ = writeOrders(out.Orders)
			}
		}
	}

	fs := http.FileServer(http.Dir("webserver/static"))
	http.Handle("/", fs)
	http.HandleFunc("/api/register", registerHandler())
	http.HandleFunc("/api/login", loginHandler())
	http.HandleFunc("/api/me", meHandler())
	http.HandleFunc("/api/pay", payAndAssignHandler())
	http.HandleFunc("/api/logout", logoutHandler())
	http.HandleFunc("/api/orders/create", createOrderHandler(cfg))
	http.HandleFunc("/api/orders/status", orderStatusHandler(cfg))
	http.HandleFunc("/api/tts", ttsHandler(cfg))
	http.HandleFunc("/api/tts_batch", ttsBatchHandler(cfg))
	http.HandleFunc("/api/voices", voicesHandler())
	http.HandleFunc("/api/clone_resources", cloneResourcesHandler())
	http.HandleFunc("/api/subscription/cancel", subscriptionCancelHandler())
	http.HandleFunc("/api/speaker_alias", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			getSpeakerAliasHandler()(w, r)
			return
		}
		if r.Method == http.MethodPost {
			postSpeakerAliasHandler()(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
	http.HandleFunc("/api/voiceclone/upload", voiceCloneUploadHandler(cfg))
	http.HandleFunc("/api/voiceclone/status", voiceCloneStatusHandler(cfg))
	http.HandleFunc("/api/profile/nickname", updateNicknameHandler())
	http.HandleFunc("/api/samples", samplesHandler())
	glog.Info("server listening on :8080")
	glog.Exit(http.ListenAndServe(":8080", nil))
}
