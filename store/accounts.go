package store

// 多账号凭证表（SQLite v4）。按 user_id 存多份凭证；库文件 0600，
// 令牌权限仍满足「凭证 0600」。active=1 为当前会话；当前会话凭证同时镜像到
// credentials.json（0600），让既有 Identity / LoadCredentials 读取路径不变。

import (
	"database/sql"
	"errors"
)

// Account 是一条多账号凭证记录。Token/RefreshCredential 属敏感字段，只应
// 在服务端内部使用；界面列表请用 AccountSummary。
type Account struct {
	UserID            uint64
	Token             string
	RefreshCredential string
	Nickname          string
	AvatarURL         string
	SavedAtUnix       uint64
	Active            bool
}

// AccountSummary 是给界面的账号摘要（不含任何凭证）。
type AccountSummary struct {
	UserID      uint64
	Nickname    string
	AvatarURL   string
	SavedAtUnix uint64
	Active      bool
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SaveAccount 写入或更新一条账号记录（不改动 active 标记）。
func (l *Library) SaveAccount(a Account) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if a.UserID == 0 {
		return errors.New("store: 账号 user_id 无效")
	}
	return l.writeTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO accounts(user_id, token, refresh_credential, nickname, avatar_url, saved_at, active)
			 VALUES(?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(user_id) DO UPDATE SET
			   token=excluded.token, refresh_credential=excluded.refresh_credential,
			   nickname=excluded.nickname, avatar_url=excluded.avatar_url, saved_at=excluded.saved_at`,
			int64(a.UserID), a.Token, a.RefreshCredential, a.Nickname, a.AvatarURL, int64(a.SavedAtUnix), boolInt(a.Active),
		)
		return err
	}, "store: 无法写入账号")
}

// SetActiveAccount 把 userID 设为当前账号，其余置为非当前。
func (l *Library) SetActiveAccount(userID uint64) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	return l.writeTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE accounts SET active = CASE WHEN user_id = ? THEN 1 ELSE 0 END`, int64(userID))
		return err
	}, "store: 无法切换当前账号")
}

// Accounts 返回全部账号，按保存时间倒序。
func (l *Library) Accounts() ([]Account, error) {
	if l == nil || l.db == nil {
		return nil, errNilStore
	}
	rows, err := l.db.Query(
		`SELECT user_id, token, refresh_credential, nickname, avatar_url, saved_at, active
		 FROM accounts ORDER BY saved_at DESC, user_id ASC`)
	if err != nil {
		return nil, libErr("store: 无法读取账号列表", err)
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		var uid, saved, active int64
		if err := rows.Scan(&uid, &a.Token, &a.RefreshCredential, &a.Nickname, &a.AvatarURL, &saved, &active); err != nil {
			return nil, libErr("store: 无法读取账号列表", err)
		}
		a.UserID = uint64(uid)
		a.SavedAtUnix = uint64(saved)
		a.Active = active != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// Account 按 user_id 读取单条账号；不存在时 found=false。
func (l *Library) Account(userID uint64) (Account, bool, error) {
	if l == nil || l.db == nil {
		return Account{}, false, errNilStore
	}
	var a Account
	var uid, saved, active int64
	err := l.db.QueryRow(
		`SELECT user_id, token, refresh_credential, nickname, avatar_url, saved_at, active
		 FROM accounts WHERE user_id = ?`, int64(userID)).
		Scan(&uid, &a.Token, &a.RefreshCredential, &a.Nickname, &a.AvatarURL, &saved, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, false, nil
	}
	if err != nil {
		return Account{}, false, libErr("store: 无法读取账号", err)
	}
	a.UserID = uint64(uid)
	a.SavedAtUnix = uint64(saved)
	a.Active = active != 0
	return a, true, nil
}

// DeleteAccount 删除一条账号记录。
func (l *Library) DeleteAccount(userID uint64) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	return l.writeTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM accounts WHERE user_id = ?`, int64(userID))
		return err
	}, "store: 无法删除账号")
}
