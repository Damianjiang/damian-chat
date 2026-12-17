package main

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

func (a *App) handleAdminSliderBgList(w http.ResponseWriter, r *http.Request) {
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 10)
	total, pages, items := a.SliderBgs.List(maxInt(1, page), clampInt(pageSize, 1, 50))

	rows := make([]map[string]any, 0, len(items))
	for _, i := range items {
		rows = append(rows, map[string]any{
			"name":       i.Name,
			"sizeKb":     int(i.SizeBytes / 1024),
			"modifiedAt": i.ModifiedAt,
		})
	}
	ok(w, map[string]any{
		"total":    total,
		"pages":    pages,
		"page":     clampInt(page, 1, pages),
		"pageSize": pageSize,
		"items":    rows,
	})
}

func (a *App) handleAdminSliderBgPreview(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	data := a.SliderBgs.Read(name)
	if data == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (a *App) handleAdminSliderBgUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil || hdr == nil || hdr.Size == 0 {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	if hdr.Size > 512*1024 {
		fail(w, http.StatusBadRequest, "背景图不能超过 512KB")
		return
	}
	data, err := io.ReadAll(file)
	if err != nil {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	if addErr := a.SliderBgs.Add(hdr.Filename, data); addErr != "" {
		fail(w, http.StatusBadRequest, addErr)
		return
	}
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-slider-upload",
		"name":   hdr.Filename,
		"sizeKb": hdr.Size / 1024,
	})
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleAdminSliderBgDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if a.SliderBgs.Delete(name) {
		ok(w, map[string]any{"ok": true})
		return
	}
	http.NotFound(w, r)
}

type adminLoginBgConfig struct {
	Mode        *string
	RippleColor *string
	Color       *string
	Image       *string
}

func (a *App) handleAdminLoginBgGet(w http.ResponseWriter, r *http.Request) {
	c := a.LoginBg.Get()
	ok(w, map[string]any{
		"mode":        c.Mode,
		"rippleColor": c.RippleColor,
		"color":       c.Color,
		"image":       c.Image,
	})
}

func (a *App) handleAdminLoginBgPut(w http.ResponseWriter, r *http.Request) {
	var req adminLoginBgConfig
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	c := a.LoginBg.Get()
	if req.Mode != nil && strings.TrimSpace(*req.Mode) != "" {
		c.Mode = *req.Mode
	}
	if req.RippleColor != nil {
		c.RippleColor = *req.RippleColor
	}
	if req.Color != nil {
		c.Color = *req.Color
	}
	if req.Image != nil {
		c.Image = strings.TrimSpace(filepath.Base(*req.Image))
	}
	a.LoginBg.Save(c)

	ok(w, map[string]any{
		"mode":        c.Mode,
		"rippleColor": c.RippleColor,
		"color":       c.Color,
		"image":       c.Image,
	})
}

func (a *App) handleAdminLoginBgImages(w http.ResponseWriter, r *http.Request) {
	total, items := a.LoginBg.List()
	rows := make([]map[string]any, 0, len(items))
	for _, i := range items {
		rows = append(rows, map[string]any{
			"name":       i.Name,
			"sizeKb":     int(i.SizeBytes / 1024),
			"modifiedAt": i.ModifiedAt,
		})
	}
	ok(w, map[string]any{"total": total, "items": rows})
}

func (a *App) handleAdminLoginBgImageUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil || hdr == nil || hdr.Size == 0 {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	if hdr.Size > 1024*1024 {
		fail(w, http.StatusBadRequest, "登录背景图不能超过 1MB")
		return
	}
	data, err := io.ReadAll(file)
	if err != nil {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}
	if addErr := a.LoginBg.Add(hdr.Filename, data); addErr != "" {
		fail(w, http.StatusBadRequest, addErr)
		return
	}
	ok(w, map[string]any{"ok": true, "name": filepath.Base(hdr.Filename)})
}

func (a *App) handleAdminLoginBgImageDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if a.LoginBg.Delete(name) {
		ok(w, map[string]any{"ok": true})
		return
	}
	http.NotFound(w, r)
}
