package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
)

type guiSetSuperAdminReq struct {
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Password string `json:"password"`
}

func guiSetSuperAdminReply(ok bool, fields map[string]any) []byte {
	m := map[string]any{"ok": ok}
	for k, v := range fields {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return append(b, '\n')
}

func runGuiSetSuperAdmin() int {
	fail := func(code int, msg string) int {
		_, _ = os.Stdout.Write(guiSetSuperAdminReply(false, map[string]any{"error": msg}))
		return code
	}

	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return fail(2, "未读取到配置数据")
	}
	var req guiSetSuperAdminReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return fail(2, "配置数据格式不正确")
	}
	username := strings.TrimSpace(req.Username)
	if !validAdminUsername(username) {
		return fail(2, "用户名需为 3-32 位字母开头，仅可包含字母、数字、下划线、点或短横线")
	}
	if msg := ValidatePassword(req.Password); msg != "" {
		return fail(2, msg)
	}

	file := configFile(adminAccountsFile)
	doc := adminAccountsDoc{}
	if b, err := os.ReadFile(file); err == nil {
		if len(bytes.TrimSpace(b)) > 0 {
			if err := json.Unmarshal(b, &doc); err != nil {
				return fail(1, "管理员账号文件格式损坏，已停止写入（未修改任何内容）")
			}
		}
	} else if !os.IsNotExist(err) {
		return fail(1, "读取管理员账号文件失败")
	}

	ownerIdx := -1
	for i, acc := range doc.Accounts {
		if acc != nil && acc.Role == adminRoleOwner {
			ownerIdx = i
			break
		}
	}
	for i, acc := range doc.Accounts {
		if acc == nil || i == ownerIdx {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(acc.Username), username) {
			return fail(2, "该用户名已被其他管理员账号占用")
		}
	}

	now := Now()
	action := "updated"
	nickname := strings.TrimSpace(req.Nickname)
	if ownerIdx >= 0 {
		acc := doc.Accounts[ownerIdx]
		if strings.TrimSpace(acc.Id) == "" {
			acc.Id = "adm-" + randHex(16)
		}
		acc.Username = username
		if nickname != "" {
			acc.Nickname = adminCleanNickname(nickname, username)
		} else if strings.TrimSpace(acc.Nickname) == "" {
			acc.Nickname = username
		}
		acc.Password = HashPassword(req.Password)
		acc.Role = adminRoleOwner
		acc.Permissions = append([]string(nil), adminPermissionKeys...)
		acc.Disabled = false
		acc.PasswordChangedAt = now
	} else {
		action = "created"
		acc := &AdminAccount{
			Id:                "adm-" + randHex(16),
			Username:          username,
			Nickname:          adminCleanNickname(nickname, username),
			Password:          HashPassword(req.Password),
			Role:              adminRoleOwner,
			Permissions:       append([]string(nil), adminPermissionKeys...),
			CreatedAt:         now,
			PasswordChangedAt: now,
		}
		doc.Accounts = append(doc.Accounts, acc)
	}

	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fail(1, "生成管理员账号数据失败")
	}
	if err := writeFileAtomic(file, b); err != nil {
		return fail(1, "写入管理员账号文件失败")
	}
	restrictToOwner(file)

	_, _ = os.Stdout.Write(guiSetSuperAdminReply(true, map[string]any{
		"action":   action,
		"username": username,
	}))
	return 0
}
